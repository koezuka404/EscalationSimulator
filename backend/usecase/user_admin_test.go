package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"escalator/entity"
	"escalator/port"
	"escalator/rule"
)

func TestCreateAgentStoresHashAndMapsTakenEmail(t *testing.T) {
	fx := newAdminFixture()
	fx.users.byID["admin-1"] = adminUser()
	fx.users.byID["agent-1"] = agentUser()
	_, err := fx.create.Execute(context.Background(), "access-agent-1-1", "担当者", "new@example.com", "abcde123")
	sameAuthError(t, err, rule.ErrForbidden)
	_, err = fx.create.Execute(context.Background(), "access-admin-1-1", "担当者", "new@example.com", "short")
	sameAuthError(t, err, rule.ErrInvalidPassword)

	saved, err := fx.create.Execute(context.Background(), "access-admin-1-1", " 担当者 ", " New@Example.com ", "abcde123")
	if err != nil {
		t.Fatal(err)
	}
	if saved.Role != entity.RoleAgent || saved.Email != "new@example.com" || saved.PasswordHash != "hash:abcde123" || saved.CustomerID != "" {
		t.Fatalf("担当者の登録が違う: %+v", saved)
	}
	fx.users.saveErr = port.ErrEmailTaken
	_, err = fx.create.Execute(context.Background(), "access-admin-1-1", "担当者", "other@example.com", "abcde123")
	sameAuthError(t, err, rule.ErrEmailTaken)
}

func TestListUsersIsAdminOnly(t *testing.T) {
	fx := newAdminFixture()
	fx.users.byID["admin-1"] = adminUser()
	fx.users.byID["user-1"] = applicantUser()
	fx.users.listed = []entity.User{adminUser(), applicantUser()}
	_, err := fx.list.Execute(context.Background(), "access-user-1-1")
	sameAuthError(t, err, rule.ErrForbidden)
	listed, err := fx.list.Execute(context.Background(), "access-admin-1-1")
	if err != nil || len(listed) != 2 || listed[1].ID != "user-1" {
		t.Fatalf("一覧が違う: %+v %v", listed, err)
	}
}

func TestSuspendAndResumeUser(t *testing.T) {
	fx := newAdminFixture()
	fx.users.byID["admin-1"] = adminUser()
	fx.users.byID["agent-1"] = agentUser()
	target := applicantUser()
	target.ID = "user-2"
	target.AuthVersion = 1
	fx.users.byID["user-2"] = target

	_, err := fx.suspend.Execute(context.Background(), "access-admin-1-1", "admin-1")
	sameAuthError(t, err, rule.ErrSuspendSelf)
	suspended, err := fx.suspend.Execute(context.Background(), "access-admin-1-1", "user-2")
	if err != nil {
		t.Fatal(err)
	}
	if suspended.Status != entity.StatusSuspended || suspended.AuthVersion != 2 {
		t.Fatalf("停止が違う: %+v", suspended)
	}
	if len(fx.screens.ids) != 1 || fx.screens.ids[0] != "user-2" || fx.audit.entries[0].Action != entity.AuditConnectionClosed {
		t.Fatalf("停止時に画面を切っていない: screens=%v audit=%+v", fx.screens.ids, fx.audit.entries)
	}
	_, err = fx.suspend.Execute(context.Background(), "access-admin-1-1", "user-2")
	sameAuthError(t, err, rule.ErrAlreadySuspended)

	resumed, err := fx.resume.Execute(context.Background(), "access-admin-1-1", "user-2")
	if err != nil {
		t.Fatal(err)
	}
	if resumed.Status != entity.StatusActive || resumed.AuthVersion != 3 {
		t.Fatalf("再開が違う: %+v", resumed)
	}
	_, err = fx.resume.Execute(context.Background(), "access-admin-1-1", "user-2")
	sameAuthError(t, err, rule.ErrAlreadyActive)
}

