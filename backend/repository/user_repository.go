package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"escalator/entity"
	"escalator/port"
)

// 利用者1人を、データベースの行として持つ
type userRow struct {
	ID               string `gorm:"primaryKey"`
	Email            string `gorm:"uniqueIndex"`
	PasswordHash     string
	Name             string
	Role             string
	CustomerID       string
	Status           string
	AuthVersion      int
	FailedLoginCount int
	LockedUntil      *time.Time
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

func (userRow) TableName() string { return "users" }

type userRepository struct {
	db *gorm.DB
}

func NewUserRepository(db *gorm.DB) port.UserRepository {
	return &userRepository{db: db}
}

func MigrateUsers(db *gorm.DB) error {
	return db.AutoMigrate(&userRow{})
}

// 利用者を1件保存する
// 番号が空なら、ここで新しい番号を付ける
// メールアドレスがすでに使われていれば ErrEmailTaken を返す
func (r *userRepository) Save(ctx context.Context, user entity.User) (entity.User, error) {
	if user.ID == "" {
		user.ID = uuid.NewString()
	}
	row := userToRow(user)
	if err := r.db.WithContext(ctx).Create(&row).Error; err != nil {
		if isUniqueViolation(err) {
			return entity.User{}, port.ErrEmailTaken
		}
		return entity.User{}, err
	}
	return userFromRow(row), nil
}

// 担当者を保存し、稼働を待機中で作る
// 利用者の行と稼働の行を同じトランザクションで作る。片方だけ残ると担当者が待ち順に入れない
// メールアドレスがすでに使われていれば ErrEmailTaken を返す
func (r *userRepository) SaveAgent(ctx context.Context, user entity.User) (entity.User, error) {
	if user.ID == "" {
		user.ID = uuid.NewString()
	}
	saved, err := inTxResult(r.db, ctx, func(tx *gorm.DB) (entity.User, error) {
		row := userToRow(user)
		if err := tx.Create(&row).Error; err != nil {
			return entity.User{}, err
		}
		status := agentStatusRow{
			UserID:    user.ID,
			Status:    string(entity.AgentAvailable),
			UpdatedAt: time.Now(),
		}
		if err := tx.Create(&status).Error; err != nil {
			return entity.User{}, err
		}
		return user, nil
	})
	if isUniqueViolation(err) {
		return entity.User{}, port.ErrEmailTaken
	}
	return saved, err
}

// 番号で利用者を1件探す
// 見つからなければ ErrUserNotFound を返す
func (r *userRepository) FindByID(ctx context.Context, id string) (entity.User, error) {
	var row userRow
	err := r.db.WithContext(ctx).First(&row, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return entity.User{}, port.ErrUserNotFound
	}
	if err != nil {
		return entity.User{}, err
	}
	return userFromRow(row), nil
}

// メールアドレスで利用者を1件探す
// ログインのときに使う。見つからなければ ErrUserNotFound を返す
func (r *userRepository) FindByEmail(ctx context.Context, email string) (entity.User, error) {
	var row userRow
	err := r.db.WithContext(ctx).First(&row, "email = ?", email).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return entity.User{}, port.ErrUserNotFound
	}
	if err != nil {
		return entity.User{}, err
	}
	return userFromRow(row), nil
}

// 失敗回数や停止時刻など、ログインの状態だけを更新する
// 停止時刻がゼロなら、データベースには空として残す。止まっていないことを表す
func (r *userRepository) UpdateLoginState(ctx context.Context, user entity.User) error {
	var lockedUntil any
	if user.LockedUntil.IsZero() {
		lockedUntil = nil
	} else {
		lockedUntil = user.LockedUntil
	}
	return r.db.WithContext(ctx).Model(&userRow{}).Where("id = ?", user.ID).Updates(map[string]any{
		"failed_login_count": user.FailedLoginCount,
		"locked_until":       lockedUntil,
	}).Error
}

// 所属顧客と認証の版を保存する
// 対象の行が無ければ ErrUserNotFound を返す
func (r *userRepository) UpdateCustomer(ctx context.Context, user entity.User) error {
	result := r.db.WithContext(ctx).Model(&userRow{}).Where("id = ?", user.ID).Updates(map[string]any{
		"customer_id":  user.CustomerID,
		"auth_version": user.AuthVersion,
	})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return port.ErrUserNotFound
	}
	return nil
}

// 利用者の状態と認証の版を保存する
// 対象の行が無ければ ErrUserNotFound を返す
func (r *userRepository) UpdateStatus(ctx context.Context, user entity.User) error {
	result := r.db.WithContext(ctx).Model(&userRow{}).Where("id = ?", user.ID).Updates(map[string]any{
		"status":       string(user.Status),
		"auth_version": user.AuthVersion,
	})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return port.ErrUserNotFound
	}
	return nil
}

