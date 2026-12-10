package usecase

import (
	"context"
	"testing"
	"time"

	"escalator/entity"
	"escalator/port"
	"escalator/rule"
)

func TestListMyTicketsShowsOverdueAndAssignee(t *testing.T) {
	fx := newQueryFixture()
	fx.users.byID["user-1"] = applicantUser()
	fx.users.byID["agent-1"] = agentUser()
	fx.users.names = map[string]string{"agent-1": "担当者"}
	created := time.Now().Add(-2 * time.Hour)
	fx.tickets.mine = []entity.Ticket{
		{ID: "open-1", Title: "待ち", Severity: 2, Status: entity.TicketOpen, CustomerID: "customer-1", CreatedBy: "user-1", CreatedAt: created},
		{ID: "mine-2", Title: "対応中", Severity: 3, Status: entity.TicketInProgress, CustomerID: "customer-1", CreatedBy: "user-1", AssigneeID: "agent-1", CreatedAt: created},
		{ID: "other", Title: "他人", CreatedBy: "user-2", CreatedAt: created},
		{ID: "same", Title: "同じ担当", CustomerID: "customer-1", CreatedBy: "user-1", AssigneeID: "agent-1", CreatedAt: created},
	}
	fx.customers.listed = []entity.Customer{{ID: "customer-1", Name: "サンプル", Plan: entity.PlanPro, SLAMinutes: 15}}

	_, err := fx.mine.Execute(context.Background(), "access-agent-1-1")
	sameAuthError(t, err, rule.ErrMyTicketsForbidden)

	listed, err := fx.mine.Execute(context.Background(), "access-user-1-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 3 || listed[0].ID != "open-1" || listed[1].ID != "mine-2" {
		t.Fatalf("自分のチケットが違う: %+v", listed)
	}
	if !listed[0].Overdue || listed[0].RemainingMinutes != 0 || listed[0].OverdueMinutes < 100 || listed[0].AssigneeName != "" {
		t.Fatalf("対応待ちの超過が違う: %+v", listed[0])
	}
	if listed[1].Overdue || listed[1].RemainingMinutes != 0 || listed[1].AssigneeName != "担当者" {
		t.Fatalf("担当中の表示が違う: %+v", listed[1])
	}
	if len(fx.users.askedIDs) != 1 || fx.users.askedIDs[0] != "agent-1" {
		t.Fatalf("担当者の名前を重ねて探している: %+v", fx.users.askedIDs)
	}
}

func TestShowTicketHidesWhatTheActorCannotSee(t *testing.T) {
	fx := newQueryFixture()
	fx.users.byID["user-1"] = applicantUser()
	other := applicantUser()
	other.ID = "user-2"
	other.AuthVersion = 1
	fx.users.byID["user-2"] = other
	fx.users.byID["agent-1"] = agentUser()
	fx.users.byID["admin-1"] = adminUser()
	fx.users.names = map[string]string{"agent-1": "担当者", "agent-2": "メモ係", "admin-1": "管理者"}
	fx.tickets.byID["ticket-1"] = entity.Ticket{
		ID: "ticket-1", CustomerID: "customer-1", CreatedBy: "user-1", Title: "障害", AssigneeID: "agent-1", Status: entity.TicketInProgress,
	}
	when := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	fx.tickets.shownNotes = []entity.WorkNote{{ID: "note-1", UserID: "agent-2", Body: "確認した", CreatedAt: when}}
	fx.tickets.shownChanges = []entity.SeverityChange{{FromSeverity: 2, ToSeverity: 4, Reason: "広がった", ChangedBy: "admin-1", CreatedAt: when}}
	fx.customers.byID["customer-1"] = entity.Customer{ID: "customer-1", Name: "サンプル", Plan: entity.PlanPro, SLAMinutes: 60}

	_, err := fx.show.Execute(context.Background(), "access-user-2-1", "ticket-1")
	sameAuthError(t, err, rule.ErrTicketNotFound)
	hidden := fx.tickets.byID["ticket-1"]
	hidden.AssigneeID = "agent-2"
	fx.tickets.byID["ticket-1"] = hidden
	_, err = fx.show.Execute(context.Background(), "access-agent-1-1", "ticket-1")
	sameAuthError(t, err, rule.ErrTicketHidden)

	hidden.AssigneeID = "agent-1"
	hidden.Status = entity.TicketOpen
	fx.tickets.byID["ticket-1"] = hidden
	detail, err := fx.show.Execute(context.Background(), "access-agent-1-1", "ticket-1")
	if err != nil {
		t.Fatal(err)
	}
	if detail.CustomerName != "サンプル" || detail.Plan != entity.PlanPro || detail.AssigneeName != "担当者" {
		t.Fatalf("詳細の顧客か担当が違う: %+v", detail)
	}
	if len(detail.WorkNotes) != 1 || detail.WorkNotes[0].AuthorName != "メモ係" || detail.WorkNotes[0].Body != "確認した" {
		t.Fatalf("メモが違う: %+v", detail.WorkNotes)
	}
	if len(detail.SeverityChanges) != 1 || detail.SeverityChanges[0].ChangedByName != "管理者" || detail.SeverityChanges[0].ToSeverity != 4 {
		t.Fatalf("緊急度の履歴が違う: %+v", detail.SeverityChanges)
	}
	if len(fx.users.askedIDs) != 3 || fx.users.askedIDs[0] != "agent-1" || fx.users.askedIDs[1] != "agent-2" || fx.users.askedIDs[2] != "admin-1" {
		t.Fatalf("名前の引き方が違う: %+v", fx.users.askedIDs)
	}

	fx.customers.findErr = port.ErrCustomerNotFound
	detail, err = fx.show.Execute(context.Background(), "access-admin-1-1", "ticket-1")
	if err != nil || detail.CustomerName != "" || detail.Ticket.ID != "ticket-1" {
		t.Fatalf("顧客が無い詳細を落としている: %+v %v", detail, err)
	}
}

