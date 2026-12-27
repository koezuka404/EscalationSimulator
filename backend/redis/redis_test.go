package redis

import (
	"context"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

const testRedisURL = "redis://127.0.0.1:6384/15"

func TestOpenConnectsAndRejectsABadAddress(t *testing.T) {
	order := openOrder(t)
	if err := order.Ping(context.Background()); err != nil {
		t.Fatalf("応答を確認できていない: %v", err)
	}

	if _, err := Open("://bad"); err == nil {
		t.Fatal("読めない接続先を受けている")
	}
	if _, err := Open("redis://127.0.0.1:1/0"); err == nil {
		t.Fatal("届かない接続先を受けている")
	}

	if err := order.Close(); err != nil {
		t.Fatal(err)
	}
	if err := order.Ping(context.Background()); err == nil {
		t.Fatal("閉じた接続の確認を成功にしている")
	}
}

func TestTicketOrderKeepsTheHighestScoreFirst(t *testing.T) {
	order := openOrder(t)
	ctx := context.Background()

	id, score, ok, err := order.PopMax(ctx)
	if err != nil || ok || id != "" || score != 0 {
		t.Fatalf("空の待ち順から取り出している: %q %d %v %v", id, score, ok, err)
	}

	if err := order.Enqueue(ctx, "low", 10); err != nil {
		t.Fatal(err)
	}
	if err := order.Enqueue(ctx, "high", 30); err != nil {
		t.Fatal(err)
	}
	if err := order.Enqueue(ctx, "low", 20); err != nil {
		t.Fatal(err)
	}
	id, score, ok, err = order.PopMax(ctx)
	if err != nil || !ok || id != "high" || score != 30 {
		t.Fatalf("点数の高いチケットを先に出していない: %q %d %v %v", id, score, ok, err)
	}

	if err := order.Remove(ctx, "low"); err != nil {
		t.Fatal(err)
	}
	if err := order.Remove(ctx, "missing"); err != nil {
		t.Fatal(err)
	}
	id, _, ok, err = order.PopMax(ctx)
	if err != nil || ok || id != "" {
		t.Fatalf("外したチケットが残っている: %q %v %v", id, ok, err)
	}

	if err := order.Replace(ctx, []string{"a"}, []int{1, 2}); err == nil {
		t.Fatal("件数の合わない載せ替えを受けている")
	}
	if err := order.Replace(ctx, []string{"keep", "next"}, []int{5, 9}); err != nil {
		t.Fatal(err)
	}
	id, score, ok, err = order.PopMax(ctx)
	if err != nil || !ok || id != "next" || score != 9 {
		t.Fatalf("載せ替えた待ち順が違う: %q %d %v %v", id, score, ok, err)
	}
	if err := order.Replace(ctx, nil, nil); err != nil {
		t.Fatal(err)
	}
	_, _, ok, err = order.PopMax(ctx)
	if err != nil || ok {
		t.Fatalf("空の載せ替えのあと待ち順が残っている: %v %v", ok, err)
	}

	if err := order.client.ZAdd(ctx, ticketQueueKey, goredis.Z{Score: 1, Member: ""}).Err(); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := order.PopMax(ctx); err == nil {
		t.Fatal("壊れた待ち順を成功にしている")
	}

	order.client.AddHook(nilPopHook{})
	id, score, ok, err = order.PopMax(ctx)
	if err != nil || ok || id != "" || score != 0 {
		t.Fatalf("キーの無い待ち順を空にしていない: %q %d %v %v", id, score, ok, err)
	}
}

func TestTicketOrderReportsAClosedQueue(t *testing.T) {
	order := openOrder(t)
	ctx := context.Background()
	if err := order.Close(); err != nil {
		t.Fatal(err)
	}
	if err := order.Enqueue(ctx, "ticket", 1); err == nil {
		t.Fatal("閉じた待ち順へ載せている")
	}
	if _, _, _, err := order.PopMax(ctx); err == nil {
		t.Fatal("閉じた待ち順から取り出している")
	}
	if err := order.Remove(ctx, "ticket"); err == nil {
		t.Fatal("閉じた待ち順から外している")
	}
	if err := order.Replace(ctx, []string{"ticket"}, []int{1}); err == nil {
		t.Fatal("閉じた待ち順を載せ替えている")
	}
	if _, _, err := order.TryLock(ctx, "lock:test", time.Second); err == nil {
		t.Fatal("閉じた接続で鍵を取れている")
	}
	if err := order.Unlock(ctx, "lock:test", "token"); err == nil {
		t.Fatal("閉じた接続で鍵を外している")
	}
}

func TestTicketOrderLocksOnlyTheHolder(t *testing.T) {
	order := openOrder(t)
	ctx := context.Background()
	token, ok, err := order.TryLock(ctx, "lock:test", time.Minute)
	if err != nil || !ok || token == "" {
		t.Fatalf("空いている鍵を取れていない: %q %v %v", token, ok, err)
	}
	again, ok, err := order.TryLock(ctx, "lock:test", time.Minute)
	if err != nil || ok || again != "" {
		t.Fatalf("持っている鍵を重ねて取れている: %q %v %v", again, ok, err)
	}
	if err := order.Unlock(ctx, "lock:test", "other"); err != nil {
		t.Fatal(err)
	}
	_, ok, err = order.TryLock(ctx, "lock:test", time.Minute)
	if err != nil || ok {
		t.Fatalf("違う合言葉で鍵が外れている: %v %v", ok, err)
	}
	if err := order.Unlock(ctx, "lock:test", token); err != nil {
		t.Fatal(err)
	}
	_, ok, err = order.TryLock(ctx, "lock:test", time.Minute)
	if err != nil || !ok {
		t.Fatalf("外した鍵を取り直せていない: %v %v", ok, err)
	}
}

func TestGateAllowsUntilTheBucketIsEmpty(t *testing.T) {
	order := openOrder(t)
	gate := NewGate(order)
	ctx := context.Background()

	allowed, err := gate.Take(ctx, "login", 1, 1)
	if err != nil || !allowed {
		t.Fatalf("最初の操作を受け付けていない: %v %v", allowed, err)
	}
	allowed, err = gate.Take(ctx, "login", 1, 1)
	if err != nil || allowed {
		t.Fatalf("残りの無い操作を受け付けている: %v %v", allowed, err)
	}

	allowed, err = gate.Take(ctx, "burst", 2, 0)
	if err != nil || !allowed {
		t.Fatalf("戻らない上限の最初を受け付けていない: %v %v", allowed, err)
	}
	allowed, err = gate.Take(ctx, "wide", 100, 1)
	if err != nil || !allowed {
		t.Fatalf("長い期限の操作を受け付けていない: %v %v", allowed, err)
	}

	if err := order.client.HSet(ctx, limitKeyPrefix+"clock", "tokens", "1", "ts", time.Now().Add(time.Hour).UnixMilli()).Err(); err != nil {
		t.Fatal(err)
	}
	allowed, err = gate.Take(ctx, "clock", 1, 1)
	if err != nil || !allowed {
		t.Fatalf("時計が戻った記録を受け付けていない: %v %v", allowed, err)
	}

	if err := order.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := gate.Take(ctx, "login", 1, 1); err == nil {
		t.Fatal("閉じた保存先の回数を数えている")
	}
}

func TestBusDeliversNoticesUntilStopped(t *testing.T) {
	order := openOrder(t)
	bus := NewBus(order)
	if bus.Origin() == "" {
		t.Fatal("この起動の印が無い")
	}
	if err := bus.Publish(context.Background(), "notice", []byte("hello")); err != nil {
		t.Fatalf("知らせを渡せていない: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	got := make(chan string, 1)
	done := make(chan struct{})
	go func() {
		bus.Listen(ctx, []string{"notice"}, func(channel string, payload []byte) {
			got <- channel + ":" + string(payload)
		})
		close(done)
	}()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		_ = bus.Publish(context.Background(), "notice", []byte("hello"))
		select {
		case message := <-got:
			if message != "notice:hello" {
				t.Fatalf("届いた知らせが違う: %q", message)
			}
			cancel()
			select {
			case <-done:
			case <-time.After(2 * time.Second):
				t.Fatal("知らせの受け取りが終わっていない")
			}
			goto stopped
		case <-time.After(50 * time.Millisecond):
		}
	}
	cancel()
	t.Fatal("知らせを受け取れていない")

stopped:
	cancelled, stop := context.WithCancel(context.Background())
	stop()
	bus.Listen(cancelled, []string{"notice"}, func(string, []byte) {
		t.Fatal("止まったあとに知らせを待っている")
	})

	if err := order.Close(); err != nil {
		t.Fatal(err)
	}
	if err := bus.Publish(context.Background(), "notice", []byte("hello")); err == nil {
		t.Fatal("閉じた接続で知らせを渡している")
	}

	failed, cancelFailed := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancelFailed()
	bus.Listen(failed, []string{"notice"}, func(string, []byte) {
		t.Fatal("購読できない接続で知らせを受け取っている")
	})
}

func TestBusRetriesAfterAFailedSubscribe(t *testing.T) {
	order := openOrder(t)
	bus := NewBus(order)
	if err := order.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3500*time.Millisecond)
	defer cancel()
	started := time.Now()
	bus.Listen(ctx, []string{"notice"}, func(string, []byte) {
		t.Fatal("購読できない接続で知らせを受け取っている")
	})
	if time.Since(started) < 3*time.Second {
		t.Fatal("つなぎ直す前に終わっている")
	}
}

func TestBusReconnectsWhenTheChannelCloses(t *testing.T) {
	order := openOrder(t)
	bus := NewBus(order)
	ctx, cancel := context.WithCancel(context.Background())
	got := make(chan struct{})
	done := make(chan struct{})
	go func() {
		bus.Listen(ctx, []string{"notice"}, func(string, []byte) {
			select {
			case <-got:
			default:
				close(got)
			}
		})
		close(done)
	}()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		_ = bus.Publish(context.Background(), "notice", []byte("ready"))
		select {
		case <-got:
			goto listening
		case <-time.After(50 * time.Millisecond):
		}
	}
	cancel()
	t.Fatal("知らせを受け取れていない")

listening:
	if err := order.client.Close(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("閉じた受け取り口のあとで終わっていない")
	}
}

func TestWaitStopsWhenTheLifetimeEnds(t *testing.T) {
	if !wait(context.Background(), 10*time.Millisecond) {
		t.Fatal("待ち終わったのに止めたことにしている")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if wait(ctx, time.Second) {
		t.Fatal("止まった待ちを待ち終わりにしている")
	}
}

type nilPopHook struct{}

func (nilPopHook) DialHook(next goredis.DialHook) goredis.DialHook {
	return next
}

func (nilPopHook) ProcessHook(next goredis.ProcessHook) goredis.ProcessHook {
	return func(ctx context.Context, cmd goredis.Cmder) error {
		if cmd.Name() == "zpopmax" {
			cmd.SetErr(goredis.Nil)
			return goredis.Nil
		}
		return next(ctx, cmd)
	}
}

func (nilPopHook) ProcessPipelineHook(next goredis.ProcessPipelineHook) goredis.ProcessPipelineHook {
	return next
}

func openOrder(t *testing.T) *TicketOrder {
	t.Helper()
	order, err := Open(testRedisURL)
	if err != nil {
		t.Fatal(err)
	}
	if err := order.client.FlushDB(context.Background()).Err(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = order.Close() })
	return order
}
