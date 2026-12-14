package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"escalator/entity"
	"escalator/port"
	"escalator/rule"
)

func TestCreateTicketScoresAndQueues(t *testing.T) {
	fx := newTicketFixture()
	fx.users.byID["user-1"] = applicantUser()
	saved, err := fx.create.Execute(context.Background(), "access-user-1-1", "  障害  ", "  詳細  ", "incident", 2)
	if err != nil {
		t.Fatal(err)
	}
	if saved.ID != "ticket-1" || saved.Title != "障害" || saved.Description != "詳細" || saved.Status != entity.TicketOpen {
		t.Fatalf("保存内容が違う: %+v", saved)
	}
	if saved.CustomerID != "customer-1" || saved.CreatedBy != "user-1" || saved.PriorityScore != 2_000_200 {
		t.Fatalf("顧客か点数が違う: %+v", saved)
	}
	if len(fx.queue.enqueued) != 1 || fx.queue.enqueued[0].id != "ticket-1" || fx.queue.enqueued[0].score != 2_000_200 {
		t.Fatalf("待ち順が違う: %+v", fx.queue.enqueued)
	}
	if noticeType(t, fx.notices) != "ticket_created" || !fx.notices.messages[0].Staff || fx.notices.messages[0].ApplicantID != "user-1" {
		t.Fatalf("知らせが違う: %+v", fx.notices.messages)
	}
	if len(fx.audit.entries) != 1 || fx.audit.entries[0].Action != entity.AuditTicketCreated {
		t.Fatalf("起票の記録が違う: %+v", fx.audit.entries)
	}
}

func TestCreateTicketRejectsRoleAndMissingCustomer(t *testing.T) {
	fx := newTicketFixture()
	fx.users.byID["agent-1"] = agentUser()
	_, err := fx.create.Execute(context.Background(), "access-agent-1-1", "障害", "詳細", "incident", 2)
	sameAuthError(t, err, rule.ErrTicketApplicant)
	if len(fx.tickets.saved) != 0 {
		t.Fatal("申請者以外の起票を保存している")
	}

	applicant := applicantUser()
	applicant.CustomerID = ""
	fx.users.byID["user-1"] = applicant
	_, err = fx.create.Execute(context.Background(), "access-user-1-1", "障害", "詳細", "incident", 2)
	sameAuthError(t, err, rule.ErrCustomerRequired)

	fx.users.byID["user-1"] = applicantUser()
	fx.customers.findErr = port.ErrCustomerNotFound
	_, err = fx.create.Execute(context.Background(), "access-user-1-1", "障害", "詳細", "incident", 2)
	sameAuthError(t, err, rule.ErrCustomerNotFound)

	fx.customers.findErr = nil
	_, err = fx.create.Execute(context.Background(), "access-user-1-1", "  ", "詳細", "incident", 2)
	sameAuthError(t, err, rule.ErrInvalidTitle)
	_, err = fx.create.Execute(context.Background(), "access-user-1-1", "障害", "詳細", "internal", 2)
	sameAuthError(t, err, rule.ErrInvalidCategory)
}

func TestCreateTicketKeepsSavedTicketWhenQueueFails(t *testing.T) {
	fx := newTicketFixture()
	fx.users.byID["user-1"] = applicantUser()
	fx.queue.enqueueErr = errors.New("待ち順が落ちている")
	saved, err := fx.create.Execute(context.Background(), "access-user-1-1", "障害", "詳細", "incident", 2)
	if err != nil || saved.ID != "ticket-1" {
		t.Fatalf("待ち順の失敗で起票を取り消している: %+v %v", saved, err)
	}
	if len(fx.audit.entries) != 1 || noticeType(t, fx.notices) != "ticket_created" {
		t.Fatal("待ち順の失敗で記録や知らせを止めた")
	}
}

