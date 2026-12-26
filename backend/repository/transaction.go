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

// トランザクションを始める
// fn の中で失敗すると、途中までの書き込みは全部取り消される
// 成功したときだけ、まとめて確定する
func inTx(db *gorm.DB, ctx context.Context, fn func(tx *gorm.DB) error) error {
	return db.WithContext(ctx).Transaction(fn)
}

// 結果を返すトランザクションを始める
// fn が値を返しても、トランザクション自体は error だけを見る
// そのため、成功した値はいったん外の変数に残してから返す
func inTxResult[T any](db *gorm.DB, ctx context.Context, fn func(tx *gorm.DB) (T, error)) (T, error) {
	var result T
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		value, err := fn(tx)
		if err != nil {
			//失敗を返すと、このトランザクションの書き込みは取り消される
			return err
		}
		result = value
		return nil
	})
	if err != nil {
		//失敗したときは、途中まで入った値を返さない
		var zero T
		return zero, err
	}
	return result, nil
}

// チケットの行をロックする無ければチケットなしにする
// FOR UPDATE で読むので、同じチケットを同時に触ろうとした処理は、この行の確定を待つ
// 見つからなければ ErrTicketNotFound に置き換える。呼び出し側は「無い」と判断できる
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

// 対応中のチケットを更新し、担当者を待機中に戻す
// 完了や待ち戻しのように、対応中から離れるときに使う
// 対応中でなければ ErrNotInProgress を返す
func leaveInProgress(tx *gorm.DB, id string, updates map[string]any) (ticketRow, error) {
	//先に行をロックして、同時に完了や待ち戻しが走らないようにする
	row, err := lockTicket(tx, id)
	if err != nil {
		return ticketRow{}, err
	}
	if row.Status != string(entity.TicketInProgress) {
		//待ちや完了のチケットは、ここでは触れない
		return ticketRow{}, port.ErrNotInProgress
	}
	//ロックしたあとも、更新条件に対応中を残す。別の処理が先に状態を変えていないかを見る
	result := tx.Model(&ticketRow{}).Where("id = ? AND status = ?", id, string(entity.TicketInProgress)).Updates(updates)
	if result.Error != nil {
		return ticketRow{}, result.Error
	}
	if result.RowsAffected == 0 {
		//条件に合う行が無ければ、すでに対応中ではなくなっている
		return ticketRow{}, port.ErrNotInProgress
	}
	if row.AssigneeID != "" {
		//担当が付いていたら、次のチケットを受け取れるように待機中へ戻す
		if err := setAgentAvailable(tx, row.AssigneeID); err != nil {
			return ticketRow{}, err
		}
	}
	//更新後の行を読み直して返す。呼び出し側は新しい状態を使う
	if err := tx.First(&row, "id = ?", id).Error; err != nil {
		return ticketRow{}, err
	}
	return row, nil
}

// 一意制約の違反かを返す
// PostgreSQL の 23505 は、同じ値を二重に入れようとしたときの番号
// メールアドレスの重複や、実行中デモの二重開始を、この番号で見分ける
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
