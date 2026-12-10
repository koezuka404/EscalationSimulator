package usecase

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestWithPriorityLockRunsOnlyTheHolder(t *testing.T) {
	locks := &memLock{ok: true}
	ran := false
	WithPriorityLock(context.Background(), locks, time.Minute, "飛ばしました", func() { ran = true })
	if !ran || !locks.unlocked || locks.key != PriorityLockKey {
		t.Fatalf("先に取れた処理を実行していない: ran=%v %+v", ran, locks)
	}

	locks.ok = false
	locks.unlocked = false
	ran = false
	WithPriorityLock(context.Background(), locks, time.Minute, "飛ばしました", func() { ran = true })
	if ran || locks.unlocked {
		t.Fatal("別のやり直し中なのに実行している")
	}

	locks.ok = true
	locks.unlockErr = errors.New("戻せない")
	ran = false
	WithPriorityLock(context.Background(), locks, time.Minute, "", func() { ran = true })
	if !ran {
		t.Fatal("鍵を戻せなくても、取れた処理を取り消している")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	ran = false
	WithPriorityLock(ctx, locks, time.Minute, "", func() { ran = true })
	if ran {
		t.Fatal("止まったあとにやり直しを始めている")
	}
}
