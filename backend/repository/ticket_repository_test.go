package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"escalator/entity"
	"escalator/port"
)

func TestTicketSaveAndMissing(t *testing.T) {
	repo := NewTicketRepository(openTestDB(t))
	ctx := context.Background()
	saved, err := repo.Save(ctx, sampleTicket("", entity.TicketOpen))
	if err != nil {
		t.Fatal(err)
	}
	if saved.ID == "" || saved.Title != "障害" || saved.Status != entity.TicketOpen || saved.Severity != 2 {
		t.Fatalf("保存が違う: %+v", saved)
	}
	got, err := repo.FindByID(ctx, saved.ID)
	if err != nil || got.Description != "詳細" || got.CustomerID != "customer-1" || got.CreatedBy != "user-1" {
		t.Fatalf("見つけたチケットが違う: %+v %v", got, err)
	}
	kept, err := repo.Save(ctx, sampleTicket("ticket-1", entity.TicketOpen))
	if err != nil || kept.ID != "ticket-1" {
		t.Fatalf("指定したIDを変えている: %+v %v", kept, err)
	}

	_, err = repo.FindByID(ctx, "missing")
	if !errors.Is(err, port.ErrTicketNotFound) {
		t.Fatalf("got %v, want %v", err, port.ErrTicketNotFound)
	}
	_, err = repo.Close(ctx, "missing", "直した", time.Now())
	if !errors.Is(err, port.ErrTicketNotFound) {
		t.Fatalf("got %v, want %v", err, port.ErrTicketNotFound)
	}
	_, err = repo.Release(ctx, "missing", 10, time.Now())
	if !errors.Is(err, port.ErrTicketNotFound) {
		t.Fatalf("got %v, want %v", err, port.ErrTicketNotFound)
	}
	_, err = repo.UpdateSeverity(ctx, "missing", 3, 10, "広がった", "admin-1", time.Now())
	if !errors.Is(err, port.ErrTicketNotFound) {
		t.Fatalf("got %v, want %v", err, port.ErrTicketNotFound)
	}
	_, err = repo.AddWorkNote(ctx, "missing", "agent-1", "確認した", time.Now())
	if !errors.Is(err, port.ErrTicketNotFound) {
		t.Fatalf("got %v, want %v", err, port.ErrTicketNotFound)
	}
}

func TestTicketCloseAndReleaseRequireInProgress(t *testing.T) {
	repo := NewTicketRepository(openTestDB(t))
	ctx := context.Background()
	now := time.Date(2026, 12, 11, 8, 0, 0, 0, time.UTC)
	if _, err := repo.Save(ctx, sampleTicket("open-1", entity.TicketOpen)); err != nil {
		t.Fatal(err)
	}
	_, err := repo.Close(ctx, "open-1", "直した", now)
	if !errors.Is(err, port.ErrNotInProgress) {
		t.Fatalf("got %v, want %v", err, port.ErrNotInProgress)
	}
	_, err = repo.Release(ctx, "open-1", 99, now)
	if !errors.Is(err, port.ErrNotInProgress) {
		t.Fatalf("got %v, want %v", err, port.ErrNotInProgress)
	}
	open, err := repo.FindByID(ctx, "open-1")
	if err != nil || open.Status != entity.TicketOpen || open.PriorityScore != 10 {
		t.Fatalf("対応待ちを変えている: %+v %v", open, err)
	}

	working := sampleTicket("work-1", entity.TicketInProgress)
	working.AssigneeID = "agent-1"
	if _, err := repo.Save(ctx, working); err != nil {
		t.Fatal(err)
	}
	closed, err := repo.Close(ctx, "work-1", "直した", now)
	if err != nil {
		t.Fatal(err)
	}
	if closed.Status != entity.TicketClosed || closed.CloseComment != "直した" || !closed.ClosedAt.Equal(now) {
		t.Fatalf("完了が違う: %+v", closed)
	}
	_, err = repo.Release(ctx, "work-1", 99, now)
	if !errors.Is(err, port.ErrNotInProgress) {
		t.Fatalf("got %v, want %v", err, port.ErrNotInProgress)
	}
	still, err := repo.FindByID(ctx, "work-1")
	if err != nil || still.Status != entity.TicketClosed || still.AssigneeID != "agent-1" {
		t.Fatalf("完了したチケットを待ちに戻している: %+v %v", still, err)
	}
}

