package repository

import (
	"context"
	"log"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"escalator/entity"
	"escalator/port"
)

// 担当者1人の稼働を、データベースの行として持つ
type agentStatusRow struct {
	UserID    string `gorm:"primaryKey"`
	Status    string
	UpdatedAt time.Time
}

func (agentStatusRow) TableName() string { return "agent_statuses" }

type claimRepository struct {
	db *gorm.DB
}

func NewClaimRepository(db *gorm.DB) port.ClaimStore {
	return &claimRepository{db: db}
}

func MigrateAgentStatuses(db *gorm.DB) error {
	return db.AutoMigrate(&agentStatusRow{})
}

// 待機中の担当者に点数がいちばん高い対応待ちを渡す
// 担当者が待機中でない、すでに別のチケットを持っている、待ち順が空、のときは失敗を返す
// 待ち順から取り出したチケットが、すでに待ちでなければ最大3回まで次を試す
func (r *claimRepository) ClaimNext(ctx context.Context, agentID string, queue port.TicketQueue, overdue func(createdAt time.Time, slaMinutes int, now time.Time) bool) (entity.Ticket, error) {
	return inTxResult(r.db, ctx, func(tx *gorm.DB) (entity.Ticket, error) {
		if err := ensureAgentAvailable(tx, agentID); err != nil {
			return entity.Ticket{}, err
		}
		status, err := lockAgentStatus(tx, agentID)
		if err != nil {
			return entity.Ticket{}, err
		}
		if status.Status != string(entity.AgentAvailable) {
			//離席や対応中の担当者には渡さない
			return entity.Ticket{}, port.ErrNotWaiting
		}
		var working int64
		err = tx.Model(&ticketRow{}).Where("assignee_id = ? AND status = ?", agentID, string(entity.TicketInProgress)).Count(&working).Error
		if err != nil {
			return entity.Ticket{}, err
		}
		if working > 0 {
			//稼働が待機中でも、対応中のチケットが残っていれば渡さない
			return entity.Ticket{}, port.ErrAgentBusy
		}
		now := time.Now()
		for attempt := 0; attempt < 3; attempt++ {
			id, score, ok, err := popTicket(ctx, queue)
			if err != nil {
				return entity.Ticket{}, port.ErrQueueUnavailable
			}
			if !ok {
				return entity.Ticket{}, port.ErrQueueEmpty
			}
			//待ちのチケットだけを対応中にする。すでに担当が付いていれば行は変わらない
			result := tx.Model(&ticketRow{}).Where("id = ? AND status = ?", id, string(entity.TicketOpen)).Updates(map[string]any{
				"status":      string(entity.TicketInProgress),
				"assignee_id": agentID,
				"claimed_at":  now,
			})
			if result.Error != nil {
				putTicketBack(ctx, queue, id, score)
				return entity.Ticket{}, result.Error
			}
			if result.RowsAffected == 0 {
				//待ち順にはあったが、データベースではもう待ちではない。次のチケットを試す
				continue
			}
			err = tx.Model(&agentStatusRow{}).Where("user_id = ?", agentID).Update("status", string(entity.AgentBusy)).Error
			if err != nil {
				putTicketBack(ctx, queue, id, score)
				return entity.Ticket{}, err
			}
			var row ticketRow
			if err := tx.First(&row, "id = ?", id).Error; err != nil {
				putTicketBack(ctx, queue, id, score)
				return entity.Ticket{}, err
			}
			if err := stampClaimTimes(tx, row, now, overdue); err != nil {
				putTicketBack(ctx, queue, id, score)
				return entity.Ticket{}, err
			}
			if err := tx.First(&row, "id = ?", id).Error; err != nil {
				putTicketBack(ctx, queue, id, score)
				return entity.Ticket{}, err
			}
			return toTicket(row), nil
		}
		//3回とも待ちではないチケットだった。待ち順と中身が食い違っている
		return entity.Ticket{}, port.ErrQueueMismatch
	})
}

// 初めて担当が付いた時刻を残し、その時点で約束時間を過ぎていれば印を付ける
// 待ちに戻したあとに再び担当が付いても、初めての時刻は上書きしない
func stampClaimTimes(tx *gorm.DB, row ticketRow, now time.Time, overdue func(createdAt time.Time, slaMinutes int, now time.Time) bool) error {
	updates := map[string]any{}
	if row.FirstClaimedAt == nil {
		updates["first_claimed_at"] = now
	}
	var customer customerRow
	err := tx.Select("sla_minutes").First(&customer, "id = ?", row.CustomerID).Error
	if err == nil && overdue != nil && overdue(row.CreatedAt, customer.SLAMinutes, now) {
		//顧客の目標時間を過ぎてから初めて担当が付いた
		updates["overdue_claimed_at"] = now
	}
	if len(updates) == 0 {
		return nil
	}
	return tx.Model(&ticketRow{}).Where("id = ?", row.ID).Updates(updates).Error
}

// 稼働の行が無ければ、待機中として作る
// すでに行があるときは何もしない。いまの稼働を上書きしない
func ensureAgentAvailable(tx *gorm.DB, agentID string) error {
	row := agentStatusRow{UserID: agentID, Status: string(entity.AgentAvailable)}
	return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "user_id"}}, DoNothing: true}).Create(&row).Error
}

// 待ち順から、点数がいちばん高いチケットを1件取り出す
// 待ち順が応答しないまま止まらないよう、3秒で打ち切る
func popTicket(ctx context.Context, queue port.TicketQueue) (string, int, bool, error) {
	popCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	return queue.PopMax(popCtx)
}

// 取り出したチケットを待ち順へ戻す
// データベースの更新に失敗したとき、チケットが待ち順から消えたままにならないようにする
func putTicketBack(ctx context.Context, queue port.TicketQueue, ticketID string, score int) {
	putCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := queue.Enqueue(putCtx, ticketID, score); err != nil {
		log.Printf("待ち順へ戻せませんでした。チケットは担当者に渡していません。id=%s: %v", ticketID, err)
	}
}
