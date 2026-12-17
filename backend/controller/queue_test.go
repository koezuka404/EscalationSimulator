package controller

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/labstack/echo/v4"

	"escalator/entity"
	"escalator/output"
	"escalator/rule"
)

func TestQueueListReturnsTheWaitingOrder(t *testing.T) {
	queue := &waitingList{waiting: []output.WaitingTicket{{
		Rank: 1, ID: "ticket-1", Title: "障害", Severity: 2, Plan: entity.PlanPro,
		WaitMinutes: 30, PriorityScore: 2_010_299, RemainingMinutes: 30,
		CustomerName: "サンプル",
	}}}
	rec := callQueueList(t, queue, "Bearer access-agent-1-1")
	body := responseWaiting(t, rec)
	want := waitingTicketJSON{
		Rank: 1, ID: "ticket-1", Title: "障害", Severity: 2, Plan: "pro",
		WaitMinutes: 30, PriorityScore: 2_010_299, RemainingMinutes: 30,
		CustomerName: "サンプル",
	}
	if rec.Code != http.StatusOK || len(body) != 1 || body[0] != want {
		t.Fatalf("待ち順が違う: %d %+v", rec.Code, body)
	}
	if queue.listCalls != 1 || queue.token != "access-agent-1-1" || queue.ctx == nil {
		t.Fatalf("待ち順へ渡した内容が違う: %+v", queue)
	}

	queue.err = rule.ErrUnauthenticated
	rec = callQueueList(t, queue, "Bearer access-agent-1-1")
	assertCustomerStatus(t, rec, http.StatusUnauthorized, rule.ErrUnauthenticated.Error())
	queue.err = rule.ErrQueueForbidden
	rec = callQueueList(t, queue, "Bearer access-agent-1-1")
	assertCustomerStatus(t, rec, http.StatusForbidden, rule.ErrQueueForbidden.Error())
	queue.err = rule.ErrQueueUnavailable
	rec = callQueueList(t, queue, "Bearer access-agent-1-1")
	assertCustomerStatus(t, rec, http.StatusInternalServerError, "待ち順を表示できませんでした。しばらくしてから、もう一度試してください")
}

func TestQueueClaimTakesTheNextTicket(t *testing.T) {
	created := time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC)
	queue := &claimNext{ticket: entity.Ticket{
		ID: "ticket-1", CustomerID: "customer-1", CreatedBy: "user-1", Title: "障害",
		Description: "詳細", Category: entity.CategoryIncident, Severity: 2,
		Status: entity.TicketInProgress, AssigneeID: "agent-1", PriorityScore: 2_010_299, CreatedAt: created,
	}}
	rec := callQueueClaim(t, queue, "Bearer access-agent-1-1")
	body := responseTicket(t, rec)
	want := ticketJSON{
		ID: "ticket-1", CustomerID: "customer-1", CreatedBy: "user-1", Title: "障害",
		Description: "詳細", Category: "incident", Severity: 2, Status: "in_progress",
		AssigneeID: "agent-1", PriorityScore: 2_010_299, CreatedAt: created,
	}
	if rec.Code != http.StatusOK || body != want {
		t.Fatalf("引き取ったチケットが違う: %d %+v", rec.Code, body)
	}
	if queue.claimCalls != 1 || queue.token != "access-agent-1-1" || queue.ctx == nil {
		t.Fatalf("引き取りへ渡した内容が違う: %+v", queue)
	}

	queue.err = rule.ErrUnauthenticated
	rec = callQueueClaim(t, queue, "Bearer access-agent-1-1")
	assertCustomerStatus(t, rec, http.StatusUnauthorized, rule.ErrUnauthenticated.Error())
	queue.err = rule.ErrClaimAgent
	rec = callQueueClaim(t, queue, "Bearer access-agent-1-1")
	assertCustomerStatus(t, rec, http.StatusForbidden, rule.ErrClaimAgent.Error())
	for _, err := range []error{rule.ErrNotWaiting, rule.ErrAgentBusy, rule.ErrQueueEmpty} {
		queue.err = err
		rec = callQueueClaim(t, queue, "Bearer access-agent-1-1")
		assertCustomerStatus(t, rec, http.StatusConflict, err.Error())
	}
	queue.err = rule.ErrQueueUnavailable
	rec = callQueueClaim(t, queue, "Bearer access-agent-1-1")
	assertCustomerStatus(t, rec, http.StatusServiceUnavailable, rule.ErrQueueUnavailable.Error())
	queue.err = errors.New("保存先が落ちている")
	rec = callQueueClaim(t, queue, "Bearer access-agent-1-1")
	assertCustomerStatus(t, rec, http.StatusInternalServerError, "チケットを引き取れませんでした。しばらくしてから、もう一度試してください")
}

func callQueueList(t *testing.T, queue *waitingList, authorization string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/queue", nil)
	req.Header.Set("Authorization", authorization)
	rec := httptest.NewRecorder()
	if err := NewQueueAPI(queue, nil).List(echo.New().NewContext(req, rec)); err != nil {
		t.Fatal(err)
	}
	return rec
}

func callQueueClaim(t *testing.T, queue *claimNext, authorization string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/queue/claim", nil)
	req.Header.Set("Authorization", authorization)
	rec := httptest.NewRecorder()
	if err := NewQueueAPI(nil, queue).Claim(echo.New().NewContext(req, rec)); err != nil {
		t.Fatal(err)
	}
	return rec
}

func responseWaiting(t *testing.T, rec *httptest.ResponseRecorder) []waitingTicketJSON {
	t.Helper()
	var body []waitingTicketJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

func responseTicket(t *testing.T, rec *httptest.ResponseRecorder) ticketJSON {
	t.Helper()
	var body ticketJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

type waitingList struct {
	waiting   []output.WaitingTicket
	err       error
	listCalls int
	token     string
	ctx       context.Context
}

func (q *waitingList) Execute(ctx context.Context, authorization string) ([]output.WaitingTicket, error) {
	q.listCalls++
	q.ctx = ctx
	q.token = authorization
	return q.waiting, q.err
}

type claimNext struct {
	ticket     entity.Ticket
	err        error
	claimCalls int
	token      string
	ctx        context.Context
}

func (q *claimNext) Execute(ctx context.Context, authorization string) (entity.Ticket, error) {
	q.claimCalls++
	q.ctx = ctx
	q.token = authorization
	return q.ticket, q.err
}