func TestCloseTicketByAssignee(t *testing.T) {
	fx := newTicketFixture()
	fx.users.byID["agent-1"] = agentUser()
	fx.tickets.byID["ticket-1"] = inProgressTicket("agent-1")
	closed, err := fx.close.Execute(context.Background(), "access-agent-1-1", "ticket-1", "  直した  ")
	if err != nil {
		t.Fatal(err)
	}
	if closed.Status != entity.TicketClosed || closed.CloseComment != "直した" {
		t.Fatalf("完了内容が違う: %+v", closed)
	}
	if len(fx.queue.removed) != 1 || fx.queue.removed[0] != "ticket-1" {
		t.Fatalf("待ち順から外していない: %+v", fx.queue.removed)
	}
	if noticeType(t, fx.notices) != "ticket_closed" || fx.audit.entries[0].Action != entity.AuditTicketClosed {
		t.Fatal("完了の知らせか記録が無い")
	}
}

func TestCloseTicketRejectsOthersAndOpenTickets(t *testing.T) {
	fx := newTicketFixture()
	fx.users.byID["agent-1"] = agentUser()
	fx.users.byID["user-1"] = applicantUser()
	fx.users.byID["admin-1"] = adminUser()
	fx.tickets.byID["ticket-1"] = inProgressTicket("agent-2")
	_, err := fx.close.Execute(context.Background(), "access-agent-1-1", "ticket-1", "直した")
	sameAuthError(t, err, rule.ErrCloseForbidden)
	_, err = fx.close.Execute(context.Background(), "access-user-1-1", "ticket-1", "直した")
	sameAuthError(t, err, rule.ErrCloseForbidden)

	open := inProgressTicket("agent-1")
	open.Status = entity.TicketOpen
	fx.tickets.byID["ticket-1"] = open
	_, err = fx.close.Execute(context.Background(), "access-agent-1-1", "ticket-1", "直した")
	sameAuthError(t, err, rule.ErrNotInProgress)
	_, err = fx.close.Execute(context.Background(), "access-agent-1-1", "ticket-1", "  ")
	sameAuthError(t, err, rule.ErrInvalidCloseComment)

	fx.tickets.findErr = port.ErrTicketNotFound
	_, err = fx.close.Execute(context.Background(), "access-admin-1-1", "missing", "直した")
	sameAuthError(t, err, rule.ErrTicketNotFound)
}

func TestCloseTicketAdminKeepsResultWhenQueueFails(t *testing.T) {
	fx := newTicketFixture()
	fx.users.byID["admin-1"] = adminUser()
	fx.tickets.byID["ticket-1"] = inProgressTicket("agent-1")
	fx.queue.removeErr = errors.New("待ち順が落ちている")
	closed, err := fx.close.Execute(context.Background(), "access-admin-1-1", "ticket-1", "直した")
	if err != nil || closed.Status != entity.TicketClosed {
		t.Fatalf("待ち順の失敗で完了を取り消している: %+v %v", closed, err)
	}
}

func TestChangeSeverityUpdatesOpenScore(t *testing.T) {
	fx := newTicketFixture()
	fx.users.byID["admin-1"] = adminUser()
	ticket := inProgressTicket("agent-1")
	ticket.Status = entity.TicketOpen
	ticket.Severity = 2
	ticket.CreatedAt = time.Now().Add(-2 * time.Hour)
	fx.tickets.byID["ticket-1"] = ticket
	updated, err := fx.severity.Execute(context.Background(), "access-admin-1-1", "ticket-1", "  影響が広がった  ", 3)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Severity != 3 || updated.PriorityScore != 3_010_299 {
		t.Fatalf("点数が違う: %+v", updated)
	}
	if fx.tickets.severity[0].reason != "影響が広がった" || fx.tickets.severity[0].actor != "admin-1" {
		t.Fatalf("変更理由が違う: %+v", fx.tickets.severity)
	}
	if len(fx.queue.enqueued) != 1 || fx.queue.enqueued[0].score != 3_010_299 {
		t.Fatalf("待ち順の点数を直していない: %+v", fx.queue.enqueued)
	}
	if noticeType(t, fx.notices) != "severity_changed" || fx.audit.entries[0].Action != entity.AuditSeverityChanged {
		t.Fatal("緊急度の知らせか記録が無い")
	}
}

