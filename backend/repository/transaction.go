package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"escalator/entity"
	"escalator/port"
)

//トランザクションを始める
func inTx(db *gorm.DB, ctx context.Context, fn func(tx *gorm.DB) error) error {
	return db.WithContext(ctx).Transaction(fn)
}

//結果を返すトランザクションを始める
func inTxResult[T any](db *gorm.DB, ctx context.Context, fn func(tx *gorm.DB) (T, error)) (T, error) {
	var result T
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		value, err := fn(tx)
		if err != nil {
			return err
		}
		result = value
		return nil
	})
	if err != nil {
		var zero T
		return zero, err
	}
	return result, nil
}

//チケットの行をロックする無ければチケットなしにする
func lockTicket(tx *gorm.DB, id string) (ticketRow, error) {
	var row ticketRow
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&row, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ticketRow{}, port.ErrTicketNotFound
	}
	if err != nil {
		return ticketRow{}, err
	}
	return row, nil
}

//対応中のチケットを更新し、担当者を待機中に戻す
func leaveInProgress(tx *gorm.DB, id string, updates map[string]any) (ticketRow, error) {
	row, err := lockTicket(tx, id)
	if err != nil {
		return ticketRow{}, err
	}
	if row.Status != string(entity.TicketInProgress) {
		return ticketRow{}, port.ErrNotInProgress
	}
	result := tx.Model(&ticketRow{}).Where("id = ? AND status = ?", id, string(entity.TicketInProgress)).Updates(updates)
	if result.Error != nil {
		return ticketRow{}, result.Error
	}
	if result.RowsAffected == 0 {
		return ticketRow{}, port.ErrNotInProgress
	}
	if row.AssigneeID != "" {
		if err := setAgentAvailable(tx, row.AssigneeID); err != nil {
			return ticketRow{}, err
		}
	}
	if err := tx.First(&row, "id = ?", id).Error; err != nil {
		return ticketRow{}, err
	}
	return row, nil
}

//一意制約の違反かを返す
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
