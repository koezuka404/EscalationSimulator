package repository

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"escalator/entity"
	"escalator/port"
)

type agentStatusRepository struct {
	db *gorm.DB
}

func NewAgentStatusRepository(db *gorm.DB) port.AgentStatusRepository {
	return &agentStatusRepository{db: db}
}

// 担当者を待機中にする対応中のチケットがあるときは変えない
// 稼働の行が無ければ先に作り、行をロックしてから対応中の有無を見る
func (r *agentStatusRepository) GoAvailable(ctx context.Context, agentID string, now time.Time) error {
	return inTx(r.db, ctx, func(tx *gorm.DB) error {
		if err := ensureAgentAvailable(tx, agentID); err != nil {
			return err
		}
		if _, err := lockAgentStatus(tx, agentID); err != nil {
			return err
		}
		var working int64
		err := tx.Model(&ticketRow{}).Where("assignee_id = ? AND status = ?", agentID, string(entity.TicketInProgress)).Count(&working).Error
		if err != nil {
			return err
		}
		if working > 0 {
			//持っているチケットを残したまま待機中にはできない
			return port.ErrCannotBecomeAvailable
		}
		return setAgentStatus(tx, agentID, entity.AgentAvailable, now)
	})
}

// 担当者を離席にし、対応中のチケットを待ちに戻す
// 戻したチケットの一覧を返す。待ち順へ戻す点数は scoreOf で決める
func (r *agentStatusRepository) GoOffline(ctx context.Context, agentID string, now time.Time, scoreOf func(entity.Ticket) (int, error)) ([]entity.Ticket, error) {
	released, err := inTxResult(r.db, ctx, func(tx *gorm.DB) ([]entity.Ticket, error) {
		if err := ensureAgentAvailable(tx, agentID); err != nil {
			return nil, err
		}
		if _, err := lockAgentStatus(tx, agentID); err != nil {
			return nil, err
		}
		var released []entity.Ticket
		for {
			var row ticketRow
			//対応中のチケットを1件ずつロックして取り出す
			err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("assignee_id = ? AND status = ?", agentID, string(entity.TicketInProgress)).
				First(&row).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				//もう対応中が無ければ、待ち戻しは終わり
				break
			}
			if err != nil {
				return nil, err
			}
			score, err := scoreOf(toTicket(row))
			if err != nil {
				return nil, err
			}
			result := tx.Model(&ticketRow{}).Where("id = ? AND status = ?", row.ID, string(entity.TicketInProgress)).Updates(map[string]any{
				"status":         string(entity.TicketOpen),
				"assignee_id":    "",
				"claimed_at":     nil,
				"priority_score": score,
				"updated_at":     now,
			})
			if result.Error != nil {
				return nil, result.Error
			}
			if result.RowsAffected == 0 {
				//ロックしたあとに、別の処理が先に状態を変えた。次の1件を探す
				continue
			}
			if err := tx.First(&row, "id = ?", row.ID).Error; err != nil {
				return nil, err
			}
			released = append(released, toTicket(row))
		}
		if err := setAgentStatus(tx, agentID, entity.AgentOffline, now); err != nil {
			return nil, err
		}
		return released, nil
	})
	if err != nil {
		return nil, err
	}
	if released == nil {
		//戻すチケットが無くても、空の一覧を返す。nil だと呼び出し側が扱いづらい
		released = []entity.Ticket{}
	}
	return released, nil
}

// 担当者の稼働を返す
func (r *agentStatusRepository) List(ctx context.Context) ([]port.AgentStatusView, error) {
	var rows []agentStatusRow
	if err := r.db.WithContext(ctx).Find(&rows).Error; err != nil {
		return nil, err
	}
	statuses := make([]port.AgentStatusView, 0, len(rows))
	for _, row := range rows {
		statuses = append(statuses, port.AgentStatusView{UserID: row.UserID, Status: row.Status})
	}
	return statuses, nil
}

// 担当者の稼働の行をロックして読む
// 同時に待機や離席や引き取りが走っても、この行の確定を待つ
func lockAgentStatus(tx *gorm.DB, agentID string) (agentStatusRow, error) {
	var status agentStatusRow
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&status, "user_id = ?", agentID).Error
	return status, err
}

// 担当者の稼働と、その時刻を保存する
func setAgentStatus(tx *gorm.DB, agentID string, status entity.AgentAvailability, now time.Time) error {
	return tx.Model(&agentStatusRow{}).Where("user_id = ?", agentID).Updates(map[string]any{
		"status":     string(status),
		"updated_at": now,
	}).Error
}
