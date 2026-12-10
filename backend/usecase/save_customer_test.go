package usecase

import (
	"context"
	"errors"
	"testing"

	"escalator/entity"
	"escalator/rule"
)

func TestCustomersListAndCreate(t *testing.T) {
	fx := newCustomerFixture()
	fx.users.byID["admin-1"] = adminUser()
	fx.users.byID["agent-1"] = agentUser()
	fx.customers.listed = []entity.Customer{{ID: "customer-1", Name: "サンプル", Plan: entity.PlanFree, SLAMinutes: 120}}
	_, err := fx.customersAPI.List(context.Background(), "access-agent-1-1")
	sameAuthError(t, err, rule.ErrForbidden)
	listed, err := fx.customersAPI.List(context.Background(), "access-admin-1-1")
	if err != nil || len(listed) != 1 || listed[0].Name != "サンプル" {
		t.Fatalf("一覧が違う: %+v %v", listed, err)
	}
	_, err = fx.customersAPI.Create(context.Background(), "access-admin-1-1", "", entity.PlanPro, 60)
	sameAuthError(t, err, rule.ErrInvalidCustomerName)
	saved, err := fx.customersAPI.Create(context.Background(), "access-admin-1-1", "上位", entity.PlanPro, 60)
	if err != nil {
		t.Fatal(err)
	}
	if saved.ID != "customer-new" || saved.Plan != entity.PlanPro || saved.SLAMinutes != 60 {
		t.Fatalf("登録が違う: %+v", saved)
	}
}

func TestCustomersUpdate(t *testing.T) {
	fx := newCustomerFixture()
	fx.users.byID["admin-1"] = adminUser()
	fx.customers.byID["customer-1"] = entity.Customer{ID: "customer-1", Name: "今", Plan: entity.PlanFree, SLAMinutes: 120}
	_, err := fx.customersAPI.Update(context.Background(), "access-admin-1-1", "missing", "次", entity.PlanPro, 60)
	sameAuthError(t, err, rule.ErrCustomerNotFound)
	_, err = fx.customersAPI.Update(context.Background(), "access-admin-1-1", "customer-1", "次", entity.PlanPro, 0)
	sameAuthError(t, err, rule.ErrInvalidSLAMinutes)
	updated, err := fx.customersAPI.Update(context.Background(), "access-admin-1-1", "customer-1", "次", entity.PlanEnterprise, 15)
	if err != nil {
		t.Fatal(err)
	}
	if updated.ID != "customer-1" || updated.Name != "次" || updated.Plan != entity.PlanEnterprise || updated.SLAMinutes != 15 {
		t.Fatalf("更新が違う: %+v", updated)
	}
	if len(fx.audit.entries) != 1 || fx.audit.entries[0].Action != entity.AuditCustomerChanged || fx.audit.entries[0].TargetID != "customer-1" {
		t.Fatalf("記録が違う: %+v", fx.audit.entries)
	}
	fx.customers.updateErr = errors.New("保存できない")
	_, err = fx.customersAPI.Update(context.Background(), "access-admin-1-1", "customer-1", "次", entity.PlanPro, 60)
	if err == nil || err.Error() != "保存できない" {
		t.Fatalf("保存の失敗を隠している: %v", err)
	}
}

type customerFixture struct {
	users        *authUsers
	customers    *memCustomers
	audit        *memAudit
	customersAPI *Customers
}

func newCustomerFixture() *customerFixture {
	fx := &customerFixture{
		users:     &authUsers{byEmail: map[string]entity.User{}, byID: map[string]entity.User{}},
		customers: &memCustomers{byID: map[string]entity.Customer{}},
		audit:     &memAudit{},
	}
	fx.customersAPI = NewCustomers(fx.customers, NewCurrentUser(fx.users, fixedTokens{}), NewAuditLog(fx.audit))
	return fx
}
