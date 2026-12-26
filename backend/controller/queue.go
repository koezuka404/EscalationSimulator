package controller

import (
	"errors"
	"net/http"

	"github.com/labstack/echo/v4"

	"escalator/output"
	"escalator/rule"
)

// 待ち順の一覧と、次の1件の引き取りを受け持つ
type QueueAPI struct {
	list  listWaitingUsecase
	claim claimTicketUsecase
}

func NewQueueAPI(list listWaitingUsecase, claim claimTicketUsecase) *QueueAPI {
	return &QueueAPI{list: list, claim: claim}
}

// 待ち順の一覧を返す
// 成功したときは 200 と、待ちのチケットを並べた配列を返す
func (a *QueueAPI) List(c echo.Context) error {
	waiting, err := a.list.Execute(c.Request().Context(), accessToken(c))
	if err != nil {
		return writeQueueError(c, err)
	}
	//件数が 0 でも null ではなく空の配列を返す
	body := make([]waitingTicketJSON, 0, len(waiting))
	for _, ticket := range waiting {
		body = append(body, toWaitingTicketJSON(ticket))
	}
	return c.JSON(http.StatusOK, body)
}

// 次の1件の引き取りを受ける
// 本文は使わず、ログインしている担当者に待ちの先頭を渡す
// 成功したときは 200 と、引き取ったチケットを返す
func (a *QueueAPI) Claim(c echo.Context) error {
	ticket, err := a.claim.Execute(c.Request().Context(), accessToken(c))
	if err != nil {
		return writeClaimError(c, err)
	}
	return c.JSON(http.StatusOK, toTicketJSON(ticket))
}

// 待ち順の画面に出すチケット1件
// rank は待ちの何番目か、wait_minutes は待っている分数
type waitingTicketJSON struct {
	Rank             int    `json:"rank"`
	ID               string `json:"id"`
	Title            string `json:"title"`
	Severity         int    `json:"severity"`
	Plan             string `json:"plan"`
	WaitMinutes      int    `json:"wait_minutes"`
	PriorityScore    int    `json:"priority_score"`
	RemainingMinutes int    `json:"remaining_minutes"`
	Overdue          bool   `json:"overdue"`
	OverdueMinutes   int    `json:"overdue_minutes"`
	CustomerName     string `json:"customer_name"`
}

// 待ちのチケットを、画面が読む JSON の形に写す
// Plan は内部の型なので、文字列にしてから入れる
func toWaitingTicketJSON(ticket output.WaitingTicket) waitingTicketJSON {
	return waitingTicketJSON{
		Rank:             ticket.Rank,
		ID:               ticket.ID,
		Title:            ticket.Title,
		Severity:         ticket.Severity,
		Plan:             string(ticket.Plan),
		WaitMinutes:      ticket.WaitMinutes,
		PriorityScore:    ticket.PriorityScore,
		RemainingMinutes: ticket.RemainingMinutes,
		Overdue:          ticket.Overdue,
		OverdueMinutes:   ticket.OverdueMinutes,
		CustomerName:     ticket.CustomerName,
	}
}

// 待ち順一覧の失敗を、画面が分かる HTTP の状態に分ける
func writeQueueError(c echo.Context, err error) error {
	switch {
	//ログインしていないので 401
	case errors.Is(err, rule.ErrUnauthenticated):
		return c.JSON(http.StatusUnauthorized, messageJSON{Message: err.Error()})
	//待ち順を見られるのは担当者と管理者だけなので 403
	case errors.Is(err, rule.ErrQueueForbidden):
		return c.JSON(http.StatusForbidden, messageJSON{Message: err.Error()})
	default:
		return c.JSON(http.StatusInternalServerError, messageJSON{Message: "待ち順を表示できませんでした。しばらくしてから、もう一度試してください"})
	}
}

// 引き取りの失敗を、画面が分かる HTTP の状態に分ける
func writeClaimError(c echo.Context, err error) error {
	switch {
	//ログインしていないので 401
	case errors.Is(err, rule.ErrUnauthenticated):
		return c.JSON(http.StatusUnauthorized, messageJSON{Message: err.Error()})
	//引き取れるのは担当者だけなので 403
	case errors.Is(err, rule.ErrClaimAgent):
		return c.JSON(http.StatusForbidden, messageJSON{Message: err.Error()})
	//待ちが無い、すでに対応中、待ち順が空、は今の状態とぶつかるので 409
	case errors.Is(err, rule.ErrNotWaiting),
		errors.Is(err, rule.ErrAgentBusy),
		errors.Is(err, rule.ErrQueueEmpty):
		return c.JSON(http.StatusConflict, messageJSON{Message: err.Error()})
	//待ち順の保存先が使えない。今は処理できないので 503
	case errors.Is(err, rule.ErrQueueUnavailable):
		return c.JSON(http.StatusServiceUnavailable, messageJSON{Message: err.Error()})
	default:
		return c.JSON(http.StatusInternalServerError, messageJSON{Message: "チケットを引き取れませんでした。しばらくしてから、もう一度試してください"})
	}
}