func TestChangeSeveritySkipsQueueWhileInProgress(t *testing.T) {
	fx := newTicketFixture()
	fx.users.byID["agent-1"] = agentUser()
	ticket := inProgressTicket("agent-1")
	ticket.Severity = 2
	ticket.CreatedAt = time.Now().Add(-2 * time.Hour)
	fx.tickets.byID["ticket-1"] = ticket
	updated, err := fx.severity.Execute(context.Background(), "access-agent-1-1", "ticket-1", "広がった", 4)
	if err != nil {
		t.Fatal(err)
	}
	if updated.PriorityScore != 4_000_299 {
		t.Fatalf("担当中なのに超過点を足している: %d", updated.PriorityScore)
	}
	if len(fx.queue.enqueued) != 0 {
		t.Fatal("対応中のチケットを待ち順へ載せている")
	}
}

func TestChangeSeverityRejectsForbiddenChanges(t *testing.T) {
	fx := newTicketFixture()
	fx.users.byID["agent-1"] = agentUser()
	fx.users.byID["user-1"] = applicantUser()
	ticket := inProgressTicket("agent-1")
	ticket.Severity = 3
	fx.tickets.byID["ticket-1"] = ticket
	_, err := fx.severity.Execute(context.Background(), "access-agent-1-1", "ticket-1", "下がった", 2)
	sameAuthError(t, err, rule.ErrSeverityLower)
	_, err = fx.severity.Execute(context.Background(), "access-agent-1-1", "ticket-1", "同じ", 3)
	sameAuthError(t, err, rule.ErrSeveritySame)

	open := ticket
	open.Status = entity.TicketOpen
	fx.tickets.byID["ticket-1"] = open
	_, err = fx.severity.Execute(context.Background(), "access-agent-1-1", "ticket-1", "上げた", 4)
	sameAuthError(t, err, rule.ErrSeverityRaise)

	closed := ticket
	closed.Status = entity.TicketClosed
	fx.tickets.byID["ticket-1"] = closed
	_, err = fx.severity.Execute(context.Background(), "access-agent-1-1", "ticket-1", "上げた", 4)
	sameAuthError(t, err, rule.ErrSeverityClosed)

	_, err = fx.severity.Execute(context.Background(), "access-user-1-1", "ticket-1", "上げた", 4)
	sameAuthError(t, err, rule.ErrSeverityRole)
	_, err = fx.severity.Execute(context.Background(), "access-agent-1-1", "ticket-1", "  ", 4)
	sameAuthError(t, err, rule.ErrInvalidSeverityReason)
	if len(fx.tickets.severity) != 0 {
		t.Fatal("拒否した緊急度を保存している")
	}
}

func TestReturnTicketToQueueAddsOverdue(t *testing.T) {
	fx := newTicketFixture()
	fx.users.byID["admin-1"] = adminUser()
	fx.customers.byID["customer-1"] = entity.Customer{ID: "customer-1", Name: "上位", Plan: entity.PlanEnterprise, SLAMinutes: 15}
	ticket := inProgressTicket("agent-1")
	ticket.Severity = 2
	ticket.CreatedAt = time.Now().Add(-2 * time.Hour)
	fx.tickets.byID["ticket-1"] = ticket
	released, err := fx.release.Execute(context.Background(), "access-admin-1-1", "ticket-1")
	if err != nil {
		t.Fatal(err)
	}
	if released.Status != entity.TicketOpen || released.AssigneeID != "" || released.PriorityScore != 2_010_399 {
		t.Fatalf("待ち戻しが違う: %+v", released)
	}
	if len(fx.queue.enqueued) != 1 || fx.queue.enqueued[0].score != 2_010_399 {
		t.Fatalf("待ち順へ戻していない: %+v", fx.queue.enqueued)
	}
	if noticeType(t, fx.notices) != "ticket_returned" || fx.audit.entries[0].Action != entity.AuditTicketReleased {
		t.Fatal("待ち戻しの知らせか記録が無い")
	}
}

