package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"escalator/entity"
	"escalator/port"
)

// 再ログイン用の記録を1件分、データベースの行として持つ
// 生のトークンは持たず、ハッシュだけを保存する
type sessionRow struct {
	ID        string `gorm:"primaryKey"`
	UserID    string `gorm:"index"`
	TokenHash string `gorm:"uniqueIndex"`
	FamilyID  string `gorm:"index"`
	ExpiresAt time.Time
	Revoked   bool
	CreatedAt time.Time
}

func (sessionRow) TableName() string { return "sessions" }

type sessionRepository struct {
	db *gorm.DB
}

func NewSessionRepository(db *gorm.DB) port.SessionRepository {
	return &sessionRepository{db: db}
}

func MigrateSessions(db *gorm.DB) error {
	return db.AutoMigrate(&sessionRow{})
}

// 再ログイン用の記録を1件保存する
// 番号が空なら、ここで新しい番号を付ける
func (r *sessionRepository) Save(ctx context.Context, session entity.Session) error {
	if session.ID == "" {
		session.ID = uuid.NewString()
	}
	row := sessionRow{
		ID:        session.ID,
		UserID:    session.UserID,
		TokenHash: session.TokenHash,
		FamilyID:  session.FamilyID,
		ExpiresAt: session.ExpiresAt,
	}
	return r.db.WithContext(ctx).Create(&row).Error
}

// このハッシュの再ログインを使えなくする
// ログアウトしたときに、その印を無効にする
func (r *sessionRepository) RevokeByHash(ctx context.Context, tokenHash string) error {
	return r.db.WithContext(ctx).Model(&sessionRow{}).Where("token_hash = ?", tokenHash).Update("revoked", true).Error
}

// 再ログイン用の印から利用者IDを返す
// 見つからなければ ErrInvalidRefresh を返す。呼び出し側は「使えない印」と判断する
func (r *sessionRepository) FindUserIDByHash(ctx context.Context, tokenHash string) (string, error) {
	var row sessionRow
	err := r.db.WithContext(ctx).Where("token_hash = ?", tokenHash).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", port.ErrInvalidRefresh
	}
	if err != nil {
		return "", err
	}
	return row.UserID, nil
}

// 再ログイン用の印を新しい印に替える古い印の再使用は系統ごと無効にする
// 成功すると利用者IDを返す
// すでに無効な印が来たときは reused が true になり、同じ系統の印を全部使えなくする
func (r *sessionRepository) Rotate(ctx context.Context, oldHash string, next entity.Session, now time.Time) (string, bool, error) {
	var userID string
	var reused bool
	err := inTx(r.db, ctx, func(tx *gorm.DB) error {
		var row sessionRow
		//同じ印を同時に替えようとした処理は、この行の確定を待つ
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("token_hash = ?", oldHash).First(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return port.ErrInvalidRefresh
		}
		if err != nil {
			return err
		}
		userID = row.UserID
		if row.Revoked {
			//一度使った印がまた来た。盗まれた可能性があるので、同じ系統を全部止める
			reused = true
			return tx.Model(&sessionRow{}).Where("family_id = ?", row.FamilyID).Update("revoked", true).Error
		}
		if !row.ExpiresAt.After(now) {
			//期限ちょうど、または過ぎていれば、もう使えない
			return port.ErrInvalidRefresh
		}
		//古い印はここで無効にする。同じ印では二度と再ログインできない
		if err := tx.Model(&sessionRow{}).Where("id = ?", row.ID).Update("revoked", true).Error; err != nil {
			return err
		}
		if next.ID == "" {
			next.ID = uuid.NewString()
		}
		//新しい印は、同じ利用者と同じ系統として残す
		return tx.Create(&sessionRow{
			ID:        next.ID,
			UserID:    row.UserID,
			TokenHash: next.TokenHash,
			FamilyID:  row.FamilyID,
			ExpiresAt: next.ExpiresAt,
		}).Error
	})
	return userID, reused, err
}
