package controller

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/labstack/echo/v4"

	"escalator/output"
	"escalator/rule"
)

// 管理者のチケット検索を受け持つ
type AdminTicketAPI struct {
	search searchTicketsUsecase
}

func NewAdminTicketAPI(search searchTicketsUsecase) *AdminTicketAPI {
	return &AdminTicketAPI{search: search}
}

// 管理者の全件の絞り込みを受ける
// 絞り込みは URL の後ろの ?status= などの問い合わせから読む
// 成功したときは 200 と、見つかったチケットを並べた配列を返す
func (a *AdminTicketAPI) Search(c echo.Context) error {
	//緊急度は文字列で届くので、先に数字へ直す
	//空なら 0 になり、緊急度では絞り込まない
	severity, err := querySeverity(c.QueryParam("severity"))
	if err != nil {
		//1 から 4 以外、または数字でない値は、送り直しで直せるので 400
		return c.JSON(http.StatusBadRequest, messageJSON{Message: err.Error()})
	}
	tickets, err := a.search.Execute(
		c.Request().Context(),
		accessToken(c),
		//前後の空白だけ付いた値は、空と同じ扱いにする
		strings.TrimSpace(c.QueryParam("status")),
		severity,
		strings.TrimSpace(c.QueryParam("customer_id")),
		strings.TrimSpace(c.QueryParam("assignee_id")),
	)
	if err != nil {
		return writeAdminTicketError(c, err)
	}
	//件数が 0 でも null ではなく空の配列を返す
	body := make([]adminTicketJSON, 0, len(tickets))
	for _, ticket := range tickets {
		body = append(body, toAdminTicketJSON(ticket))
	}
	return c.JSON(http.StatusOK, body)
}

// 問い合わせの severity を数字にする
// 空なら 0 を返し、緊急度では絞り込まない印にする
// 1 から 4 以外は、チケットの緊急度として使えないので失敗にする
func querySeverity(raw string) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, nil
	}
	severity, err := strconv.Atoi(raw)
	if err != nil || severity < 1 || severity > 4 {
		return 0, rule.ErrInvalidSeverity
	}
	return severity, nil
}

// 管理者の一覧に出すチケット1件
// 担当がまだいなければ assignee_id と assignee_name は JSON から省く
type adminTicketJSON struct {
	ID               string    `json:"id"`
	Title            string    `json:"title"`
	Severity         int       `json:"severity"`
	Status           string    `json:"status"`
	CustomerID       string    `json:"customer_id"`
	CustomerName     string    `json:"customer_name"`
	Plan             string    `json:"plan"`
	AssigneeID       string    `json:"assignee_id,omitempty"`
	AssigneeName     string    `json:"assignee_name,omitempty"`
	PriorityScore    int       `json:"priority_score"`
	CreatedAt        time.Time `json:"created_at"`
	RemainingMinutes int       `json:"remaining_minutes"`
	Overdue          bool      `json:"overdue"`
	OverdueMinutes   int       `json:"overdue_minutes"`
}

// 検索結果のチケットを、画面が読む JSON の形に写す
// Status と Plan は内部の型なので、文字列にしてから入れる
func toAdminTicketJSON(ticket output.FoundTicket) adminTicketJSON {
	return adminTicketJSON{
		ID:               ticket.ID,
		Title:            ticket.Title,
		Severity:         ticket.Severity,
		Status:           string(ticket.Status),
		CustomerID:       ticket.CustomerID,
		CustomerName:     ticket.CustomerName,
		Plan:             string(ticket.Plan),
		AssigneeID:       ticket.AssigneeID,
		AssigneeName:     ticket.AssigneeName,
		PriorityScore:    ticket.PriorityScore,
		CreatedAt:        ticket.CreatedAt,
		RemainingMinutes: ticket.RemainingMinutes,
		Overdue:          ticket.Overdue,
		OverdueMinutes:   ticket.OverdueMinutes,
	}
}

// 管理者のチケット検索の失敗を、画面が分かる HTTP の状態に分ける
func writeAdminTicketError(c echo.Context, err error) error {
	switch {
	//ログインしていないので 401
	case errors.Is(err, rule.ErrUnauthenticated):
		return c.JSON(http.StatusUnauthorized, messageJSON{Message: err.Error()})
	//全件を見られるのは管理者だけなので 403
	case errors.Is(err, rule.ErrForbidden):
		return c.JSON(http.StatusForbidden, messageJSON{Message: err.Error()})
	//状態や緊急度の値が違う。送り直しで直せるので 400
	case errors.Is(err, rule.ErrInvalidTicketStatus), errors.Is(err, rule.ErrInvalidSeverity):
		return c.JSON(http.StatusBadRequest, messageJSON{Message: err.Error()})
	default:
		return c.JSON(http.StatusInternalServerError, messageJSON{Message: "チケットの一覧をまとめられませんでした。しばらくしてから、もう一度試してください"})
	}
}
