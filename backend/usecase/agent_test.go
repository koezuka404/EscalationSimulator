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

func TestChangeAgentStatusAvailable(t *testing.T) {
	fx := newAgentFixture()
	fx.users.byID["agent-1"] = agentUser()
	status, err := fx.change.Execute(context.Background(), "access-agent-1-1", "", "available")
	if err != nil {
		t.Fatal(err)
	}
	if status.UserID != "agent-1" || status.Status != entity.AgentAvailable || len(fx.statuses.available) != 1 {
		t.Fatalf("待機中にしていない: %+v %+v", status, fx.statuses.available)
	}
	if noticeTypes(t, fx.notices)[0] != "agent_status_changed" {
		t.Fatalf("知らせが違う: %+v", fx.notices.messages)
	}
}

func TestChangeAgentStatusOfflineReturnsWork(t *testing.T) {
	fx := newAgentFixture()
	fx.users.byID["admin-1"] = adminUser()
	fx.users.byID["agent-1"] = agentUser()
	fx.customers.byID["customer-1"] = entity.Customer{ID: "customer-1", Name: "サンプル", Plan: entity.PlanPro, SLAMinutes: 60}
	fx.statuses.toRelease = []entity.Ticket{{
		ID: "ticket-1", CustomerID: "customer-1", CreatedBy: "user-1", Title: "障害", Severity: 2,
		CreatedAt: time.Now().Add(-2 * time.Hour),
	}}
	status, err := fx.change.Execute(context.Background(), "access-admin-1-1", "agent-1", "offline")
	if err != nil {
		t.Fatal(err)
	}
	if status.Status != entity.AgentOffline || fx.statuses.offline[0] != "agent-1" {
		t.Fatalf("離席にしていない: %+v", status)
	}
	if len(fx.queue.enqueued) != 1 || fx.queue.enqueued[0].score != 2_010_299 {
		t.Fatalf("待ち順へ戻していない: %+v", fx.queue.enqueued)
	}
	kinds := noticeTypes(t, fx.notices)
	if len(kinds) != 2 || kinds[0] != "ticket_returned" || kinds[1] != "agent_status_changed" {
		t.Fatalf("知らせが違う: %v", kinds)
	}
	if fx.audit.entries[0].Action != entity.AuditTicketReleased {
		t.Fatalf("記録が違う: %+v", fx.audit.entries)
	}
}

func TestChangeAgentStatusRejectsForbiddenChanges(t *testing.T) {
	fx := newAgentFixture()
	fx.users.byID["agent-1"] = agentUser()
	fx.users.byID["agent-2"] = entity.User{ID: "agent-2", Name: "二人目", Role: entity.RoleAgent, Status: entity.StatusActive, AuthVersion: 1}
	fx.users.byID["admin-1"] = adminUser()
	_, err := fx.change.Execute(context.Background(), "access-agent-1-1", "", "busy")
	sameAuthError(t, err, rule.ErrInvalidAvailability)
	_, err = fx.change.Execute(context.Background(), "access-agent-1-1", "agent-2", "offline")
	sameAuthError(t, err, rule.ErrAvailabilityOthers)
	_, err = fx.change.Execute(context.Background(), "access-admin-1-1", "admin-1", "offline")
	sameAuthError(t, err, rule.ErrAvailabilityRole)
	_, err = fx.change.Execute(context.Background(), "access-admin-1-1", "agent-1", "available")
	sameAuthError(t, err, rule.ErrAvailabilityOfflineOnly)
	fx.statuses.availableErr = port.ErrCannotBecomeAvailable
	_, err = fx.change.Execute(context.Background(), "access-agent-1-1", "", "available")
	sameAuthError(t, err, rule.ErrCannotBecomeAvailable)
	if len(fx.statuses.offline) != 0 {
		t.Fatal("拒否した変更で離席させている")
	}
}

func TestChangeAgentStatusKeepsOfflineWhenQueueFails(t *testing.T) {
	fx := newAgentFixture()
	fx.users.byID["agent-1"] = agentUser()
	fx.customers.byID["customer-1"] = entity.Customer{ID: "customer-1", Name: "サンプル", Plan: entity.PlanPro, SLAMinutes: 60}
	fx.statuses.toRelease = []entity.Ticket{{
		ID: "ticket-1", CustomerID: "customer-1", CreatedBy: "user-1", Severity: 1, CreatedAt: time.Now(),
	}}
	fx.queue.enqueueErr = errors.New("待ち順が落ちている")
	status, err := fx.change.Execute(context.Background(), "access-agent-1-1", "agent-1", "offline")
	if err != nil || status.Status != entity.AgentOffline {
		t.Fatalf("待ち順の失敗で離席を取り消している: %+v %v", status, err)
	}
	if noticeTypes(t, fx.notices)[0] != "ticket_returned" {
		t.Fatal("待ち順の失敗で知らせを止めた")
	}
}

