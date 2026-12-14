package rule

import (
	"errors"
	"strings"
	"testing"
	"time"

	"escalator/entity"
)

func TestCanViewTicket(t *testing.T) {
	own := entity.Ticket{CreatedBy: "applicant-1", AssigneeID: "agent-1", Status: entity.TicketInProgress}
	open := entity.Ticket{CreatedBy: "applicant-1", Status: entity.TicketOpen}
	cases := []struct {
		name    string
		role    entity.Role
		actorID string
		ticket  entity.Ticket
		want    error
	}{
		{name: "管理者は全部見られる", role: entity.RoleAdmin, actorID: "admin-1", ticket: own},
		{name: "申請者は自分の起票を見られる", role: entity.RoleApplicant, actorID: "applicant-1", ticket: own},
		{name: "申請者の他人の起票は見つからない", role: entity.RoleApplicant, actorID: "applicant-2", ticket: own, want: ErrTicketNotFound},
		{name: "担当者は対応待ちを見られる", role: entity.RoleAgent, actorID: "agent-2", ticket: open},
		{name: "担当者は自分の対応中を見られる", role: entity.RoleAgent, actorID: "agent-1", ticket: own},
		{name: "担当者は他人の対応中を見られない", role: entity.RoleAgent, actorID: "agent-2", ticket: own, want: ErrTicketHidden},
		{name: "役割が違うと見つからない", role: "staff", actorID: "user-1", ticket: own, want: ErrTicketNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sameError(t, CanViewTicket(tc.role, tc.actorID, tc.ticket), tc.want)
		})
	}
}

func TestCanChangeSeverity(t *testing.T) {
	inProgress := entity.Ticket{Status: entity.TicketInProgress, AssigneeID: "agent-1", Severity: 2}
	open := entity.Ticket{Status: entity.TicketOpen, Severity: 2}
	closed := entity.Ticket{Status: entity.TicketClosed, Severity: 2}
	cases := []struct {
		name   string
		role   entity.Role
		actor  string
		ticket entity.Ticket
		next   int
		want   error
	}{
		{name: "申請者は変えられない", role: entity.RoleApplicant, actor: "applicant-1", ticket: open, next: 3, want: ErrSeverityRole},
		{name: "範囲外", role: entity.RoleAdmin, actor: "admin-1", ticket: open, next: 5, want: ErrInvalidSeverity},
		{name: "完了済み", role: entity.RoleAdmin, actor: "admin-1", ticket: closed, next: 3, want: ErrSeverityClosed},
		{name: "同じ値", role: entity.RoleAdmin, actor: "admin-1", ticket: open, next: 2, want: ErrSeveritySame},
		{name: "担当者は下げられない", role: entity.RoleAgent, actor: "agent-1", ticket: inProgress, next: 1, want: ErrSeverityLower},
		{name: "管理者は下げられる", role: entity.RoleAdmin, actor: "admin-1", ticket: inProgress, next: 1},
		{name: "担当者は自分の対応中だけ上げられる", role: entity.RoleAgent, actor: "agent-1", ticket: inProgress, next: 4},
		{name: "担当者は対応待ちを上げられない", role: entity.RoleAgent, actor: "agent-1", ticket: open, next: 3, want: ErrSeverityRaise},
		{name: "担当者は他人の対応中を上げられない", role: entity.RoleAgent, actor: "agent-2", ticket: inProgress, next: 3, want: ErrSeverityRaise},
		{name: "管理者は対応待ちも上げられる", role: entity.RoleAdmin, actor: "admin-1", ticket: open, next: 4},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sameError(t, CanChangeSeverity(tc.role, tc.actor, tc.ticket, tc.next), tc.want)
		})
	}
}