func TestReturnTicketRejectsAgentAndOpen(t *testing.T) {
	fx := newTicketFixture()
	fx.users.byID["agent-1"] = agentUser()
	fx.users.byID["admin-1"] = adminUser()
	fx.tickets.byID["ticket-1"] = inProgressTicket("agent-1")
	_, err := fx.release.Execute(context.Background(), "access-agent-1-1", "ticket-1")
	sameAuthError(t, err, rule.ErrReleaseForbidden)

	open := inProgressTicket("agent-1")
	open.Status = entity.TicketOpen
	fx.tickets.byID["ticket-1"] = open
	_, err = fx.release.Execute(context.Background(), "access-admin-1-1", "ticket-1")
	sameAuthError(t, err, rule.ErrNotInProgress)
	if len(fx.tickets.released) != 0 {
		t.Fatal("戻せないチケットの担当を外している")
	}
}

func TestReturnTicketKeepsReleaseWhenQueueFails(t *testing.T) {
	fx := newTicketFixture()
	fx.users.byID["admin-1"] = adminUser()
	fx.tickets.byID["ticket-1"] = inProgressTicket("agent-1")
	fx.queue.enqueueErr = errors.New("待ち順が落ちている")
	released, err := fx.release.Execute(context.Background(), "access-admin-1-1", "ticket-1")
	if err != nil || released.Status != entity.TicketOpen {
		t.Fatalf("待ち順の失敗で担当外しを取り消している: %+v %v", released, err)
	}
}

func TestAddWorkNoteUsesActorName(t *testing.T) {
	fx := newTicketFixture()
	fx.users.byID["agent-1"] = agentUser()
	fx.tickets.byID["ticket-1"] = inProgressTicket("agent-1")
	note, err := fx.notes.Execute(context.Background(), "access-agent-1-1", "ticket-1", "  確認した  ")
	if err != nil {
		t.Fatal(err)
	}
	if note.Body != "確認した" || note.AuthorName != "担当者" || note.TicketID != "ticket-1" || note.ID != "note-1" {
		t.Fatalf("メモが違う: %+v", note)
	}
}

func TestAddWorkNoteRejectsWrongActor(t *testing.T) {
	fx := newTicketFixture()
	fx.users.byID["agent-1"] = agentUser()
	fx.users.byID["user-1"] = applicantUser()
	fx.users.byID["admin-1"] = adminUser()
	open := inProgressTicket("agent-1")
	open.Status = entity.TicketOpen
	fx.tickets.byID["ticket-1"] = open
	_, err := fx.notes.Execute(context.Background(), "access-agent-1-1", "ticket-1", "確認した")
	sameAuthError(t, err, rule.ErrWorkNoteAgent)
	_, err = fx.notes.Execute(context.Background(), "access-user-1-1", "ticket-1", "確認した")
	sameAuthError(t, err, rule.ErrWorkNoteRole)

	closed := inProgressTicket("agent-1")
	closed.Status = entity.TicketClosed
	fx.tickets.byID["ticket-1"] = closed
	_, err = fx.notes.Execute(context.Background(), "access-admin-1-1", "ticket-1", "確認した")
	sameAuthError(t, err, rule.ErrWorkNoteClosed)
	_, err = fx.notes.Execute(context.Background(), "access-admin-1-1", "ticket-1", "  ")
	sameAuthError(t, err, rule.ErrInvalidWorkNote)
	if len(fx.tickets.notes) != 0 {
		t.Fatal("拒否したメモを保存している")
	}

	fx.tickets.byID["ticket-1"] = open
	fx.tickets.noteErr = port.ErrWorkNoteClosed
	_, err = fx.notes.Execute(context.Background(), "access-admin-1-1", "ticket-1", "確認した")
	sameAuthError(t, err, rule.ErrWorkNoteClosed)
}