func TestReleaseDisconnectedAgent(t *testing.T) {
	fx := newAgentFixture()
	fx.users.byID["agent-1"] = agentUser()
	fx.customers.byID["customer-1"] = entity.Customer{ID: "customer-1", Name: "サンプル", Plan: entity.PlanPro, SLAMinutes: 60}
	fx.presence.due = []string{"agent-1"}
	fx.presence.answers = []bool{true, true}
	fx.statuses.toRelease = []entity.Ticket{{
		ID: "ticket-1", CustomerID: "customer-1", CreatedBy: "user-1", Title: "障害", Severity: 2,
		CreatedAt: time.Now().Add(-2 * time.Hour),
	}}
	if err := fx.release.Execute(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(fx.statuses.offline) != 1 || fx.presence.forgotten[0] != "agent-1" {
		t.Fatalf("離席の確認を終えていない: offline=%v forgotten=%v", fx.statuses.offline, fx.presence.forgotten)
	}
	if fx.queue.enqueued[0].score != 2_010_299 || fx.audit.entries[0].Action != entity.AuditTicketReleased {
		t.Fatalf("待ち戻しが違う: %+v %+v", fx.queue.enqueued, fx.audit.entries)
	}
	kinds := noticeTypes(t, fx.notices)
	if kinds[0] != "ticket_returned" || kinds[1] != "agent_status_changed" {
		t.Fatalf("知らせが違う: %v", kinds)
	}
}

func TestReleaseDisconnectedAgentSkipsPeopleWhoShouldStay(t *testing.T) {
	fx := newAgentFixture()
	deleted := agentUser()
	deleted.Status = entity.StatusDeleted
	fx.users.byID["agent-1"] = deleted
	fx.users.byID["user-1"] = applicantUser()
	fx.presence.due = []string{"missing", "agent-1", "user-1", "back"}
	fx.presence.answers = []bool{true, true, true, false}
	if err := fx.release.Execute(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(fx.statuses.offline) != 0 {
		t.Fatal("離席にしない人を離席させている")
	}
	if len(fx.presence.forgotten) != 3 {
		t.Fatalf("確認の終わり方が違う: %+v", fx.presence.forgotten)
	}

	fx.presence.forgotten = nil
	fx.presence.n = 0
	fx.presence.due = []string{"agent-1"}
	fx.presence.answers = []bool{true, true}
	fx.users.byID["agent-1"] = agentUser()
	fx.statuses.offlineErr = port.ErrCannotBecomeAvailable
	if err := fx.release.Execute(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(fx.presence.forgotten) != 0 {
		t.Fatal("離席にできなかった人の確認をやめている")
	}
}

type agentFixture struct {
	users     *authUsers
	customers *memCustomers
	statuses  *memStatuses
	queue     *memQueue
	notices   *memNotices
	audit     *memAudit
	presence  *memPresence
	change    *ChangeAgentStatus
	release   *ReleaseDisconnectedAgents
}

func newAgentFixture() *agentFixture {
	fx := &agentFixture{
		users:     &authUsers{byEmail: map[string]entity.User{}, byID: map[string]entity.User{}},
		customers: &memCustomers{byID: map[string]entity.Customer{}},
		statuses:  &memStatuses{},
		queue:     &memQueue{},
		notices:   &memNotices{},
		audit:     &memAudit{},
		presence:  &memPresence{},
	}
	current := NewCurrentUser(fx.users, fixedTokens{})
	audit := NewAuditLog(fx.audit)
	fx.change = NewChangeAgentStatus(fx.users, fx.customers, fx.statuses, fx.queue, current, fx.notices, audit)
	fx.release = NewReleaseDisconnectedAgents(fx.users, fx.customers, fx.statuses, fx.queue, fx.presence, fx.notices, time.Minute, audit)
	return fx
}

type memPresence struct {
	due       []string
	answers   []bool
	n         int
	forgotten []string
}

func (p *memPresence) AgentsGoneSince(before time.Time) []string { return p.due }

func (p *memPresence) StillGone(userID string) bool {
	if p.n >= len(p.answers) {
		return false
	}
	answer := p.answers[p.n]
	p.n++
	return answer
}

func (p *memPresence) ForgetGone(userID string) {
	p.forgotten = append(p.forgotten, userID)
}

func noticeTypes(t *testing.T, notices *memNotices) []string {
	t.Helper()
	kinds := make([]string, 0, len(notices.messages))
	for _, message := range notices.messages {
		var payload map[string]any
		if err := json.Unmarshal(message.Body, &payload); err != nil {
			t.Fatal(err)
		}
		kind, _ := payload["type"].(string)
		kinds = append(kinds, kind)
	}
	return kinds
}
