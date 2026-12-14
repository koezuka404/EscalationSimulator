package rule

import (
	"strings"
	"testing"
	"time"

	"escalator/entity"
)

func TestNewApplicant(t *testing.T) {
	user, err := NewApplicant("  申請者  ", "  User@Example.com  ", "abcde123")
	if err != nil {
		t.Fatal(err)
	}
	if user.Name != "申請者" || user.Email != "user@example.com" || user.Role != entity.RoleApplicant || user.CustomerID != "" || user.AuthVersion != 1 || user.Status != entity.StatusActive {
		t.Fatalf("申請者が違う: %+v", user)
	}
	cases := []struct {
		name     string
		userName string
		email    string
		password string
		want     error
	}{
		{name: "名前が空", email: "a@example.com", password: "abcde123", want: ErrInvalidUserName},
		{name: "名前が50文字を超える", userName: strings.Repeat("あ", 51), email: "a@example.com", password: "abcde123", want: ErrInvalidUserName},
		{name: "メールの形が違う", userName: "申請者", email: "not-an-email", password: "abcde123", want: ErrInvalidEmail},
		{name: "パスワードが短い", userName: "申請者", email: "a@example.com", password: "abcde12", want: ErrInvalidPassword},
		{name: "パスワードが長い", userName: "申請者", email: "a@example.com", password: "abcde12345678901", want: ErrInvalidPassword},
		{name: "英字が無い", userName: "申請者", email: "a@example.com", password: "12345678", want: ErrInvalidPassword},
		{name: "数字が無い", userName: "申請者", email: "a@example.com", password: "abcdefgh", want: ErrInvalidPassword},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewApplicant(tc.userName, tc.email, tc.password)
			sameError(t, err, tc.want)
		})
	}
	if _, err := NewAgent("担当者", "agent@example.com", "abcde123"); err != nil {
		t.Fatal(err)
	}
	if _, err := NewAdmin("管理者", "admin@example.com", "abcde123"); err != nil {
		t.Fatal(err)
	}
}

func TestLocked(t *testing.T) {
	now := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	if Locked(entity.User{}, now) {
		t.Fatal("停止時刻が無いのに止まっている")
	}
	if !Locked(entity.User{LockedUntil: now.Add(time.Second)}, now) {
		t.Fatal("停止時刻の前なのに通っている")
	}
	if Locked(entity.User{LockedUntil: now}, now) {
		t.Fatal("停止時刻ちょうどは、もう止めない")
	}
}

func TestLinkCustomer(t *testing.T) {
	applicant := entity.User{Role: entity.RoleApplicant, AuthVersion: 1}
	_, err := LinkCustomer(entity.User{Role: entity.RoleAgent}, "customer-1")
	sameError(t, err, ErrNotApplicant)
	_, err = LinkCustomer(applicant, " ")
	sameError(t, err, ErrCustomerLink)
	same, err := LinkCustomer(entity.User{Role: entity.RoleApplicant, CustomerID: "customer-1", AuthVersion: 1}, "customer-1")
	if err != nil || same.AuthVersion != 1 {
		t.Fatalf("同じ顧客で版が変わった: %+v %v", same, err)
	}
	linked, err := LinkCustomer(applicant, "customer-1")
	if err != nil || linked.CustomerID != "customer-1" || linked.AuthVersion != 2 {
		t.Fatalf("結びつけが違う: %+v %v", linked, err)
	}
}

func TestSuspendResumeDelete(t *testing.T) {
	active := entity.User{ID: "user-1", Status: entity.StatusActive, AuthVersion: 1, Email: "a@example.com"}
	suspended, err := Suspend(active)
	if err != nil || suspended.Status != entity.StatusSuspended || suspended.AuthVersion != 2 {
		t.Fatalf("停止が違う: %+v %v", suspended, err)
	}
	sameError(t, func() error { _, err := Suspend(suspended); return err }(), ErrAlreadySuspended)
	sameError(t, func() error { _, err := Suspend(entity.User{Status: entity.StatusDeleted}); return err }(), ErrUserNotFound)

	resumed, err := Resume(suspended)
	if err != nil || resumed.Status != entity.StatusActive || resumed.AuthVersion != 3 {
		t.Fatalf("再開が違う: %+v %v", resumed, err)
	}
	sameError(t, func() error { _, err := Resume(resumed); return err }(), ErrAlreadyActive)
	sameError(t, func() error { _, err := Resume(entity.User{Status: entity.StatusDeleted}); return err }(), ErrUserNotFound)
	sameError(t, func() error { _, err := Resume(entity.User{Status: "invited"}); return err }(), ErrUserNotFound)

	sameError(t, func() error { _, err := Delete(active); return err }(), ErrDeleteOnlySuspended)
	sameError(t, func() error { _, err := Delete(entity.User{ID: "user-1", Status: entity.StatusDeleted}); return err }(), ErrUserNotFound)
	deleted, err := Delete(suspended)
	if err != nil || deleted.Status != entity.StatusDeleted || deleted.Email != "deleted.user-1@deleted.invalid" || deleted.AuthVersion != 3 {
		t.Fatalf("削除が違う: %+v %v", deleted, err)
	}
}

func TestChangeRole(t *testing.T) {
	agent := entity.User{Role: entity.RoleAgent, Status: entity.StatusActive, CustomerID: "old", AuthVersion: 1}
	sameError(t, func() error {
		_, err := ChangeRole(entity.User{Status: entity.StatusDeleted}, entity.RoleAgent, "")
		return err
	}(), ErrUserNotFound)
	sameError(t, func() error { _, err := ChangeRole(agent, "staff", ""); return err }(), ErrInvalidRole)
	sameError(t, func() error { _, err := ChangeRole(agent, entity.RoleAgent, ""); return err }(), ErrRoleSame)
	sameError(t, func() error { _, err := ChangeRole(agent, entity.RoleApplicant, " "); return err }(), ErrApplicantNeedsCustomer)
	applicant, err := ChangeRole(agent, entity.RoleApplicant, "customer-1")
	if err != nil || applicant.Role != entity.RoleApplicant || applicant.CustomerID != "customer-1" || applicant.AuthVersion != 2 {
		t.Fatalf("申請者への変更が違う: %+v %v", applicant, err)
	}
	staff, err := ChangeRole(applicant, entity.RoleAdmin, "customer-1")
	if err != nil || staff.Role != entity.RoleAdmin || staff.CustomerID != "" || staff.AuthVersion != 3 {
		t.Fatalf("管理者への変更が違う: %+v %v", staff, err)
	}
}
