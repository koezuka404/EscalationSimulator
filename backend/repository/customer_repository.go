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

// 顧客1件を、データベースの行として持つ
type customerRow struct {
	ID         string `gorm:"primaryKey"`
	Name       string
	Plan       string
	SLAMinutes int
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

func (customerRow) TableName() string { return "customers" }

type customerRepository struct {
	db *gorm.DB
}

func NewCustomerRepository(db *gorm.DB) port.CustomerRepository {
	return &customerRepository{db: db}
}

func MigrateCustomers(db *gorm.DB) error {
	return db.AutoMigrate(&customerRow{})
}

// 顧客を1件保存する
// 番号が空なら、ここで新しい番号を付ける
// 保存できた顧客を返す。作った時刻はデータベースが付ける
func (r *customerRepository) Save(ctx context.Context, customer entity.Customer) (entity.Customer, error) {
	if customer.ID == "" {
		customer.ID = uuid.NewString()
	}
	row := toRow(customer)
	if err := r.db.WithContext(ctx).Create(&row).Error; err != nil {
		return entity.Customer{}, err
	}
	return toDomain(row), nil
}

// 番号で顧客を1件探す
// 見つからなければ ErrCustomerNotFound を返す。呼び出し側は「無い」と判断できる
func (r *customerRepository) FindByID(ctx context.Context, id string) (entity.Customer, error) {
	var row customerRow
	err := r.db.WithContext(ctx).First(&row, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return entity.Customer{}, port.ErrCustomerNotFound
	}
	if err != nil {
		return entity.Customer{}, err
	}
	return toDomain(row), nil
}

// 顧客を、作った順で返す
// 同じ時刻なら番号の小さい方を先にする
func (r *customerRepository) List(ctx context.Context) ([]entity.Customer, error) {
	var rows []customerRow
	if err := r.db.WithContext(ctx).Order("created_at, id").Find(&rows).Error; err != nil {
		return nil, err
	}
	customers := make([]entity.Customer, 0, len(rows))
	for _, row := range rows {
		customers = append(customers, toDomain(row))
	}
	return customers, nil
}

// 顧客の名前、プラン、目標時間を保存する
// 対象の行が無ければ ErrCustomerNotFound を返す
func (r *customerRepository) Update(ctx context.Context, customer entity.Customer) error {
	result := r.db.WithContext(ctx).Model(&customerRow{}).Where("id = ?", customer.ID).Updates(map[string]any{
		"name":        customer.Name,
		"plan":        string(customer.Plan),
		"sla_minutes": customer.SLAMinutes,
	})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		//更新した行が0件なら、その番号の顧客は無い
		return port.ErrCustomerNotFound
	}
	return nil
}

// 画面や処理で使う顧客を、保存用の行に写す
func toRow(customer entity.Customer) customerRow {
	return customerRow{
		ID:         customer.ID,
		Name:       customer.Name,
		Plan:       string(customer.Plan),
		SLAMinutes: customer.SLAMinutes,
	}
}

// 保存用の行を、画面や処理で使う顧客に戻す
func toDomain(row customerRow) entity.Customer {
	return entity.Customer{
		ID:         row.ID,
		Name:       row.Name,
		Plan:       entity.Plan(row.Plan),
		SLAMinutes: row.SLAMinutes,
	}
}
