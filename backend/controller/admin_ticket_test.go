package controller

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/labstack/echo/v4"

	"escalator/entity"
	"escalator/output"
	"escalator/rule"
)

func TestAdminTicketSearchFiltersTheTickets(t *testing.T) {
	created := time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC)
	search := &ticketSearch{tickets: []output.FoundTicket{{
		ID: "ticket-1", Title: "障害", Severity: 2, Status: entity.TicketInProgress,
		CustomerID: "customer-1", CustomerName: "サンプル", Plan: entity.PlanPro,
		AssigneeID: "agent-1", AssigneeName: "担当者", PriorityScore: 2_010_299,
		CreatedAt: created, RemainingMinutes: 30, Overdue: true, OverdueMinutes: 5,
	}}}
	rec := callAdminSearch(t, search, url.Values{
		"status": {" in_progress "}, "severity": {" 2 "},
		"customer_id": {" customer-1 "}, "assignee_id": {" agent-1 "},
	})
	body := responseAdminTickets(t, rec)
	want := adminTicketJSON{
		ID: "ticket-1", Title: "障害", Severity: 2, Status: "in_progress",
		CustomerID: "customer-1", CustomerName: "サンプル", Plan: "pro",
		AssigneeID: "agent-1", AssigneeName: "担当者", PriorityScore: 2_010_299,
		CreatedAt: created, RemainingMinutes: 30, Overdue: true, OverdueMinutes: 5,
	}
	if rec.Code != http.StatusOK || len(body) != 1 || body[0] != want {
		t.Fatalf("絞り込み結果が違う: %d %+v", rec.Code, body)
	}
	if search.calls != 1 || search.token != "access-admin-1-1" || search.status != "in_progress" || search.severity != 2 || search.customerID != "customer-1" || search.assigneeID != "agent-1" || search.ctx == nil {
		t.Fatalf("検索へ渡した内容が違う: %+v", search)
	}

	rec = callAdminSearch(t, search, url.Values{"severity": {" "}})
	if rec.Code != http.StatusOK || search.calls != 2 || search.severity != 0 || search.status != "" || search.customerID != "" || search.assigneeID != "" {
		t.Fatalf("空の緊急度を渡せていない: %d severity=%d calls=%d", rec.Code, search.severity, search.calls)
	}

	for _, raw := range []string{"abc", "0", "5"} {
		rec = callAdminSearch(t, search, url.Values{"severity": {raw}})
		assertCustomerStatus(t, rec, http.StatusBadRequest, rule.ErrInvalidSeverity.Error())
		if search.calls != 2 {
			t.Fatalf("不正な緊急度で検索している: %s calls=%d", raw, search.calls)
		}
	}

	search.err = rule.ErrUnauthenticated
	rec = callAdminSearch(t, search, url.Values{"severity": {"2"}})
	assertCustomerStatus(t, rec, http.StatusUnauthorized, rule.ErrUnauthenticated.Error())
	search.err = rule.ErrForbidden
	rec = callAdminSearch(t, search, url.Values{"severity": {"2"}})
	assertCustomerStatus(t, rec, http.StatusForbidden, rule.ErrForbidden.Error())
	search.err = rule.ErrInvalidTicketStatus
	rec = callAdminSearch(t, search, url.Values{"status": {"later"}})
	assertCustomerStatus(t, rec, http.StatusBadRequest, rule.ErrInvalidTicketStatus.Error())
	search.err = rule.ErrInvalidSeverity
	rec = callAdminSearch(t, search, url.Values{"severity": {"2"}})
	assertCustomerStatus(t, rec, http.StatusBadRequest, rule.ErrInvalidSeverity.Error())
	search.err = errors.New("保存先が落ちている")
	rec = callAdminSearch(t, search, url.Values{"severity": {"2"}})
	assertCustomerStatus(t, rec, http.StatusInternalServerError, "チケットの一覧をまとめられませんでした。しばらくしてから、もう一度試してください")
}

func callAdminSearch(t *testing.T, search *ticketSearch, query url.Values) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/admin/tickets?"+query.Encode(), nil)
	req.Header.Set("Authorization", "Bearer access-admin-1-1")
	rec := httptest.NewRecorder()
	if err := NewAdminTicketAPI(search).Search(echo.New().NewContext(req, rec)); err != nil {
		t.Fatal(err)
	}
	return rec
}

func responseAdminTickets(t *testing.T, rec *httptest.ResponseRecorder) []adminTicketJSON {
	t.Helper()
	var body []adminTicketJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

type ticketSearch struct {
	tickets    []output.FoundTicket
	err        error
	calls      int
	token      string
	status     string
	severity   int
	customerID string
	assigneeID string
	ctx        context.Context
}

func (s *ticketSearch) Execute(ctx context.Context, authorization, status string, severity int, customerID, assigneeID string) ([]output.FoundTicket, error) {
	s.calls++
	s.ctx = ctx
	s.token = authorization
	s.status = status
	s.severity = severity
	s.customerID = customerID
	s.assigneeID = assigneeID
	return s.tickets, s.err
}
