package repository

import (
	"context"
	"testing"
	"time"

	"escalator/entity"
)

func TestAuditSaveFillsIDAndTime(t *testing.T) {
	db := openTestDB(t)
	repo := NewAuditRepository(db)
	ctx := context.Background()
	at := time.Date(2026, 12, 14, 1, 0, 0, 0, time.UTC)
	if err := repo.Save(ctx, entity.AuditEntry{
		ID: "audit-1", UserID: "user-1", Action: entity.AuditLogin, TargetType: "session", TargetID: "target-1", IPAddress: "203.0.113.5", Details: "詳細", CreatedAt: at,
	}); err != nil {
		t.Fatal(err)
	}
	if err := repo.Save(ctx, entity.AuditEntry{UserID: "user-1", Action: entity.AuditLogin}); err != nil {
		t.Fatal(err)
	}
	var rows []auditRow
	if err := db.Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("記録が %d 件", len(rows))
	}
	var kept auditRow
	var generated auditRow
	for _, row := range rows {
		if row.ID == "audit-1" {
			kept = row
		} else {
			generated = row
		}
	}
	if kept.UserID != "user-1" || kept.Action != entity.AuditLogin || kept.TargetType != "session" || kept.TargetID != "target-1" || kept.IPAddress != "203.0.113.5" || kept.Details != "詳細" || !kept.CreatedAt.Equal(at) {
		t.Fatalf("指定した記録が違う: %+v", kept)
	}
	if generated.ID == "" || generated.CreatedAt.IsZero() || generated.Action != entity.AuditLogin {
		t.Fatalf("空の記録を補っていない: %+v", generated)
	}
}

func TestRequestLogSaveFillsIDAndTime(t *testing.T) {
	db := openTestDB(t)
	repo := NewRequestLogRepository(db)
	ctx := context.Background()
	at := time.Date(2026, 12, 14, 1, 0, 0, 0, time.UTC)
	if err := repo.Save(ctx, entity.RequestLogEntry{
		ID: "req-1", RequestID: "request-1", UserID: "user-1", Method: "POST", Path: "/tickets", Status: 201, LatencyMS: 12, CreatedAt: at,
	}); err != nil {
		t.Fatal(err)
	}
	if err := repo.Save(ctx, entity.RequestLogEntry{Method: "POST", Path: "/tickets", Status: 201}); err != nil {
		t.Fatal(err)
	}
	var rows []requestLogRow
	if err := db.Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("記録が %d 件", len(rows))
	}
	var kept requestLogRow
	var generated requestLogRow
	for _, row := range rows {
		if row.ID == "req-1" {
			kept = row
		} else {
			generated = row
		}
	}
	if kept.RequestID != "request-1" || kept.UserID != "user-1" || kept.Method != "POST" || kept.Path != "/tickets" || kept.Status != 201 || kept.LatencyMS != 12 || kept.ErrorCode != "" || !kept.CreatedAt.Equal(at) {
		t.Fatalf("指定した記録が違う: %+v", kept)
	}
	if generated.ID == "" || generated.CreatedAt.IsZero() || generated.Path != "/tickets" {
		t.Fatalf("空の記録を補っていない: %+v", generated)
	}
}

func TestConnectionLogSaveFillsIDAndTime(t *testing.T) {
	db := openTestDB(t)
	repo := NewConnectionLogRepository(db)
	ctx := context.Background()
	at := time.Date(2026, 12, 14, 1, 0, 0, 0, time.UTC)
	if err := repo.Save(ctx, entity.ConnectionLogEntry{
		ID: "conn-1", UserID: "user-1", ConnectionID: "socket-1", EventType: entity.ConnectionOpened, IPAddress: "203.0.113.5", CreatedAt: at,
	}); err != nil {
		t.Fatal(err)
	}
	if err := repo.Save(ctx, entity.ConnectionLogEntry{UserID: "user-1", ConnectionID: "socket-1", EventType: entity.ConnectionOpened}); err != nil {
		t.Fatal(err)
	}
	var rows []connectionLogRow
	if err := db.Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("記録が %d 件", len(rows))
	}
	var kept connectionLogRow
	var generated connectionLogRow
	for _, row := range rows {
		if row.ID == "conn-1" {
			kept = row
		} else {
			generated = row
		}
	}
	if kept.UserID != "user-1" || kept.ConnectionID != "socket-1" || kept.EventType != entity.ConnectionOpened || kept.Reason != "" || kept.IPAddress != "203.0.113.5" || !kept.CreatedAt.Equal(at) {
		t.Fatalf("指定した記録が違う: %+v", kept)
	}
	if generated.ID == "" || generated.CreatedAt.IsZero() || generated.EventType != entity.ConnectionOpened {
		t.Fatalf("空の記録を補っていない: %+v", generated)
	}
}
