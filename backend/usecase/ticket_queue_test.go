package usecase

import (
	"context"
	"testing"
	"time"

	"escalator/entity"
	"escalator/port"
	"escalator/rule"
)

func TestClaimNextTicket(t *testing.T) {
	fx := newQueueFixture()
	fx.users.byID["agent-1"] = agentUser()
	fx.claims.ticket = entity.Ticket{ID: "ticket-1", Title: "障害", CreatedBy: "user-1"}
	claimed, err := fx.claim.Execute(context.Background(), "access-agent-1-1")
	if err != nil {
		t.Fatal(err)
	}
	if claimed.ID != "ticket-1" || fx.claims.agentID != "agent-1" || !fx.claims.overdue {
		t.Fatalf("引き取りが違う: %+v agent=%s overdue=%v", claimed, fx.claims.agentID, fx.claims.overdue)
	}
	if noticeType(t, fx.notices) != "ticket_claimed" || !fx.notices.messages[0].Staff || fx.notices.messages[0].ApplicantID != "user-1" {
		t.Fatalf("知らせが違う: %+v", fx.notices.messages)
	}
	if len(fx.audit.entries) != 1 || fx.audit.entries[0].Action != entity.AuditTicketClaimed {
		t.Fatalf("引き取りの記録が違う: %+v", fx.audit.entries)
	}
}

func TestClaimNextTicketRejectsOtherRoles(t *testing.T) {
	fx := newQueueFixture()
	fx.users.byID["user-1"] = applicantUser()
	fx.users.byID["admin-1"] = adminUser()
	_, err := fx.claim.Execute(context.Background(), "")
	sameAuthError(t, err, rule.ErrUnauthenticated)
	_, err = fx.claim.Execute(context.Background(), "access-user-1-1")
	sameAuthError(t, err, rule.ErrClaimAgent)
	_, err = fx.claim.Execute(context.Background(), "access-admin-1-1")
	sameAuthError(t, err, rule.ErrClaimAgent)
	if fx.claims.checked {
		t.Fatal("担当者以外が引き取りを始めている")
	}
}

func TestClaimNextTicketMapsStoreErrors(t *testing.T) {
	fx := newQueueFixture()
	fx.users.byID["agent-1"] = agentUser()
	cases := []struct {
		name string
		err  error
		want error
	}{
		{name: "空", err: port.ErrQueueEmpty, want: rule.ErrQueueEmpty},
		{name: "対応中", err: port.ErrAgentBusy, want: rule.ErrAgentBusy},
		{name: "待機中でない", err: port.ErrNotWaiting, want: rule.ErrNotWaiting},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fx.claims.err = tc.err
			_, err := fx.claim.Execute(context.Background(), "access-agent-1-1")
			sameAuthError(t, err, tc.want)
		})
	}
	if len(fx.audit.entries) != 0 || len(fx.queue.replacedIDs) != 0 {
		t.Fatal("失敗した引き取りを記録している")
	}
}

func TestClaimNextTicketRebuildsAfterMismatch(t *testing.T) {
	fx := newQueueFixture()
	fx.users.byID["agent-1"] = agentUser()
	fx.claims.err = port.ErrQueueMismatch
	fx.tickets.open = []entity.Ticket{{
		ID:         "ticket-1",
		CustomerID: "customer-1",
		CreatedBy:  "user-1",
		Title:      "障害",
		Severity:   2,
		CreatedAt:  time.Now().Add(-2 * time.Hour),
	}}
	fx.customers.listed = []entity.Customer{{
		ID: "customer-1", Name: "サンプル", Plan: entity.PlanPro, SLAMinutes: 60,
	}}
	_, err := fx.claim.Execute(context.Background(), "access-agent-1-1")
	sameAuthError(t, err, rule.ErrQueueUnavailable)
	if len(fx.queue.replacedIDs) != 1 || fx.queue.replacedIDs[0] != "ticket-1" || fx.queue.replacedScores[0] != 2_010_299 {
		t.Fatalf("待ち順を作り直していない: ids=%v scores=%v", fx.queue.replacedIDs, fx.queue.replacedScores)
	}
	if !fx.locks.unlocked || fx.locks.key != PriorityLockKey {
		t.Fatalf("やり直しの鍵が違う: %+v", fx.locks)
	}
	if len(fx.audit.entries) != 0 {
		t.Fatal("食い違いを引き取りとして記録している")
	}
}

