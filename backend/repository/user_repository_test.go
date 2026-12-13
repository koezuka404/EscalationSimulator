package repository

import (
	"context"
	"errors"
	"testing"
	"time"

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

func TestUserFindAndLoginState(t *testing.T) {
	repo := NewUserRepository(openTestDB(t))
	ctx := context.Background()
	saved, err := repo.Save(ctx, applicant("user@example.com"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = repo.FindByID(ctx, "missing")
	if !errors.Is(err, port.ErrUserNotFound) {
		t.Fatalf("got %v, want %v", err, port.ErrUserNotFound)
	}
	_, err = repo.FindByEmail(ctx, "missing@example.com")
	if !errors.Is(err, port.ErrUserNotFound) {
		t.Fatalf("got %v, want %v", err, port.ErrUserNotFound)
	}
	got, err := repo.FindByID(ctx, saved.ID)
	if err != nil || got.Email != saved.Email || got.Name != saved.Name || got.Role != entity.RoleApplicant || got.AuthVersion != 1 {
		t.Fatalf("見つけた利用者が違う: %+v %v", got, err)
	}

	lockedUntil := time.Date(2026, 12, 14, 7, 0, 0, 0, time.UTC)
	saved.FailedLoginCount = 4
	saved.LockedUntil = lockedUntil
	if err := repo.UpdateLoginState(ctx, saved); err != nil {
		t.Fatal(err)
	}
	got, err = repo.FindByID(ctx, saved.ID)
	if err != nil || got.FailedLoginCount != 4 || !got.LockedUntil.Equal(lockedUntil) {
		t.Fatalf("ログイン失敗を保存していない: %+v %v", got, err)
	}
	saved.FailedLoginCount = 0
	saved.LockedUntil = time.Time{}
	if err := repo.UpdateLoginState(ctx, saved); err != nil {
		t.Fatal(err)
	}
	got, err = repo.FindByID(ctx, saved.ID)
	if err != nil || got.FailedLoginCount != 0 || !got.LockedUntil.IsZero() {
		t.Fatalf("ロックを外していない: %+v %v", got, err)
	}
	if err := repo.BumpAuthVersion(ctx, saved.ID); err != nil {
		t.Fatal(err)
	}
	got, err = repo.FindByID(ctx, saved.ID)
	if err != nil || got.AuthVersion != 2 {
		t.Fatalf("認証の版を進めていない: %+v %v", got, err)
	}
}

func TestUserUpdateCustomerStatusAndRole(t *testing.T) {
	db := openTestDB(t)
	repo := NewUserRepository(db)
	ctx := context.Background()
	saved, err := repo.Save(ctx, applicant("user@example.com"))
	if err != nil {
		t.Fatal(err)
	}
	missing := saved
	missing.ID = "missing"
	if err := repo.UpdateCustomer(ctx, missing); !errors.Is(err, port.ErrUserNotFound) {
		t.Fatalf("got %v, want %v", err, port.ErrUserNotFound)
	}
	if err := repo.UpdateStatus(ctx, missing); !errors.Is(err, port.ErrUserNotFound) {
		t.Fatalf("got %v, want %v", err, port.ErrUserNotFound)
	}
	if err := repo.UpdateRole(ctx, missing); !errors.Is(err, port.ErrUserNotFound) {
		t.Fatalf("got %v, want %v", err, port.ErrUserNotFound)
	}

	saved.CustomerID = "customer-1"
	saved.AuthVersion = 2
	if err := repo.UpdateCustomer(ctx, saved); err != nil {
		t.Fatal(err)
	}
	saved.Status = entity.StatusSuspended
	saved.AuthVersion = 3
	if err := repo.UpdateStatus(ctx, saved); err != nil {
		t.Fatal(err)
	}
	saved.Role = entity.RoleAdmin
	saved.CustomerID = ""
	saved.AuthVersion = 4
	if err := repo.UpdateRole(ctx, saved); err != nil {
		t.Fatal(err)
	}
	var statuses int64
	if err := db.Model(&agentStatusRow{}).Count(&statuses).Error; err != nil {
		t.Fatal(err)
	}
	if statuses != 0 {
		t.Fatal("管理者に稼働を作っている")
	}
	saved.Role = entity.RoleAgent
	saved.AuthVersion = 5
	if err := repo.UpdateRole(ctx, saved); err != nil {
		t.Fatal(err)
	}
	var status agentStatusRow
	if err := db.First(&status, "user_id = ?", saved.ID).Error; err != nil {
		t.Fatal(err)
	}
	if status.Status != string(entity.AgentAvailable) {
		t.Fatalf("担当者の稼働を作っていない: %+v", status)
	}
	saved.Role = entity.RoleApplicant
	saved.CustomerID = "customer-1"
	saved.AuthVersion = 6
	if err := repo.UpdateRole(ctx, saved); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&agentStatusRow{}).Count(&statuses).Error; err != nil {
		t.Fatal(err)
	}
	if statuses != 0 {
		t.Fatal("申請者に戻したあとも稼働が残っている")
	}
	got, err := repo.FindByID(ctx, saved.ID)
	if err != nil || got.Role != entity.RoleApplicant || got.CustomerID != "customer-1" || got.Status != entity.StatusSuspended || got.AuthVersion != 6 {
		t.Fatalf("更新が違う: %+v %v", got, err)
	}
}

func TestUserMarkDeletedRemovesAgentStatus(t *testing.T) {
	db := openTestDB(t)
	repo := NewUserRepository(db)
	ctx := context.Background()
	saved, err := repo.SaveAgent(ctx, agent("agent@example.com"))
	if err != nil {
		t.Fatal(err)
	}
	deleted := saved
	deleted.Email = "deleted@example.com"
	deleted.Status = entity.StatusDeleted
	deleted.AuthVersion = 4
	if err := repo.MarkDeleted(ctx, deleted); !errors.Is(err, port.ErrUserNotFound) {
		t.Fatalf("got %v, want %v", err, port.ErrUserNotFound)
	}
	saved.Status = entity.StatusSuspended
	saved.AuthVersion = 2
	if err := repo.UpdateStatus(ctx, saved); err != nil {
		t.Fatal(err)
	}
	deleted.AuthVersion = 3
	if err := repo.MarkDeleted(ctx, deleted); err != nil {
		t.Fatal(err)
	}
	got, err := repo.FindByID(ctx, saved.ID)
	if err != nil || got.Email != "deleted@example.com" || got.Status != entity.StatusDeleted || got.AuthVersion != 3 {
		t.Fatalf("削除が違う: %+v %v", got, err)
	}
	var statuses int64
	if err := db.Model(&agentStatusRow{}).Count(&statuses).Error; err != nil {
		t.Fatal(err)
	}
	if statuses != 0 {
		t.Fatal("削除した担当者の稼働が残っている")
	}
}

func TestUserLists(t *testing.T) {
	repo := NewUserRepository(openTestDB(t))
	ctx := context.Background()
	alpha := applicant("alpha@example.com")
	alpha.Name = "alpha"
	alpha.CustomerID = "customer-1"
	beta := applicant("beta@example.com")
	beta.Name = "beta"
	beta.Status = entity.StatusSuspended
	none := applicant("none@example.com")
	none.Name = "none"
	deleted := applicant("deleted@example.com")
	deleted.Name = "aaa"
	deleted.Status = entity.StatusDeleted
	deleted.CustomerID = "customer-1"
	worker := agent("agent@example.com")
	worker.Name = "worker"
	worker.CustomerID = "customer-1"
	for _, user := range []entity.User{beta, alpha, none, deleted, worker} {
		if _, err := repo.Save(ctx, user); err != nil {
			t.Fatal(err)
		}
	}
	count, err := repo.Count(ctx)
	if err != nil || count != 5 {
		t.Fatalf("人数が違う: %d %v", count, err)
	}
	listed, err := repo.List(ctx)
	if err != nil || len(listed) != 4 || listed[0].Name != "alpha" || listed[1].Name != "beta" || listed[2].Name != "none" || listed[3].Name != "worker" {
		t.Fatalf("一覧の順が違う: %+v %v", namesOf(listed), err)
	}
	applicants, err := repo.ListApplicants(ctx)
	if err != nil || len(applicants) != 1 || applicants[0].Name != "alpha" || applicants[0].CustomerID != "customer-1" || applicants[0].Role != entity.RoleApplicant {
		t.Fatalf("申請者が違う: %+v %v", applicants, err)
	}
	empty, err := repo.ListNames(ctx, nil)
	if err != nil || len(empty) != 0 {
		t.Fatalf("空の名前が違う: %+v %v", empty, err)
	}
	names, err := repo.ListNames(ctx, []string{listed[0].ID, "missing", listed[3].ID})
	if err != nil || names[listed[0].ID] != "alpha" || names[listed[3].ID] != "worker" || len(names) != 2 {
		t.Fatalf("名前が違う: %+v %v", names, err)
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

func namesOf(users []entity.User) []string {
	names := make([]string, 0, len(users))
	for _, user := range users {
		names = append(names, user.Name)
	}
	return names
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