func TestTicketClosedRejectsSeverityAndNote(t *testing.T) {
	repo := NewTicketRepository(openTestDB(t))
	ctx := context.Background()
	now := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
	working := sampleTicket("work-1", entity.TicketInProgress)
	if _, err := repo.Save(ctx, working); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Close(ctx, "work-1", "直した", now); err != nil {
		t.Fatal(err)
	}
	_, err := repo.UpdateSeverity(ctx, "work-1", 4, 50, "広がった", "admin-1", now)
	if !errors.Is(err, port.ErrSeverityClosed) {
		t.Fatalf("got %v, want %v", err, port.ErrSeverityClosed)
	}
	_, err = repo.AddWorkNote(ctx, "work-1", "agent-1", "確認した", now)
	if !errors.Is(err, port.ErrWorkNoteClosed) {
		t.Fatalf("got %v, want %v", err, port.ErrWorkNoteClosed)
	}
	changes, err := repo.ListSeverityChanges(ctx, "work-1")
	if err != nil || len(changes) != 0 {
		t.Fatalf("完了後の緊急度を残している: %+v %v", changes, err)
	}
	notes, err := repo.ListWorkNotes(ctx, "work-1")
	if err != nil || len(notes) != 0 {
		t.Fatalf("完了後のメモを残している: %+v %v", notes, err)
	}
	got, err := repo.FindByID(ctx, "work-1")
	if err != nil || got.Severity != 2 || got.Status != entity.TicketClosed {
		t.Fatalf("完了したチケットを変えている: %+v %v", got, err)
	}
}

func TestTicketSaveGeneratesID(t *testing.T) {
	repo := NewTicketRepository(openTestDB(t))
	ticket := sampleTicket("", entity.TicketOpen)
	saved, err := repo.Save(context.Background(), ticket)
	if err != nil || saved.ID == "" || saved.Title != "障害" {
		t.Fatalf("IDを補っていない: %+v %v", saved, err)
	}
}

func TestTicketReleaseReturnsAgentToAvailable(t *testing.T) {
	db := openTestDB(t)
	repo := NewTicketRepository(db)
	ctx := context.Background()
	now := time.Date(2026, 12, 14, 8, 0, 0, 0, time.UTC)
	_, err := repo.Release(ctx, "missing", 1, now)
	if !errors.Is(err, port.ErrTicketNotFound) {
		t.Fatalf("got %v, want %v", err, port.ErrTicketNotFound)
	}
	working := sampleTicket("work-1", entity.TicketInProgress)
	working.AssigneeID = "agent-1"
	if _, err := repo.Save(ctx, working); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&agentStatusRow{UserID: "agent-1", Status: string(entity.AgentBusy), UpdatedAt: now}).Error; err != nil {
		t.Fatal(err)
	}
	released, err := repo.Release(ctx, "work-1", 42, now)
	if err != nil {
		t.Fatal(err)
	}
	if released.Status != entity.TicketOpen || released.AssigneeID != "" || released.PriorityScore != 42 || !released.ClaimedAt.IsZero() {
		t.Fatalf("待ちに戻していない: %+v", released)
	}
	var status agentStatusRow
	if err := db.First(&status, "user_id = ?", "agent-1").Error; err != nil {
		t.Fatal(err)
	}
	if status.Status != string(entity.AgentAvailable) {
		t.Fatalf("担当者を待機中に戻していない: %+v", status)
	}
}

