package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"

	"escalator/entity"
	"escalator/port"
)

func TestDemoRunLifecycle(t *testing.T) {
	repo := NewDemoRepository(openTestDB(t))
	ctx := context.Background()
	at := time.Date(2026, 12, 14, 2, 0, 0, 0, time.UTC)

	_, err := repo.AddGenerated(ctx, "missing")
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("got %v, want %v", err, gorm.ErrRecordNotFound)
	}
	_, err = repo.StopRunning(ctx, at)
	if !errors.Is(err, port.ErrDemoNotRunning) {
		t.Fatalf("got %v, want %v", err, port.ErrDemoNotRunning)
	}
	if err := repo.CloseInterrupted(ctx, at); err != nil {
		t.Fatal(err)
	}

	started, err := repo.Start(ctx, entity.DemoRun{
		StartedBy: "admin-1", TotalCount: 3, IntervalSec: 5, Distribution: entity.DemoEven, StartedAt: at,
	})
	if err != nil || started.ID == "" || started.Status != entity.DemoRunning || started.GeneratedCount != 0 {
		t.Fatalf("開始が違う: %+v %v", started, err)
	}
	_, err = repo.Start(ctx, entity.DemoRun{ID: "other", StartedBy: "admin-1", StartedAt: at})
	if !errors.Is(err, port.ErrDemoRunning) {
		t.Fatalf("got %v, want %v", err, port.ErrDemoRunning)
	}
	grown, err := repo.AddGenerated(ctx, started.ID)
	if err != nil || grown.GeneratedCount != 1 || grown.Status != entity.DemoRunning {
		t.Fatalf("件数を増やせていない: %+v %v", grown, err)
	}
	finished, changed, err := repo.Finish(ctx, started.ID, entity.DemoCompleted, at.Add(time.Minute))
	if err != nil || !changed || finished.Status != entity.DemoCompleted || !finished.StoppedAt.Equal(at.Add(time.Minute)) || finished.GeneratedCount != 1 {
		t.Fatalf("完了が違う: %+v changed=%v err=%v", finished, changed, err)
	}
	_, err = repo.AddGenerated(ctx, started.ID)
	if !errors.Is(err, port.ErrDemoNotRunning) {
		t.Fatalf("got %v, want %v", err, port.ErrDemoNotRunning)
	}
	again, changed, err := repo.Finish(ctx, started.ID, entity.DemoStopped, at.Add(2*time.Minute))
	if err != nil || changed || again.Status != entity.DemoCompleted || !again.StoppedAt.Equal(at.Add(time.Minute)) {
		t.Fatalf("止まったデモを変えている: %+v changed=%v err=%v", again, changed, err)
	}
	_, _, err = repo.Finish(ctx, "missing", entity.DemoStopped, at)
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("got %v, want %v", err, gorm.ErrRecordNotFound)
	}

	running, err := repo.Start(ctx, entity.DemoRun{ID: "run-2", StartedBy: "admin-1", TotalCount: 1, StartedAt: at})
	if err != nil || running.ID != "run-2" || running.Status != entity.DemoRunning {
		t.Fatalf("2件目を始められていない: %+v %v", running, err)
	}
	stopped, err := repo.StopRunning(ctx, at.Add(3*time.Minute))
	if err != nil || stopped.ID != "run-2" || stopped.Status != entity.DemoStopped || !stopped.StoppedAt.Equal(at.Add(3*time.Minute)) {
		t.Fatalf("実行中を止めていない: %+v %v", stopped, err)
	}

	if _, err := repo.Start(ctx, entity.DemoRun{ID: "run-3", StartedBy: "admin-2", StartedAt: at}); err != nil {
		t.Fatal(err)
	}
	if err := repo.CloseInterrupted(ctx, at.Add(4*time.Minute)); err != nil {
		t.Fatal(err)
	}
	closed, changed, err := repo.Finish(ctx, "run-3", entity.DemoCompleted, at.Add(5*time.Minute))
	if err != nil || changed || closed.Status != entity.DemoStopped || !closed.StoppedAt.Equal(at.Add(4*time.Minute)) {
		t.Fatalf("中断を完了にしている: %+v changed=%v err=%v", closed, changed, err)
	}
}
