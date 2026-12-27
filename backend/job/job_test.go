package job

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"escalator/usecase"
)

func TestRecoverDemoStopsThePreviousRun(t *testing.T) {
	demo := &fakeDemo{}
	if err := RecoverDemo(context.Background(), demo); err != nil || !demo.called {
		t.Fatalf("前回のデモを止められていない: %v", err)
	}
	demo.err = errors.New("止められない")
	if err := RecoverDemo(context.Background(), demo); err == nil {
		t.Fatal("止められないデモを成功にしている")
	}
}

func TestStartWaitsUntilTheJobsStop(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	scores := &fakeScores{}
	release := &fakeRelease{}
	wait, err := Start(ctx, &fakeDemo{}, NewRecalcPriority(scores, &fakeDashboard{}, fakeNotices{}, &fakeLock{ok: true}, time.Hour), NewReleaseDisconnectedAgent(release, time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	done := make(chan struct{})
	go func() {
		wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("定期処理が終わっていない")
	}

	if _, err := Start(context.Background(), &fakeDemo{err: errors.New("止められない")}, NewRecalcPriority(scores, nil, fakeNotices{}, &fakeLock{ok: true}, time.Hour), NewReleaseDisconnectedAgent(release, time.Hour)); err == nil {
		t.Fatal("前回のデモを止められない起動を続けている")
	}
}

func TestRecalcPriorityRebuildsThenRepeats(t *testing.T) {
	scores := &fakeScores{}
	dashboard := &fakeDashboard{}
	job := NewRecalcPriority(scores, dashboard, fakeNotices{}, &fakeLock{ok: true}, 20*time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		job.Run(ctx)
		close(done)
	}()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if scores.rebuilt() > 0 && scores.executed() > 0 && dashboard.published() > 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("点数のやり直しが終わっていない")
	}
	if scores.rebuilt() == 0 || scores.executed() == 0 || dashboard.published() < 2 {
		t.Fatalf("作り直しとやり直しが足りない: rebuilt=%d executed=%d published=%d", scores.rebuilt(), scores.executed(), dashboard.published())
	}
}

func TestRecalcPriorityKeepsGoingWhenAStepFails(t *testing.T) {
	scores := &fakeScores{rebuildErr: errors.New("作り直せない"), executeErr: errors.New("やり直せない")}
	dashboard := &fakeDashboard{}
	job := NewRecalcPriority(scores, dashboard, fakeNotices{}, &fakeLock{ok: true}, time.Hour)
	job.rebuild(context.Background())
	job.runOnce(context.Background())
	if scores.rebuilt() != 1 || scores.executed() != 1 || dashboard.published() != 2 {
		t.Fatalf("失敗しても現場の数字を知らせていない: rebuilt=%d executed=%d published=%d", scores.rebuilt(), scores.executed(), dashboard.published())
	}

	job = NewRecalcPriority(scores, nil, fakeNotices{}, &fakeLock{ok: true}, time.Hour)
	job.rebuild(context.Background())
	job.runOnce(context.Background())

	job = NewRecalcPriority(scores, dashboard, fakeNotices{}, &fakeLock{ok: false}, time.Hour)
	before := scores.rebuilt()
	job.rebuild(context.Background())
	job.runOnce(context.Background())
	if scores.rebuilt() != before {
		t.Fatal("鍵が取れないのに作り直している")
	}

	job = NewRecalcPriority(scores, dashboard, fakeNotices{}, &fakeLock{err: errors.New("取れない")}, time.Hour)
	job.rebuild(context.Background())
	job.runOnce(context.Background())
	if scores.rebuilt() != before {
		t.Fatal("鍵を確認できないのに作り直している")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	job = NewRecalcPriority(scores, dashboard, fakeNotices{}, &fakeLock{ok: true}, time.Hour)
	job.rebuild(ctx)
	job.runOnce(ctx)
	if scores.rebuilt() != before {
		t.Fatal("止まったあとに作り直している")
	}
}

func TestReleaseDisconnectedAgentChecksUntilStopped(t *testing.T) {
	release := &fakeRelease{}
	job := NewReleaseDisconnectedAgent(release, 20*time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		job.Run(ctx)
		close(done)
	}()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && release.called() == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("担当者の確認が終わっていない")
	}
	if release.called() == 0 {
		t.Fatal("接続の切れた担当者を確認していない")
	}

	release = &fakeRelease{err: errors.New("確認できない")}
	job = NewReleaseDisconnectedAgent(release, 20*time.Millisecond)
	ctx, cancel = context.WithCancel(context.Background())
	done = make(chan struct{})
	go func() {
		job.Run(ctx)
		close(done)
	}()
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && release.called() == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("確認に失敗した処理が終わっていない")
	}
	if release.called() == 0 {
		t.Fatal("失敗する確認を一度もしていない")
	}
}

func TestReleaseDisconnectedAgentStopsWhenTheTickAndStopArriveTogether(t *testing.T) {
	for i := 0; i < 200; i++ {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		job := NewReleaseDisconnectedAgent(&fakeRelease{}, time.Nanosecond)
		done := make(chan struct{})
		go func() {
			job.Run(ctx)
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("止めた確認が終わっていない")
		}
	}
}

type fakeDemo struct {
	called bool
	err    error
}

func (d *fakeDemo) Recover(context.Context) error {
	d.called = true
	return d.err
}

type fakeScores struct {
	mu         sync.Mutex
	rebuilds   int
	executes   int
	rebuildErr error
	executeErr error
}

func (s *fakeScores) Rebuild(context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rebuilds++
	return s.rebuildErr
}

func (s *fakeScores) Execute(context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.executes++
	return s.executeErr
}

func (s *fakeScores) rebuilt() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rebuilds
}

func (s *fakeScores) executed() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.executes
}

type fakeDashboard struct {
	mu    sync.Mutex
	count int
}

func (d *fakeDashboard) Publish(context.Context, usecase.Notifier) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.count++
}

func (d *fakeDashboard) published() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.count
}

type fakeNotices struct{}

func (fakeNotices) Send(usecase.Message) {}

type fakeLock struct {
	ok  bool
	err error
}

func (l *fakeLock) TryLock(context.Context, string, time.Duration) (string, bool, error) {
	return "token", l.ok, l.err
}

func (l *fakeLock) Unlock(context.Context, string, string) error {
	return nil
}

type fakeRelease struct {
	mu    sync.Mutex
	count int
	err   error
}

func (r *fakeRelease) Execute(context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.count++
	return r.err
}

func (r *fakeRelease) called() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.count
}
