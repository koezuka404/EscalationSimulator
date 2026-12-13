package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"escalator/entity"
	"escalator/port"
)

func TestGoAvailable(t *testing.T) {
	db := openTestDB(t)
	repo := NewAgentStatusRepository(db)
	tickets := NewTicketRepository(db)
	ctx := context.Background()
	now := time.Date(2026, 12, 14, 3, 0, 0, 0, time.UTC)

	if err := repo.GoAvailable(ctx, "agent-1", now); err != nil {
		t.Fatal(err)
	}
	var status agentStatusRow
	if err := db.First(&status, "user_id = ?", "agent-1").Error; err != nil {
		t.Fatal(err)
	}
	if status.Status != string(entity.AgentAvailable) || !status.UpdatedAt.Equal(now) {
		t.Fatalf("待機中にしていない: %+v", status)
	}

	working := sampleTicket("work-1", entity.TicketInProgress)
	working.AssigneeID = "agent-1"
	if _, err := tickets.Save(ctx, working); err != nil {
		t.Fatal(err)
	}
	err := repo.GoAvailable(ctx, "agent-1", now.Add(time.Minute))
	if !errors.Is(err, port.ErrCannotBecomeAvailable) {
		t.Fatalf("got %v, want %v", err, port.ErrCannotBecomeAvailable)
	}
	if err := db.First(&status, "user_id = ?", "agent-1").Error; err != nil {
		t.Fatal(err)
	}
	if status.Status != string(entity.AgentAvailable) || !status.UpdatedAt.Equal(now) {
		t.Fatalf("対応中があるのに稼働を変えている: %+v", status)
	}

	if err := db.Create(&agentStatusRow{UserID: "agent-2", Status: string(entity.AgentOffline), UpdatedAt: now}).Error; err != nil {
		t.Fatal(err)
	}
	busy := sampleTicket("work-2", entity.TicketInProgress)
	busy.AssigneeID = "agent-2"
	if _, err := tickets.Save(ctx, busy); err != nil {
		t.Fatal(err)
	}
	err = repo.GoAvailable(ctx, "agent-2", now.Add(time.Minute))
	if !errors.Is(err, port.ErrCannotBecomeAvailable) {
		t.Fatalf("got %v, want %v", err, port.ErrCannotBecomeAvailable)
	}
	var offline agentStatusRow
	if err := db.First(&offline, "user_id = ?", "agent-2").Error; err != nil {
		t.Fatal(err)
	}
	if offline.Status != string(entity.AgentOffline) {
		t.Fatalf("拒否したのに待機中にしている: %+v", offline)
	}
}

func TestGoOfflineReturnsInProgressTickets(t *testing.T) {
	db := openTestDB(t)
	repo := NewAgentStatusRepository(db)
	tickets := NewTicketRepository(db)
	ctx := context.Background()
	now := time.Date(2026, 12, 14, 4, 0, 0, 0, time.UTC)
	if err := db.Create(&agentStatusRow{UserID: "agent-1", Status: string(entity.AgentBusy), UpdatedAt: now}).Error; err != nil {
		t.Fatal(err)
	}

	none, err := repo.GoOffline(ctx, "agent-1", now, func(entity.Ticket) (int, error) { return 1, nil })
	if err != nil || none == nil || len(none) != 0 {
		t.Fatalf("空の離席が違う: %+v %v", none, err)
	}

	if err := db.Model(&agentStatusRow{}).Where("user_id = ?", "agent-1").Update("status", string(entity.AgentBusy)).Error; err != nil {
		t.Fatal(err)
	}
	first := sampleTicket("work-1", entity.TicketInProgress)
	first.AssigneeID = "agent-1"
	second := sampleTicket("work-2", entity.TicketInProgress)
	second.AssigneeID = "agent-1"
	closed := sampleTicket("closed-1", entity.TicketClosed)
	closed.AssigneeID = "agent-1"
	for _, ticket := range []entity.Ticket{first, second, closed} {
		if _, err := tickets.Save(ctx, ticket); err != nil {
			t.Fatal(err)
		}
	}
	released, err := repo.GoOffline(ctx, "agent-1", now, func(ticket entity.Ticket) (int, error) {
		if ticket.ID == "work-1" {
			return 30, nil
		}
		return 20, nil
	})
	if err != nil || len(released) != 2 {
		t.Fatalf("戻したチケットが違う: %+v %v", released, err)
	}
	scores := map[string]int{}
	for _, ticket := range released {
		scores[ticket.ID] = ticket.PriorityScore
		if ticket.Status != entity.TicketOpen || ticket.AssigneeID != "" || !ticket.ClaimedAt.IsZero() {
			t.Fatalf("待ちに戻していない: %+v", ticket)
		}
	}
	if scores["work-1"] != 30 || scores["work-2"] != 20 {
		t.Fatalf("点数が違う: %+v", scores)
	}
	still, err := tickets.FindByID(ctx, "closed-1")
	if err != nil || still.Status != entity.TicketClosed || still.AssigneeID != "agent-1" {
		t.Fatalf("完了したチケットを待ちに戻している: %+v %v", still, err)
	}
	var status agentStatusRow
	if err := db.First(&status, "user_id = ?", "agent-1").Error; err != nil {
		t.Fatal(err)
	}
	if status.Status != string(entity.AgentOffline) || !status.UpdatedAt.Equal(now) {
		t.Fatalf("離席にしていない: %+v", status)
	}
}

