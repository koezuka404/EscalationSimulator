package repository

import (
	"context"
	"errors"
	"testing"

	"escalator/entity"
	"escalator/port"
)

func TestUserSaveRejectsTakenEmail(t *testing.T) {
	db := openTestDB(t)
	repo := NewUserRepository(db)
	ctx := context.Background()
	saved, err := repo.Save(ctx, applicant("user@example.com"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = repo.Save(ctx, applicant("user@example.com"))
	if !errors.Is(err, port.ErrEmailTaken) {
		t.Fatalf("got %v, want %v", err, port.ErrEmailTaken)
	}
	_, err = repo.SaveAgent(ctx, agent("user@example.com"))
	if !errors.Is(err, port.ErrEmailTaken) {
		t.Fatalf("got %v, want %v", err, port.ErrEmailTaken)
	}
	got, err := repo.FindByEmail(ctx, "user@example.com")
	if err != nil || got.ID != saved.ID || got.Role != entity.RoleApplicant {
		t.Fatalf("先の登録が残っていない: %+v %v", got, err)
	}
	var count int64
	if err := db.Model(&userRow{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("利用者が %d 件ある", count)
	}
	var statuses int64
	if err := db.Model(&agentStatusRow{}).Count(&statuses).Error; err != nil {
		t.Fatal(err)
	}
	if statuses != 0 {
		t.Fatal("登録できなかった担当者の稼働が残っている")
	}
}

func TestUserSaveAgentRejectsTakenEmail(t *testing.T) {
	db := openTestDB(t)
	repo := NewUserRepository(db)
	ctx := context.Background()
	saved, err := repo.SaveAgent(ctx, agent("agent@example.com"))
	if err != nil {
		t.Fatal(err)
	}
	var status agentStatusRow
	if err := db.First(&status, "user_id = ?", saved.ID).Error; err != nil {
		t.Fatal(err)
	}
	if status.Status != string(entity.AgentAvailable) {
		t.Fatalf("待機中で作っていない: %+v", status)
	}
	_, err = repo.SaveAgent(ctx, agent("agent@example.com"))
	if !errors.Is(err, port.ErrEmailTaken) {
		t.Fatalf("got %v, want %v", err, port.ErrEmailTaken)
	}
	_, err = repo.Save(ctx, applicant("agent@example.com"))
	if !errors.Is(err, port.ErrEmailTaken) {
		t.Fatalf("got %v, want %v", err, port.ErrEmailTaken)
	}
	var users int64
	if err := db.Model(&userRow{}).Count(&users).Error; err != nil {
		t.Fatal(err)
	}
	var statuses int64
	if err := db.Model(&agentStatusRow{}).Count(&statuses).Error; err != nil {
		t.Fatal(err)
	}
	if users != 1 || statuses != 1 {
		t.Fatalf("重複のあと users=%d statuses=%d", users, statuses)
	}
	other, err := repo.SaveAgent(ctx, agent("other@example.com"))
	if err != nil || other.Email != "other@example.com" {
		t.Fatalf("別のメールを登録できていない: %+v %v", other, err)
	}
}

func applicant(email string) entity.User {
	return entity.User{
		Email:        email,
		PasswordHash: "hash",
		Name:         "申請者",
		Role:         entity.RoleApplicant,
		Status:       entity.StatusActive,
		AuthVersion:  1,
	}
}

func agent(email string) entity.User {
	return entity.User{
		Email:        email,
		PasswordHash: "hash",
		Name:         "担当者",
		Role:         entity.RoleAgent,
		Status:       entity.StatusActive,
		AuthVersion:  1,
	}
}
