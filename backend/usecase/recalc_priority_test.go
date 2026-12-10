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

func TestRecalcOpenScoresEnqueuesAndNotifiesOverdue(t *testing.T) {
	fx := newRecalcFixture()
	fx.tickets.open = []entity.Ticket{
		{ID: "ticket-1", CustomerID: "customer-1", CreatedBy: "user-1", Title: "障害", Severity: 2, CreatedAt: time.Now().Add(-2 * time.Hour)},
		{ID: "missing", CustomerID: "gone", Severity: 2, CreatedAt: time.Now()},
	}
	fx.customers.listed = []entity.Customer{{ID: "customer-1", Name: "サンプル", Plan: entity.PlanPro, SLAMinutes: 60}}
	fx.tickets.markOK = true
	if err := fx.scores.Execute(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(fx.queue.enqueued) != 1 || fx.queue.enqueued[0].id != "ticket-1" || fx.queue.enqueued[0].score != 2_010_299 {
		t.Fatalf("待ち順が違う: %+v", fx.queue.enqueued)
	}
	if noticeTypes(t, fx.notices)[0] != "sla_overdue" || fx.tickets.slaMarks[0] != "ticket-1" {
		t.Fatalf("超過の知らせが違う: marks=%v notices=%+v", fx.tickets.slaMarks, fx.notices.messages)
	}
}

func TestRecalcOpenScoresKeepsSavedScoreWhenQueueFails(t *testing.T) {
	fx := newRecalcFixture()
	fx.tickets.open = []entity.Ticket{{
		ID: "ticket-1", CustomerID: "customer-1", Severity: 1, CreatedAt: time.Now(),
	}}
	fx.customers.listed = []entity.Customer{{ID: "customer-1", Plan: entity.PlanFree, SLAMinutes: 120}}
	fx.queue.enqueueErr = errors.New("待ち順が落ちている")
	if err := fx.scores.Execute(context.Background()); err != nil || len(fx.tickets.openScores) != 1 {
		t.Fatalf("点数の保存を取り消している: scores=%v %v", fx.tickets.openScores, err)
	}
	fx.tickets.scoreMiss = true
	fx.queue.enqueued = nil
	if err := fx.scores.Execute(context.Background()); err != nil || len(fx.queue.enqueued) != 0 {
		t.Fatal("保存できなかった点数を待ち順へ載せている")
	}
}

func TestRecalcRebuildReplacesQueue(t *testing.T) {
	fx := newRecalcFixture()
	fx.tickets.open = []entity.Ticket{{
		ID: "ticket-1", CustomerID: "customer-1", Severity: 2, CreatedAt: time.Now().Add(-2 * time.Hour),
	}}
	fx.customers.listed = []entity.Customer{{ID: "customer-1", Plan: entity.PlanPro, SLAMinutes: 60}}
	if err := fx.scores.Rebuild(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(fx.queue.replacedIDs) != 1 || fx.queue.replacedScores[0] != 2_010_299 {
		t.Fatalf("作り直しが違う: %+v %+v", fx.queue.replacedIDs, fx.queue.replacedScores)
	}
	fx.tickets.listErr = port.ErrQueueUnavailable
	err := fx.scores.Rebuild(context.Background())
	sameAuthError(t, err, rule.ErrQueueUnavailable)
}

type recalcFixture struct {
	tickets   *memTickets
	customers *memCustomers
	queue     *memQueue
	notices   *memNotices
	scores    *RecalcOpenScores
}

func newRecalcFixture() *recalcFixture {
	fx := &recalcFixture{
		tickets:   &memTickets{byID: map[string]entity.Ticket{}},
		customers: &memCustomers{byID: map[string]entity.Customer{}},
		queue:     &memQueue{},
		notices:   &memNotices{},
	}
	fx.scores = NewRecalcOpenScores(fx.tickets, fx.customers, fx.queue, fx.notices)
	return fx
}
