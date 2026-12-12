package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"escalator/entity"
	"escalator/port"
)

func TestClaimNext(t *testing.T) {
	t.Run("待機中でない", func(t *testing.T) {
		db := openTestDB(t)
		claims := NewClaimRepository(db)
		if err := db.Create(&agentStatusRow{
			UserID: "agent-1", Status: string(entity.AgentOffline), UpdatedAt: time.Now(),
		}).Error; err != nil {
			t.Fatal(err)
		}
		queue := &scriptQueue{items: []scriptPop{{id: "ticket-1", score: 10}}}
		_, err := claims.ClaimNext(context.Background(), "agent-1", queue, nil)
		if !errors.Is(err, port.ErrNotWaiting) {
			t.Fatalf("got %v, want %v", err, port.ErrNotWaiting)
		}
		if len(queue.popped) != 0 {
			t.Fatal("待機中でないのに待ち順から取り出している")
		}
		var status agentStatusRow
		if err := db.First(&status, "user_id = ?", "agent-1").Error; err != nil {
			t.Fatal(err)
		}
		if status.Status != string(entity.AgentOffline) {
			t.Fatalf("稼働を変えている: %+v", status)
		}
	})

	t.Run("対応中が残っている", func(t *testing.T) {
		db := openTestDB(t)
		claims := NewClaimRepository(db)
		tickets := NewTicketRepository(db)
		if err := db.Create(&agentStatusRow{
			UserID: "agent-1", Status: string(entity.AgentAvailable), UpdatedAt: time.Now(),
		}).Error; err != nil {
			t.Fatal(err)
		}
		working := sampleTicket("ticket-1", entity.TicketInProgress)
		working.AssigneeID = "agent-1"
		if _, err := tickets.Save(context.Background(), working); err != nil {
			t.Fatal(err)
		}
		queue := &scriptQueue{items: []scriptPop{{id: "ticket-2", score: 10}}}
		_, err := claims.ClaimNext(context.Background(), "agent-1", queue, nil)
		if !errors.Is(err, port.ErrAgentBusy) {
			t.Fatalf("got %v, want %v", err, port.ErrAgentBusy)
		}
		if len(queue.popped) != 0 {
			t.Fatal("対応中があるのに待ち順から取り出している")
		}
		got, err := tickets.FindByID(context.Background(), "ticket-1")
		if err != nil || got.Status != entity.TicketInProgress || got.AssigneeID != "agent-1" {
			t.Fatalf("対応中のチケットを変えている: %+v %v", got, err)
		}
	})

	t.Run("待ちが空", func(t *testing.T) {
		db := openTestDB(t)
		claims := NewClaimRepository(db)
		if err := db.Create(&agentStatusRow{
			UserID: "agent-1", Status: string(entity.AgentAvailable), UpdatedAt: time.Now(),
		}).Error; err != nil {
			t.Fatal(err)
		}
		queue := &scriptQueue{}
		_, err := claims.ClaimNext(context.Background(), "agent-1", queue, nil)
		if !errors.Is(err, port.ErrQueueEmpty) {
			t.Fatalf("got %v, want %v", err, port.ErrQueueEmpty)
		}
		var status agentStatusRow
		if err := db.First(&status, "user_id = ?", "agent-1").Error; err != nil {
			t.Fatal(err)
		}
		if status.Status != string(entity.AgentAvailable) {
			t.Fatalf("空きなのに稼働を変えている: %+v", status)
		}
	})

	t.Run("3回食い違う", func(t *testing.T) {
		db := openTestDB(t)
		claims := NewClaimRepository(db)
		tickets := NewTicketRepository(db)
		if err := db.Create(&agentStatusRow{
			UserID: "agent-1", Status: string(entity.AgentAvailable), UpdatedAt: time.Now(),
		}).Error; err != nil {
			t.Fatal(err)
		}
		closed := sampleTicket("closed-1", entity.TicketClosed)
		if _, err := tickets.Save(context.Background(), closed); err != nil {
			t.Fatal(err)
		}
		queue := &scriptQueue{items: []scriptPop{
			{id: "missing-1", score: 30},
			{id: "closed-1", score: 20},
			{id: "missing-2", score: 10},
		}}
		_, err := claims.ClaimNext(context.Background(), "agent-1", queue, nil)
		if !errors.Is(err, port.ErrQueueMismatch) {
			t.Fatalf("got %v, want %v", err, port.ErrQueueMismatch)
		}
		if len(queue.popped) != 3 || queue.popped[0] != "missing-1" || queue.popped[1] != "closed-1" || queue.popped[2] != "missing-2" {
			t.Fatalf("取り出しが違う: %+v", queue.popped)
		}
		got, err := tickets.FindByID(context.Background(), "closed-1")
		if err != nil || got.Status != entity.TicketClosed || got.AssigneeID != "" {
			t.Fatalf("完了したチケットを担当に付けている: %+v %v", got, err)
		}
		var status agentStatusRow
		if err := db.First(&status, "user_id = ?", "agent-1").Error; err != nil {
			t.Fatal(err)
		}
		if status.Status != string(entity.AgentAvailable) {
			t.Fatalf("食い違いで稼働を変えている: %+v", status)
		}
	})
}

type scriptPop struct {
	id    string
	score int
}

type scriptQueue struct {
	items  []scriptPop
	popped []string
}

func (q *scriptQueue) PopMax(ctx context.Context) (string, int, bool, error) {
	if len(q.items) == 0 {
		return "", 0, false, nil
	}
	next := q.items[0]
	q.items = q.items[1:]
	q.popped = append(q.popped, next.id)
	return next.id, next.score, true, nil
}

func (q *scriptQueue) Enqueue(ctx context.Context, ticketID string, score int) error { return nil }
func (q *scriptQueue) Remove(ctx context.Context, ticketID string) error             { return nil }
func (q *scriptQueue) Replace(ctx context.Context, ticketIDs []string, scores []int) error {
	return nil
}