func TestClaimNextTicketSkipsRebuildWhenLockIsBusy(t *testing.T) {
	fx := newQueueFixture()
	fx.users.byID["agent-1"] = agentUser()
	fx.claims.err = port.ErrQueueMismatch
	fx.locks.ok = false
	_, err := fx.claim.Execute(context.Background(), "access-agent-1-1")
	sameAuthError(t, err, rule.ErrQueueUnavailable)
	if len(fx.queue.replacedIDs) != 0 {
		t.Fatal("別のやり直し中なのに待ち順を作り直している")
	}

	fx.locks.ok = true
	fx.locks.err = context.Canceled
	_, err = fx.claim.Execute(context.Background(), "access-agent-1-1")
	sameAuthError(t, err, rule.ErrQueueUnavailable)
	if len(fx.queue.replacedIDs) != 0 {
		t.Fatal("鍵を取れなかったのに待ち順を作り直している")
	}
}

func TestListWaitingTicketsOrdersByScore(t *testing.T) {
	fx := newQueueFixture()
	fx.users.byID["agent-1"] = agentUser()
	fx.users.byID["user-1"] = applicantUser()
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	earlier := now.Add(-40 * time.Minute)
	later := now.Add(-10 * time.Minute)
	open := []entity.Ticket{
		{ID: "low-late", Title: "遅い低点", Severity: 1, PriorityScore: 100, CustomerID: "free", CreatedAt: later},
		{ID: "high", Title: "高点", Severity: 4, PriorityScore: 500, CustomerID: "pro", CreatedAt: later, AssigneeID: "agent-1"},
		{ID: "low-early", Title: "早い低点", Severity: 1, PriorityScore: 100, CustomerID: "free", CreatedAt: earlier},
		{ID: "b-tie", Title: "同時B", Severity: 1, PriorityScore: 100, CustomerID: "missing", CreatedAt: earlier},
		{ID: "a-tie", Title: "同時A", Severity: 1, PriorityScore: 100, CustomerID: "missing", CreatedAt: earlier},
	}
	customers := []entity.Customer{
		{ID: "free", Name: "無料", Plan: entity.PlanFree, SLAMinutes: 15},
		{ID: "pro", Name: "上位", Plan: entity.PlanPro, SLAMinutes: 15},
	}
	waiting := arrangeWaiting(open, customers, now)
	got := make([]string, len(waiting))
	for i, ticket := range waiting {
		got[i] = ticket.ID
		if ticket.Rank != i+1 {
			t.Fatalf("順位が違う: %+v", ticket)
		}
	}
	want := []string{"high", "a-tie", "b-tie", "low-early", "low-late"}
	if len(got) != len(want) {
		t.Fatalf("件数が違う: %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("順が違う: got %v want %v", got, want)
		}
	}
	if !waiting[3].Overdue || waiting[3].OverdueMinutes != 25 || waiting[3].RemainingMinutes != 0 || waiting[3].CustomerName != "無料" {
		t.Fatalf("超過が違う: %+v", waiting[3])
	}
	if waiting[0].Overdue || waiting[0].OverdueMinutes != 0 || waiting[0].RemainingMinutes != 5 || waiting[0].Plan != entity.PlanPro {
		t.Fatalf("担当後も超過している: %+v", waiting[0])
	}
	if waiting[1].CustomerName != "" || waiting[1].Overdue {
		t.Fatalf("顧客が無い行が違う: %+v", waiting[1])
	}

	fx.tickets.open = open
	fx.customers.listed = customers
	_, err := fx.waiting.Execute(context.Background(), "access-user-1-1")
	sameAuthError(t, err, rule.ErrQueueForbidden)
	listed, err := fx.waiting.Execute(context.Background(), "access-agent-1-1")
	if err != nil || len(listed) != 5 || listed[0].ID != "high" {
		t.Fatalf("一覧が違う: %+v %v", listed, err)
	}
}

