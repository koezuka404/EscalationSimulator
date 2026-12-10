package usecase

import (
	"context"
	"sync"
	"testing"
	"time"

	"escalator/entity"
	"escalator/port"
	"escalator/rule"
)

func TestRunDemoCreatesOneTicket(t *testing.T) {
	fx := newDemoFixture()
	fx.users.byID["admin-1"] = adminUser()
	fx.users.byID["agent-1"] = agentUser()
	fx.users.applicants = []entity.User{{ID: "user-1", Role: entity.RoleApplicant, CustomerID: "customer-1", Status: entity.StatusActive}}
	fx.customers.listed = []entity.Customer{{ID: "customer-1", Name: "サンプル", Plan: entity.PlanPro, SLAMinutes: 60}}
	_, err := fx.demo.Start(context.Background(), "access-agent-1-1", 1, 1, entity.DemoEven)
	sameAuthError(t, err, rule.ErrForbidden)
	_, err = fx.demo.Start(context.Background(), "access-admin-1-1", 0, 1, entity.DemoEven)
	sameAuthError(t, err, rule.ErrInvalidDemoCount)
	fx.users.applicants = []entity.User{{ID: "user-1", CustomerID: ""}}
	_, err = fx.demo.Start(context.Background(), "access-admin-1-1", 1, 1, entity.DemoEven)
	sameAuthError(t, err, rule.ErrDemoNeedsApplicant)

	fx.users.applicants = []entity.User{{ID: "user-1", Role: entity.RoleApplicant, CustomerID: "customer-1"}}
	run, err := fx.demo.Start(context.Background(), "access-admin-1-1", 1, 1, entity.DemoEven)
	if err != nil || run.ID != "demo-1" || run.StartedBy != "admin-1" {
		t.Fatalf("開始が違う: %+v %v", run, err)
	}
	waitUntil(t, func() bool {
		finished := fx.demos.snapshotFinished()
		return len(finished) == 1 && finished[0].Status == entity.DemoCompleted
	})
	if len(fx.tickets.saved) != 1 || fx.tickets.saved[0].CreatedBy != "user-1" || fx.tickets.saved[0].Title != "デモの問い合わせ 1" {
		t.Fatalf("デモの問い合わせが違う: %+v", fx.tickets.saved)
	}
	if !auditHas(fx.audit, entity.AuditDemoStarted) {
		t.Fatalf("開始の記録が違う: %+v", fx.audit.entries)
	}
}

func TestRunDemoStopCancelsTheLoop(t *testing.T) {
	fx := newDemoFixture()
	fx.users.byID["admin-1"] = adminUser()
	fx.users.applicants = []entity.User{{ID: "user-1", CustomerID: "customer-1"}}
	fx.customers.listed = []entity.Customer{{ID: "customer-1", Name: "サンプル", Plan: entity.PlanFree, SLAMinutes: 120}}
	if _, err := fx.demo.Start(context.Background(), "access-admin-1-1", 50, 10, entity.DemoIncident); err != nil {
		t.Fatal(err)
	}
	stopped, err := fx.demo.Stop(context.Background(), "access-admin-1-1")
	if err != nil || stopped.Status != entity.DemoStopped {
		t.Fatalf("停止が違う: %+v %v", stopped, err)
	}
	waitUntil(t, func() bool {
		finished := fx.demos.snapshotFinished()
		return len(finished) == 1 && finished[0].Status == entity.DemoStopped
	})
	if !auditHas(fx.audit, entity.AuditDemoStopped) {
		t.Fatalf("停止の記録が違う: %+v", fx.audit.entries)
	}
}

func TestRunDemoMapsStoreErrors(t *testing.T) {
	fx := newDemoFixture()
	fx.users.byID["admin-1"] = adminUser()
	fx.users.applicants = []entity.User{{ID: "user-1", CustomerID: "customer-1"}}
	fx.customers.listed = []entity.Customer{{ID: "customer-1", Plan: entity.PlanPro, SLAMinutes: 60}}
	fx.demos.startErr = port.ErrDemoRunning
	_, err := fx.demo.Start(context.Background(), "access-admin-1-1", 1, 1, entity.DemoEven)
	sameAuthError(t, err, rule.ErrDemoRunning)
	fx.demos.startErr = nil
	fx.demos.stopErr = port.ErrDemoNotRunning
	_, err = fx.demo.Stop(context.Background(), "access-admin-1-1")
	sameAuthError(t, err, rule.ErrDemoNotRunning)
	fx.demos.closeErr = port.ErrDemoNotRunning
	err = fx.demo.Recover(context.Background())
	sameAuthError(t, err, port.ErrDemoNotRunning)
}

