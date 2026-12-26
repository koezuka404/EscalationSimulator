package usecase

import (
	"context"

	"escalator/entity"
	"escalator/port"
	"escalator/rule"
)

// 顧客の一覧、登録、更新を行う操作
type Customers struct {
	repo    port.CustomerRepository
	current *CurrentUser
	audit   *AuditLog
}

// 顧客の保存先と、今の利用者の確認を渡して作る
func NewCustomers(repo port.CustomerRepository, current *CurrentUser, audit *AuditLog) *Customers {
	return &Customers{repo: repo, current: current, audit: audit}
}

// ログイン中の人が管理者かを確かめる
// 管理者ならその人を返し、それ以外は入れない失敗を返す
func (c *Customers) allow(ctx context.Context, authorization string) (entity.User, error) {
	actor, err := c.current.Execute(ctx, authorization)
	if err != nil {
		return entity.User{}, asRule(err)
	}
	if actor.Role != entity.RoleAdmin {
		return entity.User{}, rule.ErrForbidden
	}
	return actor, nil
}

// 管理者だけが顧客の一覧を返す
func (c *Customers) List(ctx context.Context, authorization string) ([]entity.Customer, error) {
	if _, err := c.allow(ctx, authorization); err != nil {
		return nil, asRule(err)
	}
	return c.repo.List(ctx)
}

// 管理者だけが顧客を登録する
// 成功したときは、保存した顧客を返す
func (c *Customers) Create(ctx context.Context, authorization, name string, plan entity.Plan, slaMinutes int) (entity.Customer, error) {
	if _, err := c.allow(ctx, authorization); err != nil {
		return entity.Customer{}, asRule(err)
	}
	//名前、プラン、目標時間の決まりを確かめてから保存する
	customer, err := rule.NewCustomer(name, plan, slaMinutes)
	if err != nil {
		return entity.Customer{}, asRule(err)
	}
	return c.repo.Save(ctx, customer)
}

// 管理者だけが顧客の名前、プラン、目標時間を更新する
// 成功したときは、更新した顧客を返す
func (c *Customers) Update(ctx context.Context, authorization, id, name string, plan entity.Plan, slaMinutes int) (entity.Customer, error) {
	actor, err := c.allow(ctx, authorization)
	if err != nil {
		return entity.Customer{}, asRule(err)
	}
	//いない顧客を更新しないよう、先に存在を確かめる
	if _, err = c.repo.FindByID(ctx, id); err != nil {
		return entity.Customer{}, asRule(err)
	}
	customer, err := rule.NewCustomer(name, plan, slaMinutes)
	if err != nil {
		return entity.Customer{}, asRule(err)
	}
	//作り直した顧客に、元の番号を付け直す
	customer.ID = id
	if err := c.repo.Update(ctx, customer); err != nil {
		return entity.Customer{}, asRule(err)
	}
	c.audit.Record(ctx, actor.ID, entity.AuditCustomerChanged, "customer", customer.ID, "顧客の名前、プラン、目標時間を更新しました")
	return customer, nil
}