type ticketFixture struct {
	users     *authUsers
	tickets   *memTickets
	customers *memCustomers
	queue     *memQueue
	notices   *memNotices
	audit     *memAudit
	create    *CreateTicket
	close     *CloseTicket
	severity  *ChangeSeverity
	release   *ReturnTicketToQueue
	notes     *AddWorkNote
}

func newTicketFixture() *ticketFixture {
	fx := &ticketFixture{
		users:     &authUsers{byEmail: map[string]entity.User{}, byID: map[string]entity.User{}},
		tickets:   &memTickets{byID: map[string]entity.Ticket{}},
		customers: &memCustomers{byID: map[string]entity.Customer{}},
		queue:     &memQueue{},
		notices:   &memNotices{},
		audit:     &memAudit{},
	}
	fx.customers.byID["customer-1"] = entity.Customer{ID: "customer-1", Name: "サンプル", Plan: entity.PlanPro, SLAMinutes: 60}
	current := NewCurrentUser(fx.users, fixedTokens{})
	audit := NewAuditLog(fx.audit)
	fx.create = NewCreateTicket(fx.tickets, fx.customers, current, fx.queue, fx.notices, audit)
	fx.close = NewCloseTicket(fx.tickets, fx.queue, current, fx.notices, audit)
	fx.severity = NewChangeSeverity(fx.tickets, fx.customers, current, fx.queue, fx.notices, audit)
	fx.release = NewReturnTicketToQueue(fx.tickets, fx.customers, fx.queue, current, fx.notices, audit)
	fx.notes = NewAddWorkNote(fx.tickets, current)
	return fx
}

func applicantUser() entity.User {
	return entity.User{ID: "user-1", Name: "申請者", Role: entity.RoleApplicant, CustomerID: "customer-1", Status: entity.StatusActive, AuthVersion: 1}
}

func agentUser() entity.User {
	return entity.User{ID: "agent-1", Name: "担当者", Role: entity.RoleAgent, Status: entity.StatusActive, AuthVersion: 1}
}

func adminUser() entity.User {
	return entity.User{ID: "admin-1", Name: "管理者", Role: entity.RoleAdmin, Status: entity.StatusActive, AuthVersion: 1}
}

func inProgressTicket(assignee string) entity.Ticket {
	return entity.Ticket{
		ID:         "ticket-1",
		CustomerID: "customer-1",
		CreatedBy:  "user-1",
		Title:      "障害",
		Severity:   2,
		Status:     entity.TicketInProgress,
		AssigneeID: assignee,
		CreatedAt:  time.Now(),
	}
}

func noticeType(t *testing.T, notices *memNotices) string {
	t.Helper()
	if len(notices.messages) != 1 {
		t.Fatalf("知らせが %d 件", len(notices.messages))
	}
	var payload map[string]any
	if err := json.Unmarshal(notices.messages[0].Body, &payload); err != nil {
		t.Fatal(err)
	}
	kind, _ := payload["type"].(string)
	return kind
}

type queuedItem struct {
	id    string
	score int
}

type severityCall struct {
	reason string
	actor  string
	score  int
}

type memTickets struct {
	byID         map[string]entity.Ticket
	saved        []entity.Ticket
	severity     []severityCall
	released     []int
	notes        []entity.WorkNote
	shownNotes   []entity.WorkNote
	shownChanges []entity.SeverityChange
	mine         []entity.Ticket
	found        []entity.Ticket
	lastFilter   port.TicketFilter
	open         []entity.Ticket
	dashboard    []entity.Ticket
	openScores   []int
	slaMarks     []string
	findErr      error
	noteErr      error
	listErr      error
	searchErr    error
	changesErr   error
	notesErr     error
	dashboardErr error
	scoreErr     error
	scoreMiss    bool
	markErr      error
	markOK       bool
	saveErr      error
	closeErr     error
	severityErr  error
	releaseErr   error
}