// 役割と所属顧客と認証の版を保存し、担当者には稼働を作り、申請者にしたときは稼働を消す
// 役割の変更と稼働の付け外しを同じトランザクションで行う
func (r *userRepository) UpdateRole(ctx context.Context, user entity.User) error {
	return inTx(r.db, ctx, func(tx *gorm.DB) error {
		result := tx.Model(&userRow{}).Where("id = ?", user.ID).Updates(map[string]any{
			"role":         string(user.Role),
			"customer_id":  user.CustomerID,
			"auth_version": user.AuthVersion,
		})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return port.ErrUserNotFound
		}
		if user.Role == entity.RoleAgent {
			//担当者になった人は、待機中として待ち順に入れるようにする
			return ensureAgentAvailable(tx, user.ID)
		}
		if user.Role == entity.RoleApplicant {
			//申請者に戻したら、担当者の稼働は残さない
			return tx.Where("user_id = ?", user.ID).Delete(&agentStatusRow{}).Error
		}
		return nil
	})
}

// 利用者を削除済みにし、メールアドレスと認証の版を保存し、稼働の記録を消す
// 止めている利用者だけを対象にする。対象が無ければ ErrUserNotFound を返す
func (r *userRepository) MarkDeleted(ctx context.Context, user entity.User) error {
	return inTx(r.db, ctx, func(tx *gorm.DB) error {
		result := tx.Model(&userRow{}).Where("id = ? AND status = ?", user.ID, string(entity.StatusSuspended)).Updates(map[string]any{
			"email":        user.Email,
			"status":       string(user.Status),
			"auth_version": user.AuthVersion,
		})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			//止めている状態でなければ、削除済みにはできない
			return port.ErrUserNotFound
		}
		return tx.Where("user_id = ?", user.ID).Delete(&agentStatusRow{}).Error
	})
}

// 利用者の人数を返す
func (r *userRepository) Count(ctx context.Context) (int, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&userRow{}).Count(&count).Error
	return int(count), err
}

// 削除済み以外の利用者を名前順で返す
// 一覧に必要な項目だけを読む。パスワードのハッシュは読まない
func (r *userRepository) List(ctx context.Context) ([]entity.User, error) {
	var rows []userRow
	err := r.db.WithContext(ctx).
		Select("id", "email", "name", "role", "customer_id", "status").
		Where("status <> ?", string(entity.StatusDeleted)).
		Order("name").
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	users := make([]entity.User, 0, len(rows))
	for _, row := range rows {
		users = append(users, userFromRow(row))
	}
	return users, nil
}

// 顧客に結びついている申請者を返す
// 使える状態で、所属顧客がある申請者だけを対象にする
func (r *userRepository) ListApplicants(ctx context.Context) ([]entity.User, error) {
	var rows []userRow
	err := r.db.WithContext(ctx).
		Select("id", "name", "role", "customer_id", "status").
		Where("role = ? AND status = ? AND customer_id <> ''", string(entity.RoleApplicant), string(entity.StatusActive)).
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	users := make([]entity.User, 0, len(rows))
	for _, row := range rows {
		users = append(users, userFromRow(row))
	}
	return users, nil
}

// 利用者IDから名前を返す
// 番号が空なら、データベースを読まずに空の対応表を返す
func (r *userRepository) ListNames(ctx context.Context, ids []string) (map[string]string, error) {
	names := make(map[string]string, len(ids))
	if len(ids) == 0 {
		return names, nil
	}
	var rows []userRow
	err := r.db.WithContext(ctx).Select("id", "name").Where("id IN ?", ids).Find(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		names[row.ID] = row.Name
	}
	return names, nil
}

// 認証の版を1つ増やす
// 古いログイン用トークンを使えなくするときに使う
func (r *userRepository) BumpAuthVersion(ctx context.Context, id string) error {
	return r.db.WithContext(ctx).Model(&userRow{}).Where("id = ?", id).Update("auth_version", gorm.Expr("auth_version + 1")).Error
}

// 画面や処理で使う利用者を、保存用の行に写す
func userToRow(user entity.User) userRow {
	return userRow{
		ID:               user.ID,
		Email:            user.Email,
		PasswordHash:     user.PasswordHash,
		Name:             user.Name,
		Role:             string(user.Role),
		CustomerID:       user.CustomerID,
		Status:           string(user.Status),
		AuthVersion:      user.AuthVersion,
		FailedLoginCount: user.FailedLoginCount,
		LockedUntil:      timePtr(user.LockedUntil),
	}
}

// 保存用の行を、画面や処理で使う利用者に戻す
func userFromRow(row userRow) entity.User {
	return entity.User{
		ID:               row.ID,
		Email:            row.Email,
		PasswordHash:     row.PasswordHash,
		Name:             row.Name,
		Role:             entity.Role(row.Role),
		CustomerID:       row.CustomerID,
		Status:           entity.AccountStatus(row.Status),
		AuthVersion:      row.AuthVersion,
		FailedLoginCount: row.FailedLoginCount,
		LockedUntil:      timeValue(row.LockedUntil),
	}
}

// ゼロの時刻は、データベースには空として残す
func timePtr(value time.Time) *time.Time {
	if value.IsZero() {
		return nil
	}
	return &value
}

// データベースの空は、ゼロの時刻として扱う
func timeValue(value *time.Time) time.Time {
	if value == nil {
		return time.Time{}
	}
	return *value
}
