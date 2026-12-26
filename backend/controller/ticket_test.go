package controller

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v4"

	"escalator/entity"
	"escalator/output"
	"escalator/rule"
)

func TestTicketListMineReturnsMyTickets(t *testing.T) {
	created := time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC)
	mine := &myTickets{tickets: []output.MyTicket{{
		ID: "ticket-1", Title: "障害", Severity: 2, Status: entity.TicketInProgress,
		CreatedAt: created, RemainingMinutes: 30, Overdue: true, OverdueMinutes: 5,
		AssigneeName: "担当者",
	}}}
	rec := callTicketListMine(t, mine, "Bearer access-applicant-1-1")
	body := responseMyTickets(t, rec)
	want := myTicketJSON{
		ID: "ticket-1", Title: "障害", Severity: 2, Status: "in_progress",
		CreatedAt: created, RemainingMinutes: 30, Overdue: true, OverdueMinutes: 5,
		AssigneeName: "担当者",
	}
	if rec.Code != http.StatusOK || len(body) != 1 || body[0] != want {
		t.Fatalf("自分の一覧が違う: %d %+v", rec.Code, body)
	}
	if mine.calls != 1 || mine.token != "access-applicant-1-1" || mine.ctx == nil {
		t.Fatalf("自分の一覧へ渡した内容が違う: %+v", mine)
	}

	mine.err = rule.ErrUnauthenticated
	rec = callTicketListMine(t, mine, "Bearer access-applicant-1-1")
	assertCustomerStatus(t, rec, http.StatusUnauthorized, rule.ErrUnauthenticated.Error())
	mine.err = rule.ErrMyTicketsForbidden
	rec = callTicketListMine(t, mine, "Bearer access-applicant-1-1")
	assertCustomerStatus(t, rec, http.StatusForbidden, rule.ErrMyTicketsForbidden.Error())
	mine.err = rule.ErrTicketNotFound
	rec = callTicketListMine(t, mine, "Bearer access-applicant-1-1")
	assertCustomerStatus(t, rec, http.StatusInternalServerError, "チケットの一覧を返せませんでした。しばらくしてから、もう一度試してください")
	mine.err = errors.New("保存先が落ちている")
	rec = callTicketListMine(t, mine, "Bearer access-applicant-1-1")
	assertCustomerStatus(t, rec, http.StatusInternalServerError, "チケットの一覧を返せませんでした。しばらくしてから、もう一度試してください")
}