func TestDemoPickers(t *testing.T) {
	only := entity.Customer{ID: "customer-1", Plan: entity.PlanEnterprise}
	if pickCustomer(entity.DemoIncident, []entity.Customer{only}).ID != "customer-1" {
		t.Fatal("顧客が1件なのに別の顧客を選んでいる")
	}
	if customerWeight(entity.DemoEven, entity.PlanEnterprise) != 1 || customerWeight(entity.DemoIncident, entity.PlanEnterprise) != 4 || customerWeight(entity.DemoIncident, entity.PlanPro) != 2 || customerWeight(entity.DemoIncident, entity.PlanFree) != 1 {
		t.Fatal("プランの重さが違う")
	}
	if pickCategory(entity.DemoIncident, 4) != entity.CategoryIncident || pickCategory(entity.DemoIncident, 2) != entity.CategoryBug || pickCategory(entity.DemoIncident, 1) != entity.CategoryQuestion {
		t.Fatal("障害のときの種類が違う")
	}
	for i := 0; i < 20; i++ {
		severity := pickSeverity(entity.DemoEven)
		if severity < 1 || severity > 4 {
			t.Fatalf("緊急度が範囲外: %d", severity)
		}
	}
	grouped := applicantsByCustomer([]entity.User{{ID: "user-1", CustomerID: ""}, {ID: "user-2", CustomerID: "customer-1"}})
	if len(grouped["customer-1"]) != 1 || len(eligibleCustomers([]entity.Customer{{ID: "customer-1"}, {ID: "customer-2"}}, grouped)) != 1 {
		t.Fatal("申請者がいない顧客をデモの対象にしている")
	}
}

type demoFixture struct {
	users     *authUsers
	tickets   *memTickets
	customers *memCustomers
	demos     *memDemos
	demo      *RunDemo
	audit     *memAudit
}

func newDemoFixture() *demoFixture {
	fx := &demoFixture{
		users:     &authUsers{byEmail: map[string]entity.User{}, byID: map[string]entity.User{}},
		tickets:   &memTickets{byID: map[string]entity.Ticket{}},
		customers: &memCustomers{byID: map[string]entity.Customer{}},
		demos:     &memDemos{},
		audit:     &memAudit{},
	}
	current := NewCurrentUser(fx.users, fixedTokens{})
	notices := &memNotices{}
	queue := &memQueue{}
	create := NewCreateTicket(fx.tickets, fx.customers, current, queue, notices, NewAuditLog(fx.audit))
	fx.demo = NewRunDemo(fx.users, fx.customers, fx.demos, create, notices, NewAuditLog(fx.audit))
	return fx
}

func auditHas(log *memAudit, action string) bool {
	for _, entry := range log.entries {
		if entry.Action == action {
			return true
		}
	}
	return false
}

func waitUntil(t *testing.T, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if done() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("デモが終わらなかった")
}

type memDemos struct {
	mu        sync.Mutex
	started   []entity.DemoRun
	finished  []entity.DemoRun
	startErr  error
	addErr    error
	stopErr   error
	finishErr error
	closeErr  error
	closed    bool
}

func (d *memDemos) snapshotFinished() []entity.DemoRun {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]entity.DemoRun, len(d.finished))
	copy(out, d.finished)
	return out
}

func (d *memDemos) Start(ctx context.Context, run entity.DemoRun) (entity.DemoRun, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.startErr != nil {
		return entity.DemoRun{}, d.startErr
	}
	run.ID = "demo-1"
	run.Status = entity.DemoRunning
	d.started = append(d.started, run)
	return run, nil
}

func (d *memDemos) AddGenerated(ctx context.Context, id string) (entity.DemoRun, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.addErr != nil {
		return entity.DemoRun{}, d.addErr
	}
	return entity.DemoRun{ID: id, Status: entity.DemoRunning, GeneratedCount: 1}, nil
}

func (d *memDemos) Finish(ctx context.Context, id, status string, at time.Time) (entity.DemoRun, bool, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.finishErr != nil {
		return entity.DemoRun{}, false, d.finishErr
	}
	run := entity.DemoRun{ID: id, Status: status, StartedBy: "admin-1"}
	d.finished = append(d.finished, run)
	return run, true, nil
}

func (d *memDemos) StopRunning(ctx context.Context, at time.Time) (entity.DemoRun, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.stopErr != nil {
		return entity.DemoRun{}, d.stopErr
	}
	return entity.DemoRun{ID: "demo-1", StartedBy: "admin-1", Status: entity.DemoStopped}, nil
}

func (d *memDemos) CloseInterrupted(ctx context.Context, at time.Time) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.closed = true
	return d.closeErr
}
