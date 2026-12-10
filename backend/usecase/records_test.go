package usecase

import (
	"context"
	"errors"
	"testing"

	"escalator/entity"
	"escalator/scope"
)

func TestAuditLogRecordsClientIP(t *testing.T) {
	repo := &memAudit{}
	log := NewAuditLog(repo)
	ctx := scope.WithClientIP(context.Background(), "203.0.113.9")
	log.Record(ctx, "user-1", entity.AuditLogin, "user", "user-1", "ログインしました")
	if len(repo.entries) != 1 || repo.entries[0].IPAddress != "203.0.113.9" || repo.entries[0].Action != entity.AuditLogin {
		t.Fatalf("記録が違う: %+v", repo.entries)
	}
	repo.err = errors.New("残せない")
	log.Record(ctx, "user-1", entity.AuditLogout, "user", "user-1", "ログアウトしました")
	if len(repo.entries) != 1 {
		t.Fatal("記録の失敗で操作を止めている")
	}
	NewAuditLog(nil).Record(ctx, "user-1", entity.AuditLogout, "user", "user-1", "ログアウトしました")
	var nothing *AuditLog
	nothing.Record(ctx, "user-1", entity.AuditLogout, "user", "user-1", "ログアウトしました")
}

func TestConnectionAndRequestLogs(t *testing.T) {
	connections := &memConnections{}
	NewConnectionLog(connections).Save(context.Background(), "user-1", "conn-1", entity.ConnectionOpened, "画面につながりました", "203.0.113.9")
	if len(connections.entries) != 1 || connections.entries[0].ConnectionID != "conn-1" || connections.entries[0].IPAddress != "203.0.113.9" {
		t.Fatalf("接続の記録が違う: %+v", connections.entries)
	}
	connections.err = errors.New("残せない")
	NewConnectionLog(connections).Save(context.Background(), "user-1", "conn-2", entity.ConnectionClosed, "切れた", "203.0.113.9")
	if len(connections.entries) != 1 {
		t.Fatal("接続の記録の失敗で接続を止めている")
	}
	var noConnection *ConnectionLog
	noConnection.Save(context.Background(), "user-1", "conn-3", entity.ConnectionClosed, "切れた", "")

	requests := &memRequests{}
	NewRequestLog(requests).Save(context.Background(), "req-1", "user-1", "POST", "/tickets", 201, 12, "")
	if len(requests.entries) != 1 || requests.entries[0].Path != "/tickets" || requests.entries[0].Status != 201 {
		t.Fatalf("操作の記録が違う: %+v", requests.entries)
	}
	requests.err = errors.New("残せない")
	NewRequestLog(requests).Save(context.Background(), "req-2", "user-1", "GET", "/tickets", 500, 3, "失敗")
	if len(requests.entries) != 1 {
		t.Fatal("操作の記録の失敗で応答を止めている")
	}
}

func TestPublishSkipsNilNotifier(t *testing.T) {
	publish(nil, true, "user-1", map[string]any{"type": "ticket_created"})
	publishAdmins(nil, map[string]any{"type": "dashboard_updated"})
	publishUser(nil, "user-1", map[string]any{"type": "demo_progress"})
	notices := &memNotices{}
	publishUser(notices, "", map[string]any{"type": "demo_progress"})
	if len(notices.messages) != 0 {
		t.Fatal("宛先が空なのに知らせを送っている")
	}
}

type memConnections struct {
	entries []entity.ConnectionLogEntry
	err     error
}

func (m *memConnections) Save(ctx context.Context, entry entity.ConnectionLogEntry) error {
	if m.err != nil {
		return m.err
	}
	m.entries = append(m.entries, entry)
	return nil
}

type memRequests struct {
	entries []entity.RequestLogEntry
	err     error
}

func (m *memRequests) Save(ctx context.Context, entry entity.RequestLogEntry) error {
	if m.err != nil {
		return m.err
	}
	m.entries = append(m.entries, entry)
	return nil
}