func TestTicketShowReturnsTheDetail(t *testing.T) {
	created := time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC)
	claimed := created.Add(30 * time.Minute)
	closed := created.Add(time.Hour)
	noted := created.Add(time.Minute)
	changed := created.Add(2 * time.Minute)
	show := &ticketDetail{detail: output.TicketDetail{
		Ticket: entity.Ticket{
			ID: "ticket-1", CustomerID: "customer-1", Title: "障害", Description: "詳細",
			Severity: 2, Category: entity.CategoryIncident, Status: entity.TicketClosed,
			AssigneeID: "agent-1", PriorityScore: 2_010_299, CreatedAt: created,
			ClaimedAt: claimed, ClosedAt: closed, CloseComment: "直した",
		},
		CustomerName: "サンプル",
		Plan:         entity.PlanPro,
		AssigneeName: "担当者",
		WorkNotes: []output.WorkNote{{
			ID: "note-1", Body: "確認した", AuthorName: "担当者", CreatedAt: noted,
		}},
		SeverityChanges: []output.SeverityChange{{
			FromSeverity: 3, ToSeverity: 2, Reason: "広がった", ChangedByName: "担当者", CreatedAt: changed,
		}},
	}}
	rec := callTicketShow(t, show, "Bearer access-agent-1-1", "ticket-1")
	body := responseTicketDetail(t, rec)
	want := ticketDetailJSON{
		ID: "ticket-1", Title: "障害", Description: "詳細", Severity: 2, Category: "incident",
		CustomerID: "customer-1", CustomerName: "サンプル", Plan: "pro", Status: "closed",
		AssigneeID: "agent-1", AssigneeName: "担当者", PriorityScore: 2_010_299, CreatedAt: created,
		ClaimedAt: &claimed, ClosedAt: &closed, CloseComment: "直した",
		WorkNotes: []workNoteJSON{{
			ID: "note-1", Body: "確認した", AuthorName: "担当者", CreatedAt: noted,
		}},
		SeverityChanges: []severityChangeJSON{{
			FromSeverity: 3, ToSeverity: 2, Reason: "広がった", ChangedByName: "担当者", CreatedAt: changed,
		}},
	}
	if rec.Code != http.StatusOK || !reflect.DeepEqual(body, want) {
		t.Fatalf("チケットの詳細が違う: %d %+v", rec.Code, body)
	}
	if show.calls != 1 || show.token != "access-agent-1-1" || show.ticketID != "ticket-1" || show.ctx == nil {
		t.Fatalf("詳細へ渡した内容が違う: %+v", show)
	}

	show.err = rule.ErrUnauthenticated
	rec = callTicketShow(t, show, "Bearer access-agent-1-1", "ticket-1")
	assertCustomerStatus(t, rec, http.StatusUnauthorized, rule.ErrUnauthenticated.Error())
	show.err = rule.ErrTicketHidden
	rec = callTicketShow(t, show, "Bearer access-agent-1-1", "missing")
	assertCustomerStatus(t, rec, http.StatusForbidden, rule.ErrTicketHidden.Error())
	if show.ticketID != "missing" {
		t.Fatalf("見つからないときの番号が違う: %s", show.ticketID)
	}
	show.err = rule.ErrTicketNotFound
	rec = callTicketShow(t, show, "Bearer access-agent-1-1", "ticket-1")
	assertCustomerStatus(t, rec, http.StatusNotFound, rule.ErrTicketNotFound.Error())
	show.err = errors.New("保存先が落ちている")
	rec = callTicketShow(t, show, "Bearer access-agent-1-1", "ticket-1")
	assertCustomerStatus(t, rec, http.StatusInternalServerError, "チケットの詳細を返せませんでした。しばらくしてから、もう一度試してください")
}

func TestTicketCreateSavesATicket(t *testing.T) {
	created := time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC)
	create := &ticketCreate{ticket: entity.Ticket{
		ID: "ticket-1", CustomerID: "customer-1", CreatedBy: "user-1", Title: "障害",
		Description: "詳細", Category: entity.CategoryIncident, Severity: 2,
		Status: entity.TicketOpen, PriorityScore: 2_010_299, CreatedAt: created,
	}}
	rec := callTicketCreate(t, create, ticketBody)
	body := responseTicket(t, rec)
	want := ticketJSON{
		ID: "ticket-1", CustomerID: "customer-1", CreatedBy: "user-1", Title: "障害",
		Description: "詳細", Category: "incident", Severity: 2, Status: "open",
		PriorityScore: 2_010_299, CreatedAt: created,
	}
	if rec.Code != http.StatusCreated || body != want {
		t.Fatalf("起票したチケットが違う: %d %+v", rec.Code, body)
	}
	if create.calls != 1 || create.token != "access-applicant-1-1" || create.title != "障害" || create.description != "詳細" || create.category != "incident" || create.severity != 2 || create.ctx == nil {
		t.Fatalf("起票へ渡した内容が違う: %+v", create)
	}

	rec = callTicketCreate(t, create, "{")
	if rec.Code != http.StatusBadRequest || responseMessage(t, rec) != "送られた内容を読み取れませんでした。件名、詳細、種類、緊急度を入力してください" || create.calls != 1 {
		t.Fatalf("壊れた起票を受けている: %d %s calls=%d", rec.Code, rec.Body.String(), create.calls)
	}

	create.err = rule.ErrUnauthenticated
	rec = callTicketCreate(t, create, ticketBody)
	assertCustomerStatus(t, rec, http.StatusUnauthorized, rule.ErrUnauthenticated.Error())
	create.err = rule.ErrTicketApplicant
	rec = callTicketCreate(t, create, ticketBody)
	assertCustomerStatus(t, rec, http.StatusForbidden, rule.ErrTicketApplicant.Error())
	create.err = rule.ErrCustomerRequired
	rec = callTicketCreate(t, create, ticketBody)
	assertCustomerStatus(t, rec, http.StatusConflict, rule.ErrCustomerRequired.Error())
	create.err = rule.ErrCustomerNotFound
	rec = callTicketCreate(t, create, ticketBody)
	assertCustomerStatus(t, rec, http.StatusNotFound, rule.ErrCustomerNotFound.Error())
	for _, err := range []error{rule.ErrInvalidTitle, rule.ErrInvalidDescription, rule.ErrInvalidCategory, rule.ErrInvalidSeverity} {
		create.err = err
		rec = callTicketCreate(t, create, ticketBody)
		assertCustomerStatus(t, rec, http.StatusBadRequest, err.Error())
	}
	create.err = errors.New("保存先が落ちている")
	rec = callTicketCreate(t, create, ticketBody)
	assertCustomerStatus(t, rec, http.StatusInternalServerError, "チケットを起票できませんでした。しばらくしてから、もう一度試してください")
}