func TestLinkApplicantChangesCustomer(t *testing.T) {
	fx := newAdminFixture()
	fx.users.byID["admin-1"] = adminUser()
	fx.users.byID["agent-1"] = agentUser()
	applicant := applicantUser()
	applicant.CustomerID = "customer-1"
	fx.users.byID["user-1"] = applicant
	fx.customers.byID["customer-1"] = entity.Customer{ID: "customer-1", Name: "今", Plan: entity.PlanFree}
	fx.customers.byID["customer-2"] = entity.Customer{ID: "customer-2", Name: "次", Plan: entity.PlanPro}

	_, err := fx.link.Execute(context.Background(), "access-admin-1-1", "agent-1", "customer-2")
	sameAuthError(t, err, rule.ErrNotApplicant)
	same, err := fx.link.Execute(context.Background(), "access-admin-1-1", "user-1", "customer-1")
	if err != nil || same.AuthVersion != 1 || len(fx.users.updatedCustomer) != 0 || len(fx.audit.entries) != 0 {
		t.Fatalf("同じ顧客なのに更新している: %+v updates=%d %v", same, len(fx.users.updatedCustomer), err)
	}
	linked, err := fx.link.Execute(context.Background(), "access-admin-1-1", "user-1", "customer-2")
	if err != nil {
		t.Fatal(err)
	}
	if linked.CustomerID != "customer-2" || linked.AuthVersion != 2 {
		t.Fatalf("結び付けが違う: %+v", linked)
	}
	if len(fx.audit.entries) != 1 || fx.audit.entries[0].Action != entity.AuditCustomerChanged {
		t.Fatalf("所属の記録が違う: %+v", fx.audit.entries)
	}
	fx.customers.findErr = port.ErrCustomerNotFound
	_, err = fx.link.Execute(context.Background(), "access-admin-1-1", "user-1", "customer-9")
	sameAuthError(t, err, rule.ErrCustomerNotFound)
}

func TestDeleteSuspendedAgentReturnsWork(t *testing.T) {
	fx := newAdminFixture()
	fx.users.byID["admin-1"] = adminUser()
	agent := agentUser()
	agent.Status = entity.StatusSuspended
	fx.users.byID["agent-1"] = agent
	active := applicantUser()
	fx.users.byID["user-1"] = active
	fx.customers.byID["customer-1"] = entity.Customer{ID: "customer-1", Name: "サンプル", Plan: entity.PlanPro, SLAMinutes: 60}
	fx.statuses.toRelease = []entity.Ticket{{
		ID: "ticket-1", CustomerID: "customer-1", CreatedBy: "user-1", Title: "障害", Severity: 2,
		Status: entity.TicketInProgress, AssigneeID: "agent-1", CreatedAt: time.Now().Add(-2 * time.Hour),
	}}

	_, err := fx.delete.Execute(context.Background(), "access-admin-1-1", "user-1")
	sameAuthError(t, err, rule.ErrDeleteOnlySuspended)
	deleted, err := fx.delete.Execute(context.Background(), "access-admin-1-1", "agent-1")
	if err != nil {
		t.Fatal(err)
	}
	if deleted.Status != entity.StatusDeleted || deleted.Email != "deleted.agent-1@deleted.invalid" || deleted.AuthVersion != 2 {
		t.Fatalf("削除が違う: %+v", deleted)
	}
	if len(fx.statuses.offline) != 1 || fx.statuses.offline[0] != "agent-1" {
		t.Fatalf("担当者を離席させていない: %+v", fx.statuses.offline)
	}
	if len(fx.queue.enqueued) != 1 || fx.queue.enqueued[0].id != "ticket-1" || fx.queue.enqueued[0].score != 2_010_299 {
		t.Fatalf("待ち順へ戻していない: %+v", fx.queue.enqueued)
	}
	if noticeType(t, fx.notices) != "ticket_returned" || fx.audit.entries[0].Action != entity.AuditTicketReleased {
		t.Fatalf("待ち戻しの知らせか記録が違う: notices=%d audit=%+v", len(fx.notices.messages), fx.audit.entries)
	}
}

func TestDeleteKeepsUserWhenQueueFails(t *testing.T) {
	fx := newAdminFixture()
	fx.users.byID["admin-1"] = adminUser()
	agent := agentUser()
	agent.Status = entity.StatusSuspended
	fx.users.byID["agent-1"] = agent
	fx.customers.byID["customer-1"] = entity.Customer{ID: "customer-1", Name: "サンプル", Plan: entity.PlanPro, SLAMinutes: 60}
	fx.statuses.toRelease = []entity.Ticket{{
		ID: "ticket-1", CustomerID: "customer-1", CreatedBy: "user-1", Severity: 1, CreatedAt: time.Now(),
	}}
	fx.queue.enqueueErr = errors.New("待ち順が落ちている")
	deleted, err := fx.delete.Execute(context.Background(), "access-admin-1-1", "agent-1")
	if err != nil || deleted.Status != entity.StatusDeleted {
		t.Fatalf("待ち順の失敗で削除を取り消している: %+v %v", deleted, err)
	}
	if noticeType(t, fx.notices) != "ticket_returned" {
		t.Fatal("待ち順の失敗で知らせを止めた")
	}
}

