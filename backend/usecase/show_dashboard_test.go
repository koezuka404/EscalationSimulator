package usecase

import (
	"context"
	"testing"
	"time"

	"escalator/entity"
	"escalator/port"
	"escalator/rule"
)

func TestShowDashboardCollectsNumbers(t *testing.T) {
	fx := newDashboardFixture()
	fx.users.byID["admin-1"] = adminUser()
	fx.users.byID["agent-1"] = agentUser()
	closed := time.Now().Add(-30 * time.Minute)
	fx.tickets.dashboard = []entity.Ticket{
		{ID: "wait-late", Status: entity.TicketOpen, CustomerID: "customer-1", CreatedAt: time.Now().Add(-2 * time.Hour)},
		{ID: "wait-new", Status: entity.TicketOpen, CustomerID: "customer-1", CreatedAt: time.Now()},
		{ID: "busy", Status: entity.TicketInProgress, CustomerID: "customer-1", CreatedAt: time.Now().Add(-time.Hour)},
		{
			ID: "done", Status: entity.TicketClosed, CustomerID: "customer-1",
			CreatedAt: time.Now().Add(-3 * time.Hour), FirstClaimedAt: time.Now().Add(-2 * time.Hour),
			ClaimedAt: closed.Add(-60 * time.Minute), ClosedAt: closed, OverdueClaimedAt: time.Now().Add(-time.Hour),
		},
		{
			ID: "old", Status: entity.TicketClosed, CustomerID: "customer-1",
			CreatedAt: time.Now().Add(-40 * time.Hour), ClaimedAt: time.Now().Add(-31 * time.Hour),
			ClosedAt: time.Now().Add(-30 * time.Hour), OverdueClaimedAt: time.Now().Add(-30 * time.Hour),
		},
	}
	fx.customers.listed = []entity.Customer{{ID: "customer-1", Name: "サンプル", Plan: entity.PlanPro, SLAMinutes: 15}}
	fx.statuses.items = []port.AgentStatusView{
		{UserID: "agent-1", Status: string(entity.AgentAvailable)},
		{UserID: "agent-2", Status: string(entity.AgentBusy)},
		{UserID: "agent-3", Status: string(entity.AgentOffline)},
		{UserID: "agent-4", Status: "other"},
	}
	_, err := fx.dashboard.Execute(context.Background(), "access-agent-1-1")
	sameAuthError(t, err, rule.ErrForbidden)
	numbers, err := fx.dashboard.Execute(context.Background(), "access-admin-1-1")
	if err != nil {
		t.Fatal(err)
	}
	if numbers.WaitingCount != 2 || numbers.InProgressCount != 1 || numbers.OverdueCount != 1 || numbers.Overdue24hCount != 1 {
		t.Fatalf("件数が違う: %+v", numbers)
	}
	if numbers.AverageHandleMinutes != 60 || numbers.AverageFirstResponseMinutes != 60 {
		t.Fatalf("平均が違う: %+v", numbers)
	}
	if numbers.AvailableCount != 1 || numbers.BusyCount != 1 || numbers.OfflineCount != 1 {
		t.Fatalf("稼働が違う: %+v", numbers)
	}
	fx.dashboard.Publish(context.Background(), fx.notices)
	if len(fx.notices.messages) != 1 || !fx.notices.messages[0].Admins || noticeTypes(t, fx.notices)[0] != "dashboard_updated" {
		t.Fatalf("管理者への知らせが違う: %+v", fx.notices.messages)
	}
	fx.tickets.dashboardErr = port.ErrQueueUnavailable
	fx.notices.messages = nil
	fx.dashboard.Publish(context.Background(), fx.notices)
	if len(fx.notices.messages) != 0 {
		t.Fatal("数字をまとめられないのに知らせを送っている")
	}
}

type dashboardFixture struct {
	users     *authUsers
	tickets   *memTickets
	customers *memCustomers
	statuses  *memStatuses
	notices   *memNotices
	dashboard *ShowDashboard
}

func newDashboardFixture() *dashboardFixture {
	fx := &dashboardFixture{
		users:     &authUsers{byEmail: map[string]entity.User{}, byID: map[string]entity.User{}},
		tickets:   &memTickets{byID: map[string]entity.Ticket{}},
		customers: &memCustomers{byID: map[string]entity.Customer{}},
		statuses:  &memStatuses{},
		notices:   &memNotices{},
	}
	fx.dashboard = NewShowDashboard(fx.tickets, fx.customers, fx.statuses, NewCurrentUser(fx.users, fixedTokens{}))
	return fx
}