const ticketBody = `{"title":"障害","description":"詳細","category":"incident","severity":2}`

func callTicketListMine(t *testing.T, mine *myTickets, authorization string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/tickets/mine", nil)
	req.Header.Set("Authorization", authorization)
	rec := httptest.NewRecorder()
	api := NewTicketAPI(nil, nil, nil, nil, mine, nil, nil)
	if err := api.ListMine(echo.New().NewContext(req, rec)); err != nil {
		t.Fatal(err)
	}
	return rec
}

func callTicketShow(t *testing.T, show *ticketDetail, authorization, id string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/tickets/"+id, nil)
	req.Header.Set("Authorization", authorization)
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.SetParamNames("id")
	c.SetParamValues(id)
	api := NewTicketAPI(nil, nil, nil, nil, nil, show, nil)
	if err := api.Show(c); err != nil {
		t.Fatal(err)
	}
	return rec
}

func responseMyTickets(t *testing.T, rec *httptest.ResponseRecorder) []myTicketJSON {
	t.Helper()
	var body []myTicketJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

func responseTicketDetail(t *testing.T, rec *httptest.ResponseRecorder) ticketDetailJSON {
	t.Helper()
	var body ticketDetailJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

type myTickets struct {
	tickets []output.MyTicket
	err     error
	calls   int
	token   string
	ctx     context.Context
}

func (m *myTickets) Execute(ctx context.Context, authorization string) ([]output.MyTicket, error) {
	m.calls++
	m.ctx = ctx
	m.token = authorization
	return m.tickets, m.err
}

type ticketDetail struct {
	detail   output.TicketDetail
	err      error
	calls    int
	token    string
	ticketID string
	ctx      context.Context
}

func (s *ticketDetail) Execute(ctx context.Context, authorization, ticketID string) (output.TicketDetail, error) {
	s.calls++
	s.ctx = ctx
	s.token = authorization
	s.ticketID = ticketID
	return s.detail, s.err
}

func callTicketCreate(t *testing.T, create *ticketCreate, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/tickets", strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	req.Header.Set("Authorization", "Bearer access-applicant-1-1")
	rec := httptest.NewRecorder()
	api := NewTicketAPI(create, nil, nil, nil, nil, nil, nil)
	if err := api.Create(echo.New().NewContext(req, rec)); err != nil {
		t.Fatal(err)
	}
	return rec
}

type ticketCreate struct {
	ticket      entity.Ticket
	err         error
	calls       int
	token       string
	title       string
	description string
	category    string
	severity    int
	ctx         context.Context
}

func (c *ticketCreate) Execute(ctx context.Context, authorization, title, description, category string, severity int) (entity.Ticket, error) {
	c.calls++
	c.ctx = ctx
	c.token = authorization
	c.title = title
	c.description = description
	c.category = category
	c.severity = severity
	return c.ticket, c.err
}