func (m *memTickets) Save(ctx context.Context, ticket entity.Ticket) (entity.Ticket, error) {
	if m.saveErr != nil {
		return entity.Ticket{}, m.saveErr
	}
	if ticket.ID == "" {
		ticket.ID = "ticket-1"
	}
	m.byID[ticket.ID] = ticket
	m.saved = append(m.saved, ticket)
	return ticket, nil
}

func (m *memTickets) FindByID(ctx context.Context, id string) (entity.Ticket, error) {
	if m.findErr != nil {
		return entity.Ticket{}, m.findErr
	}
	ticket, ok := m.byID[id]
	if !ok {
		return entity.Ticket{}, port.ErrTicketNotFound
	}
	return ticket, nil
}

func (m *memTickets) ListOpen(ctx context.Context) ([]entity.Ticket, error) {
	if m.listErr != nil {
		return nil, m.listErr
	}
	return m.open, nil
}
func (m *memTickets) ListForDashboard(ctx context.Context, since time.Time) ([]entity.Ticket, error) {
	if m.dashboardErr != nil {
		return nil, m.dashboardErr
	}
	return m.dashboard, nil
}
func (m *memTickets) ListByCreator(ctx context.Context, createdBy string) ([]entity.Ticket, error) {
	if m.listErr != nil {
		return nil, m.listErr
	}
	mine := make([]entity.Ticket, 0, len(m.mine))
	for _, ticket := range m.mine {
		if ticket.CreatedBy == createdBy {
			mine = append(mine, ticket)
		}
	}
	return mine, nil
}
func (m *memTickets) Search(ctx context.Context, filter port.TicketFilter) ([]entity.Ticket, error) {
	m.lastFilter = filter
	if m.searchErr != nil {
		return nil, m.searchErr
	}
	return m.found, nil
}
func (m *memTickets) ListSeverityChanges(ctx context.Context, ticketID string) ([]entity.SeverityChange, error) {
	if m.changesErr != nil {
		return nil, m.changesErr
	}
	return m.shownChanges, nil
}

func (m *memTickets) AddWorkNote(ctx context.Context, ticketID, userID, body string, createdAt time.Time) (entity.WorkNote, error) {
	if m.noteErr != nil {
		return entity.WorkNote{}, m.noteErr
	}
	note := entity.WorkNote{ID: "note-1", TicketID: ticketID, UserID: userID, Body: body, CreatedAt: createdAt}
	m.notes = append(m.notes, note)
	return note, nil
}

func (m *memTickets) ListWorkNotes(ctx context.Context, ticketID string) ([]entity.WorkNote, error) {
	if m.notesErr != nil {
		return nil, m.notesErr
	}
	return m.shownNotes, nil
}

func (m *memTickets) Close(ctx context.Context, id, comment string, closedAt time.Time) (entity.Ticket, error) {
	if m.closeErr != nil {
		return entity.Ticket{}, m.closeErr
	}
	ticket := m.byID[id]
	ticket.Status = entity.TicketClosed
	ticket.CloseComment = comment
	ticket.ClosedAt = closedAt
	m.byID[id] = ticket
	return ticket, nil
}

func (m *memTickets) UpdateSeverity(ctx context.Context, id string, severity, score int, reason, changedBy string, now time.Time) (entity.Ticket, error) {
	if m.severityErr != nil {
		return entity.Ticket{}, m.severityErr
	}
	ticket := m.byID[id]
	ticket.Severity = severity
	ticket.PriorityScore = score
	m.byID[id] = ticket
	m.severity = append(m.severity, severityCall{reason: reason, actor: changedBy, score: score})
	return ticket, nil
}

func (m *memTickets) UpdateOpenScore(ctx context.Context, id string, score int, now time.Time) (bool, error) {
	m.openScores = append(m.openScores, score)
	if m.scoreErr != nil {
		return false, m.scoreErr
	}
	if m.scoreMiss {
		return false, nil
	}
	return true, nil
}

