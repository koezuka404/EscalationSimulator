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

func TestSessionRefresh(t *testing.T) {
	db := openTestDB(t)
	repo := NewSessionRepository(db)
	ctx := context.Background()
	now := time.Date(2026, 12, 11, 8, 0, 0, 0, time.UTC)

	_, err := repo.FindUserIDByHash(ctx, "missing")
	if !errors.Is(err, port.ErrInvalidRefresh) {
		t.Fatalf("got %v, want %v", err, port.ErrInvalidRefresh)
	}
	userID, reused, err := repo.Rotate(ctx, "missing", entity.Session{TokenHash: "new", ExpiresAt: now.Add(time.Hour)}, now)
	if !errors.Is(err, port.ErrInvalidRefresh) || reused || userID != "" {
		t.Fatalf("無い印を受け付けた: user=%s reused=%v err=%v", userID, reused, err)
	}

	if err := repo.Save(ctx, entity.Session{
		ID: "expired", UserID: "user-1", TokenHash: "expired-hash", FamilyID: "family-expired", ExpiresAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	_, _, err = repo.Rotate(ctx, "expired-hash", entity.Session{TokenHash: "after-expired", ExpiresAt: now.Add(time.Hour)}, now)
	if !errors.Is(err, port.ErrInvalidRefresh) {
		t.Fatalf("got %v, want %v", err, port.ErrInvalidRefresh)
	}
	if sessionByHash(t, db, "expired-hash").Revoked {
		t.Fatal("期限切れの印を無効にしている")
	}

	if err := repo.Save(ctx, entity.Session{
		ID: "old", UserID: "user-1", TokenHash: "old-hash", FamilyID: "family-1", ExpiresAt: now.Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	if err := repo.Save(ctx, entity.Session{
		ID: "sibling", UserID: "user-1", TokenHash: "sibling-hash", FamilyID: "family-1", ExpiresAt: now.Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	if err := repo.Save(ctx, entity.Session{
		ID: "other", UserID: "user-2", TokenHash: "other-hash", FamilyID: "family-2", ExpiresAt: now.Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}

	userID, reused, err = repo.Rotate(ctx, "old-hash", entity.Session{
		TokenHash: "new-hash", FamilyID: "ignored", UserID: "ignored", ExpiresAt: now.Add(2 * time.Hour),
	}, now)
	if err != nil || reused || userID != "user-1" {
		t.Fatalf("入れ替えが違う: user=%s reused=%v err=%v", userID, reused, err)
	}
	old := sessionByHash(t, db, "old-hash")
	fresh := sessionByHash(t, db, "new-hash")
	if !old.Revoked || fresh.Revoked || fresh.UserID != "user-1" || fresh.FamilyID != "family-1" {
		t.Fatalf("新しい印が違う: old=%+v new=%+v", old, fresh)
	}
	if sessionByHash(t, db, "sibling-hash").Revoked || sessionByHash(t, db, "other-hash").Revoked {
		t.Fatal("入れ替えだけで他の印を無効にしている")
	}

	userID, reused, err = repo.Rotate(ctx, "old-hash", entity.Session{TokenHash: "again", ExpiresAt: now.Add(time.Hour)}, now)
	if err != nil || !reused || userID != "user-1" {
		t.Fatalf("使い回しを見つけていない: user=%s reused=%v err=%v", userID, reused, err)
	}
	if !sessionByHash(t, db, "old-hash").Revoked || !sessionByHash(t, db, "new-hash").Revoked || !sessionByHash(t, db, "sibling-hash").Revoked {
		t.Fatal("同じ一族の印が残っている")
	}
	if sessionByHash(t, db, "other-hash").Revoked {
		t.Fatal("別の一族の印も無効にしている")
	}
	found, err := repo.FindUserIDByHash(ctx, "new-hash")
	if err != nil || found != "user-1" {
		t.Fatalf("無効にした印から利用者を取れていない: %s %v", found, err)
	}
}

func TestSessionRevokeByHash(t *testing.T) {
	db := openTestDB(t)
	repo := NewSessionRepository(db)
	ctx := context.Background()
	if err := repo.RevokeByHash(ctx, "missing"); err != nil {
		t.Fatal(err)
	}
	if err := repo.Save(ctx, entity.Session{
		UserID: "user-1", TokenHash: "hash-1", FamilyID: "family-1", ExpiresAt: time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC),
	}); err != nil {
		t.Fatal(err)
	}
	row := sessionByHash(t, db, "hash-1")
	if row.ID == "" || row.Revoked {
		t.Fatalf("印を作っていない: %+v", row)
	}
	if err := repo.RevokeByHash(ctx, "hash-1"); err != nil {
		t.Fatal(err)
	}
	if !sessionByHash(t, db, "hash-1").Revoked {
		t.Fatal("印を無効にしていない")
	}
}

func sessionByHash(t *testing.T, db *gorm.DB, hash string) sessionRow {
	t.Helper()
	var row sessionRow
	if err := db.Where("token_hash = ?", hash).First(&row).Error; err != nil {
		t.Fatal(err)
	}
	return row
}