func TestSearchTicketsKeepsTheFilter(t *testing.T) {
	fx := newQueryFixture()
	fx.users.byID["admin-1"] = adminUser()
	fx.users.byID["agent-1"] = agentUser()
	fx.users.names = map[string]string{"agent-1": "担当者"}
	created := time.Now().Add(-2 * time.Hour)
	fx.tickets.found = []entity.Ticket{{
		ID: "ticket-1", Title: "障害", Severity: 3, Status: entity.TicketInProgress,
		CustomerID: "customer-1", AssigneeID: "agent-1", PriorityScore: 30, CreatedAt: created,
	}}
	fx.customers.listed = []entity.Customer{{ID: "customer-1", Name: "サンプル", Plan: entity.PlanEnterprise, SLAMinutes: 15}}

	_, err := fx.search.Execute(context.Background(), "access-agent-1-1", "", 0, "", "")
	sameAuthError(t, err, rule.ErrForbidden)
	_, err = fx.search.Execute(context.Background(), "access-admin-1-1", "done", 0, "", "")
	sameAuthError(t, err, rule.ErrInvalidTicketStatus)
	_, err = fx.search.Execute(context.Background(), "access-admin-1-1", "", 5, "", "")
	sameAuthError(t, err, rule.ErrInvalidSeverity)

	found, err := fx.search.Execute(context.Background(), "access-admin-1-1", "in_progress", 3, "customer-1", "agent-1")
	if err != nil {
		t.Fatal(err)
	}
	if fx.tickets.lastFilter.Status != "in_progress" || fx.tickets.lastFilter.Severity != 3 || fx.tickets.lastFilter.CustomerID != "customer-1" || fx.tickets.lastFilter.AssigneeID != "agent-1" {
		t.Fatalf("条件が違う: %+v", fx.tickets.lastFilter)
	}
	if len(found) != 1 || found[0].CustomerName != "サンプル" || found[0].Plan != entity.PlanEnterprise || found[0].AssigneeName != "担当者" {
		t.Fatalf("検索結果が違う: %+v", found)
	}
	if found[0].Overdue || found[0].RemainingMinutes != 0 || found[0].PriorityScore != 30 {
		t.Fatalf("担当中の残りが違う: %+v", found[0])
	}

	_, err = fx.search.Execute(context.Background(), "access-admin-1-1", "", 0, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if fx.tickets.lastFilter != (port.TicketFilter{}) {
		t.Fatalf("空の条件を埋めている: %+v", fx.tickets.lastFilter)
	}
}

type queryFixture struct {
	users     *authUsers
	tickets   *memTickets
	customers *memCustomers
	mine      *ListMyTickets
	show      *ShowTicket
	search    *SearchTickets
}

func newQueryFixture() *queryFixture {
	fx := &queryFixture{
		users:     &authUsers{byEmail: map[string]entity.User{}, byID: map[string]entity.User{}},
		tickets:   &memTickets{byID: map[string]entity.Ticket{}},
		customers: &memCustomers{byID: map[string]entity.Customer{}},
	}
	current := NewCurrentUser(fx.users, fixedTokens{})
	fx.mine = NewListMyTickets(fx.tickets, fx.customers, fx.users, current)
	fx.show = NewShowTicket(fx.tickets, fx.customers, fx.users, current)
	fx.search = NewSearchTickets(fx.tickets, fx.customers, fx.users, current)
	return fx
}
