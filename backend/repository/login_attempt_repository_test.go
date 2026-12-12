package repository

import (
	"context"
	"testing"
	"time"

	"escalator/entity"
)

func TestLoginAttemptFindsPairAndSaves(t *testing.T) {
	repo := NewLoginAttemptRepository(openTestDB(t))
	ctx := context.Background()
	failedAt := time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC)
	lockedUntil := failedAt.Add(15 * time.Minute)

	missing, err := repo.Find(ctx, "user@example.com", "203.0.113.5")
	if err != nil {
		t.Fatal(err)
	}
	if missing.ID != "" || missing.Email != "user@example.com" || missing.IPAddress != "203.0.113.5" || missing.FailedCount != 0 {
		t.Fatalf("無い失敗が違う: %+v", missing)
	}

	missing.FailedCount = 1
	missing.LastFailedAt = failedAt
	if err := repo.Save(ctx, missing); err != nil {
		t.Fatal(err)
	}
	saved, err := repo.Find(ctx, "user@example.com", "203.0.113.5")
	if err != nil {
		t.Fatal(err)
	}
	if saved.ID == "" || saved.FailedCount != 1 || !saved.LastFailedAt.Equal(failedAt) || !saved.LockedUntil.IsZero() {
		t.Fatalf("保存した失敗が違う: %+v", saved)
	}

	otherIP, err := repo.Find(ctx, "user@example.com", "203.0.113.9")
	if err != nil {
		t.Fatal(err)
	}
	if otherIP.ID != "" || otherIP.FailedCount != 0 {
		t.Fatalf("別の接続元を同じ行にしている: %+v", otherIP)
	}
	otherEmail, err := repo.Find(ctx, "other@example.com", "203.0.113.5")
	if err != nil {
		t.Fatal(err)
	}
	if otherEmail.ID != "" || otherEmail.FailedCount != 0 {
		t.Fatalf("別のメールを同じ行にしている: %+v", otherEmail)
	}

	saved.FailedCount = 5
	saved.LockedUntil = lockedUntil
	saved.LastFailedAt = failedAt.Add(time.Minute)
	if err := repo.Save(ctx, saved); err != nil {
		t.Fatal(err)
	}
	updated, err := repo.Find(ctx, "user@example.com", "203.0.113.5")
	if err != nil {
		t.Fatal(err)
	}
	if updated.ID != saved.ID || updated.FailedCount != 5 || !updated.LockedUntil.Equal(lockedUntil) || !updated.LastFailedAt.Equal(failedAt.Add(time.Minute)) {
		t.Fatalf("同じ行を更新していない: %+v", updated)
	}
	again, err := repo.Find(ctx, "user@example.com", "203.0.113.9")
	if err != nil || again.ID != "" {
		t.Fatalf("別の接続元に回数を写している: %+v %v", again, err)
	}
}

func TestLoginAttemptClearsLockOnTheSameRow(t *testing.T) {
	repo := NewLoginAttemptRepository(openTestDB(t))
	ctx := context.Background()
	until := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	attempt := entity.LoginAttempt{
		Email:       "user@example.com",
		IPAddress:   "203.0.113.5",
		FailedCount: 5,
		LockedUntil: until,
	}
	if err := repo.Save(ctx, attempt); err != nil {
		t.Fatal(err)
	}
	saved, err := repo.Find(ctx, "user@example.com", "203.0.113.5")
	if err != nil {
		t.Fatal(err)
	}
	saved.FailedCount = 0
	saved.LockedUntil = time.Time{}
	if err := repo.Save(ctx, saved); err != nil {
		t.Fatal(err)
	}
	cleared, err := repo.Find(ctx, "user@example.com", "203.0.113.5")
	if err != nil {
		t.Fatal(err)
	}
	if cleared.ID != saved.ID || cleared.FailedCount != 0 || !cleared.LockedUntil.IsZero() {
		t.Fatalf("回数と停止を戻せない: %+v", cleared)
	}
}
