package rule

import (
	"testing"
	"time"

	"escalator/entity"
)

func TestAttemptLocked(t *testing.T) {
	now := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	if AttemptLocked(entity.LoginAttempt{}, now) {
		t.Fatal("停止時刻が無いのに止まっている")
	}
	if !AttemptLocked(entity.LoginAttempt{LockedUntil: now.Add(time.Minute)}, now) {
		t.Fatal("停止時刻の前なのに通っている")
	}
	if AttemptLocked(entity.LoginAttempt{LockedUntil: now}, now) {
		t.Fatal("停止時刻ちょうどは、もう止めない")
	}
}