func TestCanAddWorkNote(t *testing.T) {
	own := entity.Ticket{Status: entity.TicketInProgress, AssigneeID: "agent-1"}
	open := entity.Ticket{Status: entity.TicketOpen}
	closed := entity.Ticket{Status: entity.TicketClosed}
	cases := []struct {
		name   string
		role   entity.Role
		actor  string
		ticket entity.Ticket
		want   error
	}{
		{name: "管理者は対応待ちに書ける", role: entity.RoleAdmin, actor: "admin-1", ticket: open},
		{name: "管理者は完了には書けない", role: entity.RoleAdmin, actor: "admin-1", ticket: closed, want: ErrWorkNoteClosed},
		{name: "担当者は自分の対応中に書ける", role: entity.RoleAgent, actor: "agent-1", ticket: own},
		{name: "担当者は対応待ちには書けない", role: entity.RoleAgent, actor: "agent-1", ticket: open, want: ErrWorkNoteAgent},
		{name: "申請者は書けない", role: entity.RoleApplicant, actor: "applicant-1", ticket: own, want: ErrWorkNoteRole},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sameError(t, CanAddWorkNote(tc.role, tc.actor, tc.ticket), tc.want)
		})
	}
}

func TestNewTicket(t *testing.T) {
	now := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	ticket, err := NewTicket("customer-1", "applicant-1", "  件名  ", "詳細", 2, entity.CategoryQuestion, now)
	if err != nil {
		t.Fatal(err)
	}
	if ticket.Title != "件名" || ticket.Status != entity.TicketOpen || !ticket.CreatedAt.Equal(now) {
		t.Fatalf("作ったチケットが違う: %+v", ticket)
	}
	cases := []struct {
		name        string
		customerID  string
		title       string
		description string
		severity    int
		category    entity.Category
		want        error
	}{
		{name: "顧客が無い", title: "件名", description: "詳細", severity: 1, category: entity.CategoryBug, want: ErrCustomerRequired},
		{name: "件名が空", customerID: "customer-1", description: "詳細", severity: 1, category: entity.CategoryBug, want: ErrInvalidTitle},
		{name: "件名が200文字を超える", customerID: "customer-1", title: strings.Repeat("あ", 201), description: "詳細", severity: 1, category: entity.CategoryBug, want: ErrInvalidTitle},
		{name: "詳細が空", customerID: "customer-1", title: "件名", severity: 1, category: entity.CategoryBug, want: ErrInvalidDescription},
		{name: "緊急度が範囲外", customerID: "customer-1", title: "件名", description: "詳細", severity: 0, category: entity.CategoryBug, want: ErrInvalidSeverity},
		{name: "種類が違う", customerID: "customer-1", title: "件名", description: "詳細", severity: 1, category: "internal", want: ErrInvalidCategory},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewTicket(tc.customerID, "applicant-1", tc.title, tc.description, tc.severity, tc.category, now)
			sameError(t, err, tc.want)
		})
	}
}

func TestTicketTextLimits(t *testing.T) {
	reason, err := SeverityReason("  理由  ")
	if err != nil || reason != "理由" {
		t.Fatalf("理由を整えられなかった: %q %v", reason, err)
	}
	sameError(t, func() error { _, err := SeverityReason(strings.Repeat("あ", 501)); return err }(), ErrInvalidSeverityReason)
	note, err := WorkNoteText("  メモ  ")
	if err != nil || note != "メモ" {
		t.Fatalf("メモを整えられなかった: %q %v", note, err)
	}
	sameError(t, func() error { _, err := WorkNoteText(" "); return err }(), ErrInvalidWorkNote)
	comment, err := CloseCommentText("  完了  ")
	if err != nil || comment != "完了" {
		t.Fatalf("完了コメントを整えられなかった: %q %v", comment, err)
	}
	sameError(t, func() error { _, err := CloseCommentText(strings.Repeat("あ", 2001)); return err }(), ErrInvalidCloseComment)
	status, err := ParseTicketStatus(string(entity.TicketInProgress))
	if err != nil || status != entity.TicketInProgress {
		t.Fatalf("状態を読めなかった: %q %v", status, err)
	}
	sameError(t, func() error { _, err := ParseTicketStatus("done"); return err }(), ErrInvalidTicketStatus)
}

func sameError(t *testing.T, got, want error) {
	t.Helper()
	if want == nil {
		if got != nil {
			t.Fatalf("失敗した: %v", got)
		}
		return
	}
	if !errors.Is(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
