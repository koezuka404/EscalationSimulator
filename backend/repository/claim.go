package repository

import (
	"context"
	"log"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"escalator/entity"
	"escalator/port"
	"escalator/rule"
)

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

//待機中の担当者に点数がいちばん高い対応待ちを渡す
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
			return entity.Ticket{}, rule.ErrNotWaiting
		}
		var working int64
		err = tx.Model(&ticketRow{}).Where("assignee_id = ? AND status = ?", agentID, string(entity.TicketInProgress)).Count(&working).Error
		if err != nil {
			return entity.Ticket{}, err
		}
		if working > 0 {
			return entity.Ticket{}, rule.ErrAgentBusy
		}
		now := time.Now()
		for attempt := 0; attempt < 3; attempt++ {
			id, score, ok, err := popTicket(ctx, queue)
			if err != nil {
				return entity.Ticket{}, rule.ErrQueueUnavailable
			}
			if !ok {
				return entity.Ticket{}, rule.ErrQueueEmpty
			}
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
		return entity.Ticket{}, rule.ErrQueueMismatch
	})
}

//初めて担当が付いた時刻を残し、その時点で約束時間を過ぎていれば印を付ける
func stampClaimTimes(tx *gorm.DB, row ticketRow, now time.Time, overdue func(createdAt time.Time, slaMinutes int, now time.Time) bool) error {
	updates := map[string]any{}
	if row.FirstClaimedAt == nil {
		updates["first_claimed_at"] = now
	}
	var customer customerRow
	err := tx.Select("sla_minutes").First(&customer, "id = ?", row.CustomerID).Error
	if err == nil && overdue != nil && overdue(row.CreatedAt, customer.SLAMinutes, now) {
		updates["overdue_claimed_at"] = now
	}
	if len(updates) == 0 {
		return nil
	}
	return tx.Model(&ticketRow{}).Where("id = ?", row.ID).Updates(updates).Error
}

func ensureAgentAvailable(tx *gorm.DB, agentID string) error {
	row := agentStatusRow{UserID: agentID, Status: string(entity.AgentAvailable)}
	return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "user_id"}}, DoNothing: true}).Create(&row).Error
}

func popTicket(ctx context.Context, queue port.TicketQueue) (string, int, bool, error) {
	popCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	return queue.PopMax(popCtx)
}

func putTicketBack(ctx context.Context, queue port.TicketQueue, ticketID string, score int) {
	putCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := queue.Enqueue(putCtx, ticketID, score); err != nil {
		log.Printf("待ち順へ戻せませんでした。チケットは担当者に渡していません。id=%s: %v", ticketID, err)
	}
}