func TestTicketSeverityAndWorkNote(t *testing.T) {
	repo := NewTicketRepository(openTestDB(t))
	ctx := context.Background()
	now := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	if _, err := repo.Save(ctx, sampleTicket("open-1", entity.TicketOpen)); err != nil {
		t.Fatal(err)
	}
	_, err := repo.UpdateSeverity(ctx, "missing", 4, 80, "広がった", "admin-1", now)
	if !errors.Is(err, port.ErrTicketNotFound) {
		t.Fatalf("got %v, want %v", err, port.ErrTicketNotFound)
	}
	_, err = repo.UpdateSeverity(ctx, "open-1", 2, 99, "同じ", "admin-1", now)
	if !errors.Is(err, port.ErrSeveritySame) {
		t.Fatalf("got %v, want %v", err, port.ErrSeveritySame)
	}
	updated, err := repo.UpdateSeverity(ctx, "open-1", 4, 80, "広がった", "admin-1", now)
	if err != nil || updated.Severity != 4 || updated.PriorityScore != 80 {
		t.Fatalf("緊急度を変えていない: %+v %v", updated, err)
	}
	changes, err := repo.ListSeverityChanges(ctx, "open-1")
	if err != nil || len(changes) != 1 || changes[0].FromSeverity != 2 || changes[0].ToSeverity != 4 || changes[0].Reason != "広がった" || changes[0].ChangedBy != "admin-1" || !changes[0].CreatedAt.Equal(now) {
		t.Fatalf("履歴が違う: %+v %v", changes, err)
	}
	_, err = repo.AddWorkNote(ctx, "missing", "agent-1", "確認した", now)
	if !errors.Is(err, port.ErrTicketNotFound) {
		t.Fatalf("got %v, want %v", err, port.ErrTicketNotFound)
	}
	note, err := repo.AddWorkNote(ctx, "open-1", "agent-1", "確認した", now)
	if err != nil || note.ID == "" || note.TicketID != "open-1" || note.UserID != "agent-1" || note.Body != "確認した" || !note.CreatedAt.Equal(now) {
		t.Fatalf("メモが違う: %+v %v", note, err)
	}
	notes, err := repo.ListWorkNotes(ctx, "open-1")
	if err != nil || len(notes) != 1 || notes[0].ID != note.ID {
		t.Fatalf("メモの一覧が違う: %+v %v", notes, err)
	}
}

func TestTicketOpenScoreAndSLA(t *testing.T) {
	repo := NewTicketRepository(openTestDB(t))
	ctx := context.Background()
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	if _, err := repo.Save(ctx, sampleTicket("open-1", entity.TicketOpen)); err != nil {
		t.Fatal(err)
	}
	working := sampleTicket("work-1", entity.TicketInProgress)
	if _, err := repo.Save(ctx, working); err != nil {
		t.Fatal(err)
	}
	changed, err := repo.UpdateOpenScore(ctx, "open-1", 55, now)
	if err != nil || !changed {
		t.Fatalf("点数を変えていない: %v %v", changed, err)
	}
	changed, err = repo.UpdateOpenScore(ctx, "work-1", 99, now)
	if err != nil || changed {
		t.Fatalf("対応中の点数を変えている: %v %v", changed, err)
	}
	changed, err = repo.UpdateOpenScore(ctx, "missing", 1, now)
	if err != nil || changed {
		t.Fatalf("無いチケットの点数を変えたことにしている: %v %v", changed, err)
	}
	got, err := repo.FindByID(ctx, "open-1")
	if err != nil || got.PriorityScore != 55 {
		t.Fatalf("点数が違う: %+v %v", got, err)
	}
	got, err = repo.FindByID(ctx, "work-1")
	if err != nil || got.PriorityScore != 10 {
		t.Fatalf("対応中の点数が違う: %+v %v", got, err)
	}
	notified, err := repo.MarkSLANotified(ctx, "open-1", now)
	if err != nil || !notified {
		t.Fatalf("約束時間の印を付けていない: %v %v", notified, err)
	}
	notified, err = repo.MarkSLANotified(ctx, "open-1", now.Add(time.Minute))
	if err != nil || notified {
		t.Fatalf("約束時間の印を重ねている: %v %v", notified, err)
	}
	notified, err = repo.MarkSLANotified(ctx, "work-1", now)
	if err != nil || notified {
		t.Fatalf("対応中に約束時間の印を付けている: %v %v", notified, err)
	}
	got, err = repo.FindByID(ctx, "open-1")
	if err != nil || !got.SlaNotifiedAt.Equal(now) {
		t.Fatalf("印の時刻が違う: %+v %v", got, err)
	}
}