func (m *memTickets) MarkSLANotified(ctx context.Context, id string, at time.Time) (bool, error) {
	m.slaMarks = append(m.slaMarks, id)
	if m.markErr != nil {
		return false, m.markErr
	}
	return m.markOK, nil
}

func (m *memTickets) Release(ctx context.Context, id string, score int, now time.Time) (entity.Ticket, error) {
	if m.releaseErr != nil {
		return entity.Ticket{}, m.releaseErr
	}
	ticket := m.byID[id]
	ticket.Status = entity.TicketOpen
	ticket.AssigneeID = ""
	ticket.PriorityScore = score
	m.byID[id] = ticket
	m.released = append(m.released, score)
	return ticket, nil
}

type memCustomers struct {
	byID      map[string]entity.Customer
	listed    []entity.Customer
	saved     []entity.Customer
	updated   []entity.Customer
	findErr   error
	listErr   error
	saveErr   error
	updateErr error
	findCalls int
	failAfter int
}

func (m *memCustomers) Save(ctx context.Context, customer entity.Customer) (entity.Customer, error) {
	if m.saveErr != nil {
		return entity.Customer{}, m.saveErr
	}
	if customer.ID == "" {
		customer.ID = "customer-new"
	}
	m.byID[customer.ID] = customer
	m.saved = append(m.saved, customer)
	return customer, nil
}
func (m *memCustomers) FindByID(ctx context.Context, id string) (entity.Customer, error) {
	m.findCalls++
	if m.failAfter > 0 && m.findCalls >= m.failAfter {
		if m.findErr != nil {
			return entity.Customer{}, m.findErr
		}
		return entity.Customer{}, errors.New("customer")
	}
	if m.failAfter == 0 && m.findErr != nil {
		return entity.Customer{}, m.findErr
	}
	customer, ok := m.byID[id]
	if !ok {
		return entity.Customer{}, port.ErrCustomerNotFound
	}
	return customer, nil
}
func (m *memCustomers) List(ctx context.Context) ([]entity.Customer, error) {
	if m.listErr != nil {
		return nil, m.listErr
	}
	if m.listed != nil {
		return m.listed, nil
	}
	listed := make([]entity.Customer, 0, len(m.byID))
	for _, customer := range m.byID {
		listed = append(listed, customer)
	}
	return listed, nil
}
func (m *memCustomers) Update(ctx context.Context, customer entity.Customer) error {
	if m.updateErr != nil {
		return m.updateErr
	}
	m.byID[customer.ID] = customer
	m.updated = append(m.updated, customer)
	return nil
}

type memQueue struct {
	enqueued       []queuedItem
	removed        []string
	replacedIDs    []string
	replacedScores []int
	enqueueErr     error
	removeErr      error
	replaceErr     error
}

func (q *memQueue) Enqueue(ctx context.Context, ticketID string, score int) error {
	if q.enqueueErr != nil {
		return q.enqueueErr
	}
	q.enqueued = append(q.enqueued, queuedItem{id: ticketID, score: score})
	return nil
}

func (q *memQueue) PopMax(ctx context.Context) (string, int, bool, error) {
	return "", 0, false, nil
}
func (q *memQueue) Remove(ctx context.Context, ticketID string) error {
	if q.removeErr != nil {
		return q.removeErr
	}
	q.removed = append(q.removed, ticketID)
	return nil
}
func (q *memQueue) Replace(ctx context.Context, ticketIDs []string, scores []int) error {
	if q.replaceErr != nil {
		return q.replaceErr
	}
	q.replacedIDs = append([]string{}, ticketIDs...)
	q.replacedScores = append([]int{}, scores...)
	return nil
}

type memNotices struct {
	messages []Message
}

func (n *memNotices) Send(message Message) {
	n.messages = append(n.messages, message)
}