func TestQueueSnapshotReturnsAgents(t *testing.T) {
	fx := newQueueFixture()
	fx.tickets.open = []entity.Ticket{{
		ID: "ticket-1", Title: "障害", Severity: 2, PriorityScore: 10, CustomerID: "customer-1", CreatedAt: time.Now(),
	}}
	fx.customers.listed = []entity.Customer{{
		ID: "customer-1", Name: "サンプル", Plan: entity.PlanPro, SLAMinutes: 60,
	}}
	fx.statuses.items = []port.AgentStatusView{
		{UserID: "agent-1", Status: "available"},
		{UserID: "agent-2", Status: "offline"},
	}
	fx.users.names = map[string]string{"agent-1": "担当者", "agent-2": "二人目"}
	picture, err := fx.snapshot.Execute(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(picture.Tickets) != 1 || picture.Tickets[0].ID != "ticket-1" || picture.Tickets[0].CustomerName != "サンプル" {
		t.Fatalf("待ちが違う: %+v", picture.Tickets)
	}
	if len(picture.Agents) != 2 || picture.Agents[0].Name != "担当者" || picture.Agents[0].Status != "available" || picture.Agents[1].Name != "二人目" {
		t.Fatalf("稼働が違う: %+v", picture.Agents)
	}

	fx.statuses.err = port.ErrQueueUnavailable
	_, err = fx.snapshot.Execute(context.Background())
	sameAuthError(t, err, rule.ErrQueueUnavailable)
	fx.statuses.err = nil
	fx.users.namesErr = port.ErrUserNotFound
	_, err = fx.snapshot.Execute(context.Background())
	sameAuthError(t, err, rule.ErrUserNotFound)
}

type queueFixture struct {
	users     *authUsers
	tickets   *memTickets
	customers *memCustomers
	queue     *memQueue
	claims    *memClaims
	locks     *memLock
	notices   *memNotices
	audit     *memAudit
	statuses  *memStatuses
	claim     *ClaimNextTicket
	waiting   *ListWaitingTickets
	snapshot  *QueueSnapshot
}

func newQueueFixture() *queueFixture {
	fx := &queueFixture{
		users:     &authUsers{byEmail: map[string]entity.User{}, byID: map[string]entity.User{}},
		tickets:   &memTickets{byID: map[string]entity.Ticket{}},
		customers: &memCustomers{byID: map[string]entity.Customer{}},
		queue:     &memQueue{},
		claims:    &memClaims{},
		locks:     &memLock{ok: true},
		notices:   &memNotices{},
		audit:     &memAudit{},
		statuses:  &memStatuses{},
	}
	current := NewCurrentUser(fx.users, fixedTokens{})
	scores := NewRecalcOpenScores(fx.tickets, fx.customers, fx.queue, fx.notices)
	fx.claim = NewClaimNextTicket(fx.claims, fx.queue, current, fx.notices, scores, fx.locks, time.Minute, NewAuditLog(fx.audit))
	fx.waiting = NewListWaitingTickets(fx.tickets, fx.customers, current)
	fx.snapshot = NewQueueSnapshot(fx.tickets, fx.customers, fx.users, fx.statuses)
	return fx
}

type memClaims struct {
	ticket  entity.Ticket
	err     error
	agentID string
	overdue bool
	checked bool
}

func (c *memClaims) ClaimNext(ctx context.Context, agentID string, queue port.TicketQueue, overdue func(time.Time, int, time.Time) bool) (entity.Ticket, error) {
	c.checked = true
	c.agentID = agentID
	c.overdue = overdue(time.Now().Add(-2*time.Hour), 15, time.Now())
	if c.err != nil {
		return entity.Ticket{}, c.err
	}
	return c.ticket, nil
}

type memLock struct {
	ok        bool
	err       error
	key       string
	unlocked  bool
	unlockErr error
}

func (l *memLock) TryLock(ctx context.Context, key string, ttl time.Duration) (string, bool, error) {
	l.key = key
	if l.err != nil {
		return "", false, l.err
	}
	if !l.ok {
		return "", false, nil
	}
	return "token-1", true, nil
}

func (l *memLock) Unlock(ctx context.Context, key, token string) error {
	l.unlocked = true
	return l.unlockErr
}

type memStatuses struct {
	items        []port.AgentStatusView
	err          error
	offline      []string
	offlineErr   error
	available    []string
	availableErr error
	toRelease    []entity.Ticket
}

func (s *memStatuses) GoAvailable(ctx context.Context, agentID string, now time.Time) error {
	s.available = append(s.available, agentID)
	return s.availableErr
}

func (s *memStatuses) GoOffline(ctx context.Context, agentID string, now time.Time, scoreOf func(entity.Ticket) (int, error)) ([]entity.Ticket, error) {
	s.offline = append(s.offline, agentID)
	if s.offlineErr != nil {
		return nil, s.offlineErr
	}
	released := make([]entity.Ticket, 0, len(s.toRelease))
	for _, ticket := range s.toRelease {
		score, err := scoreOf(ticket)
		if err != nil {
			return nil, err
		}
		ticket.PriorityScore = score
		ticket.Status = entity.TicketOpen
		ticket.AssigneeID = ""
		released = append(released, ticket)
	}
	return released, nil
}

func (s *memStatuses) List(ctx context.Context) ([]port.AgentStatusView, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.items, nil
}