func TestChangeRoleReturnsAgentWork(t *testing.T) {
	fx := newAdminFixture()
	fx.users.byID["admin-1"] = adminUser()
	fx.users.byID["agent-1"] = agentUser()
	fx.customers.byID["customer-1"] = entity.Customer{ID: "customer-1", Name: "サンプル", Plan: entity.PlanPro, SLAMinutes: 60}
	fx.statuses.toRelease = []entity.Ticket{{
		ID: "ticket-1", CustomerID: "customer-1", CreatedBy: "user-1", Title: "障害", Severity: 2,
		CreatedAt: time.Now().Add(-2 * time.Hour),
	}}

	_, err := fx.role.Execute(context.Background(), "access-admin-1-1", "admin-1", "agent", "")
	sameAuthError(t, err, rule.ErrChangeOwnRole)
	_, err = fx.role.Execute(context.Background(), "access-admin-1-1", "agent-1", "applicant", " ")
	sameAuthError(t, err, rule.ErrApplicantNeedsCustomer)
	if len(fx.statuses.offline) != 0 {
		t.Fatal("拒否した役割変更で担当を外している")
	}

	changed, err := fx.role.Execute(context.Background(), "access-admin-1-1", "agent-1", "applicant", "customer-1")
	if err != nil {
		t.Fatal(err)
	}
	if changed.Role != entity.RoleApplicant || changed.CustomerID != "customer-1" || changed.AuthVersion != 2 {
		t.Fatalf("役割が違う: %+v", changed)
	}
	if len(fx.queue.enqueued) != 1 || fx.queue.enqueued[0].score != 2_010_299 {
		t.Fatalf("待ち順へ戻していない: %+v", fx.queue.enqueued)
	}
	if len(fx.audit.entries) != 2 || fx.audit.entries[0].Action != entity.AuditRoleChanged || fx.audit.entries[0].Details != "役割を担当者から申請者にしました" {
		t.Fatalf("役割の記録が違う: %+v", fx.audit.entries)
	}
	if fx.audit.entries[1].Action != entity.AuditTicketReleased || noticeType(t, fx.notices) != "ticket_returned" {
		t.Fatalf("待ち戻しの記録が違う: %+v", fx.audit.entries)
	}
}

type adminFixture struct {
	users     *authUsers
	customers *memCustomers
	statuses  *memStatuses
	queue     *memQueue
	notices   *memNotices
	audit     *memAudit
	screens   *closedScreens
	create    *CreateAgent
	list      *ListUsers
	suspend   *SuspendUser
	resume    *ResumeUser
	link      *LinkApplicant
	delete    *DeleteUser
	role      *ChangeRole
}

func newAdminFixture() *adminFixture {
	fx := &adminFixture{
		users:     &authUsers{byEmail: map[string]entity.User{}, byID: map[string]entity.User{}},
		customers: &memCustomers{byID: map[string]entity.Customer{}},
		statuses:  &memStatuses{},
		queue:     &memQueue{},
		notices:   &memNotices{},
		audit:     &memAudit{},
		screens:   &closedScreens{},
	}
	current := NewCurrentUser(fx.users, fixedTokens{})
	audit := NewAuditLog(fx.audit)
	fx.create = NewCreateAgent(fx.users, current, &plainPassword{})
	fx.list = NewListUsers(fx.users, current)
	fx.suspend = NewSuspendUser(fx.users, current, fx.screens, audit)
	fx.resume = NewResumeUser(fx.users, current)
	fx.link = NewLinkApplicant(fx.users, fx.customers, current, audit)
	fx.delete = NewDeleteUser(fx.users, fx.customers, fx.statuses, fx.queue, current, fx.notices, audit)
	fx.role = NewChangeRole(fx.users, fx.customers, fx.statuses, fx.queue, current, fx.notices, audit)
	return fx
}