func TestGoOfflineKeepsWorkWhenScoreFails(t *testing.T) {
	db := openTestDB(t)
	repo := NewAgentStatusRepository(db)
	tickets := NewTicketRepository(db)
	ctx := context.Background()
	now := time.Date(2026, 12, 14, 5, 0, 0, 0, time.UTC)
	if err := db.Create(&agentStatusRow{UserID: "agent-1", Status: string(entity.AgentBusy), UpdatedAt: now}).Error; err != nil {
		t.Fatal(err)
	}
	working := sampleTicket("work-1", entity.TicketInProgress)
	working.AssigneeID = "agent-1"
	if _, err := tickets.Save(ctx, working); err != nil {
		t.Fatal(err)
	}
	scoreErr := errors.New("score")
	released, err := repo.GoOffline(ctx, "agent-1", now.Add(time.Minute), func(entity.Ticket) (int, error) {
		return 0, scoreErr
	})
	if !errors.Is(err, scoreErr) || released != nil {
		t.Fatalf("got released=%+v err=%v", released, err)
	}
	got, err := tickets.FindByID(ctx, "work-1")
	if err != nil || got.Status != entity.TicketInProgress || got.AssigneeID != "agent-1" || got.PriorityScore != 10 {
		t.Fatalf("点数の失敗でチケットを変えている: %+v %v", got, err)
	}
	var status agentStatusRow
	if err := db.First(&status, "user_id = ?", "agent-1").Error; err != nil {
		t.Fatal(err)
	}
	if status.Status != string(entity.AgentBusy) {
		t.Fatalf("点数の失敗で離席にしている: %+v", status)
	}
}

func TestAgentStatusList(t *testing.T) {
	db := openTestDB(t)
	repo := NewAgentStatusRepository(db)
	ctx := context.Background()
	listed, err := repo.List(ctx)
	if err != nil || listed == nil || len(listed) != 0 {
		t.Fatalf("空の一覧が違う: %+v %v", listed, err)
	}
	now := time.Date(2026, 12, 14, 6, 0, 0, 0, time.UTC)
	if err := db.Create(&agentStatusRow{UserID: "agent-1", Status: string(entity.AgentAvailable), UpdatedAt: now}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&agentStatusRow{UserID: "agent-2", Status: string(entity.AgentOffline), UpdatedAt: now}).Error; err != nil {
		t.Fatal(err)
	}
	listed, err = repo.List(ctx)
	if err != nil || len(listed) != 2 {
		t.Fatalf("一覧が違う: %+v %v", listed, err)
	}
	got := map[string]string{}
	for _, status := range listed {
		got[status.UserID] = status.Status
	}
	if got["agent-1"] != string(entity.AgentAvailable) || got["agent-2"] != string(entity.AgentOffline) {
		t.Fatalf("稼働が違う: %+v", got)
	}
}
