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