func TestTicketListsAndSearch(t *testing.T) {
	db := openTestDB(t)
	repo := NewTicketRepository(db)
	ctx := context.Background()
	now := time.Date(2026, 12, 14, 11, 0, 0, 0, time.UTC)
	older := sampleTicket("open-1", entity.TicketOpen)
	older.CreatedBy = "user-1"
	newer := sampleTicket("open-2", entity.TicketOpen)
	newer.CreatedBy = "user-1"
	newer.Severity = 4
	newer.CustomerID = "customer-2"
	other := sampleTicket("work-1", entity.TicketInProgress)
	other.CreatedBy = "user-2"
	other.CustomerID = "customer-work"
	other.AssigneeID = "agent-1"
	closed := sampleTicket("closed-1", entity.TicketClosed)
	closed.CustomerID = "customer-old"
	closed.CreatedBy = "user-old"
	for _, ticket := range []entity.Ticket{older, newer, other, closed} {
		if _, err := repo.Save(ctx, ticket); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Model(&ticketRow{}).Where("id = ?", "open-1").Update("updated_at", now).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&ticketRow{}).Where("id = ?", "open-2").Update("updated_at", now.Add(time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	mine, err := repo.ListByCreator(ctx, "user-1")
	if err != nil || len(mine) != 2 || mine[0].ID != "open-2" || mine[1].ID != "open-1" || mine[0].Description != "" {
		t.Fatalf("自分のチケットが違う: %+v %v", mine, err)
	}
	open, err := repo.ListOpen(ctx)
	if err != nil || len(open) != 2 {
		t.Fatalf("対応待ちが違う: %+v %v", open, err)
	}
	openIDs := map[string]bool{}
	for _, ticket := range open {
		openIDs[ticket.ID] = true
	}
	if !openIDs["open-1"] || !openIDs["open-2"] {
		t.Fatalf("対応待ちの中身が違う: %+v", open)
	}
	byStatus, err := repo.Search(ctx, port.TicketFilter{Status: string(entity.TicketInProgress)})
	if err != nil || len(byStatus) != 1 || byStatus[0].ID != "work-1" {
		t.Fatalf("状態の検索が違う: %+v %v", byStatus, err)
	}
	bySeverity, err := repo.Search(ctx, port.TicketFilter{Severity: 4})
	if err != nil || len(bySeverity) != 1 || bySeverity[0].ID != "open-2" {
		t.Fatalf("緊急度の検索が違う: %+v %v", bySeverity, err)
	}
	byCustomer, err := repo.Search(ctx, port.TicketFilter{CustomerID: "customer-2"})
	if err != nil || len(byCustomer) != 1 || byCustomer[0].ID != "open-2" {
		t.Fatalf("顧客の検索が違う: %+v %v", byCustomer, err)
	}
	byAssignee, err := repo.Search(ctx, port.TicketFilter{AssigneeID: "agent-1"})
	if err != nil || len(byAssignee) != 1 || byAssignee[0].ID != "work-1" {
		t.Fatalf("担当の検索が違う: %+v %v", byAssignee, err)
	}
	all, err := repo.Search(ctx, port.TicketFilter{})
	if err != nil || len(all) != 4 {
		t.Fatalf("全件の検索が違う: %+v %v", all, err)
	}

	recent := sampleTicket("recent-1", entity.TicketInProgress)
	recent.CustomerID = "customer-recent"
	if _, err := repo.Save(ctx, recent); err != nil {
		t.Fatal(err)
	}
	closedAt := now.Add(2 * time.Minute)
	if _, err := repo.Close(ctx, "recent-1", "直した", closedAt); err != nil {
		t.Fatal(err)
	}
	oldClosedAt := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := db.Model(&ticketRow{}).Where("id = ?", "closed-1").Update("closed_at", oldClosedAt).Error; err != nil {
		t.Fatal(err)
	}
	dashboard, err := repo.ListForDashboard(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	customers := map[string]entity.TicketStatus{}
	for _, ticket := range dashboard {
		customers[ticket.CustomerID] = ticket.Status
	}
	if customers["customer-1"] != entity.TicketOpen || customers["customer-2"] != entity.TicketOpen || customers["customer-work"] != entity.TicketInProgress || customers["customer-recent"] != entity.TicketClosed {
		t.Fatalf("現場の数字が違う: %+v", customers)
	}
	if _, ok := customers["customer-old"]; ok {
		t.Fatalf("古い完了を現場の数字に入れている: %+v", customers)
	}
}

func sampleTicket(id string, status entity.TicketStatus) entity.Ticket {
	return entity.Ticket{
		ID:            id,
		CustomerID:    "customer-1",
		CreatedBy:     "user-1",
		Title:         "障害",
		Description:   "詳細",
		Severity:      2,
		Category:      entity.CategoryIncident,
		Status:        status,
		PriorityScore: 10,
		CreatedAt:     time.Date(2026, 12, 11, 8, 0, 0, 0, time.UTC),
	}
}
