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

func TestTicketCloseFinishesTheTicket(t *testing.T) {
	created := time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC)
	closed := created.Add(time.Hour)
	close := &ticketClose{ticket: sampleTicket(entity.TicketClosed, created, created, closed, "直した")}
	rec := callTicketClose(t, close, "ticket-1", `{"comment":"直した"}`)
	if rec.Code != http.StatusOK || !reflect.DeepEqual(responseTicket(t, rec), closedTicketJSON(created, closed)) {
		t.Fatalf("完了したチケットが違う: %d %s", rec.Code, rec.Body.String())
	}
	if close.calls != 1 || close.token != "access-agent-1-1" || close.ticketID != "ticket-1" || close.comment != "直した" || close.ctx == nil {
		t.Fatalf("完了へ渡した内容が違う: %+v", close)
	}

	rec = callTicketClose(t, close, "ticket-1", "{")
	if rec.Code != http.StatusBadRequest || responseMessage(t, rec) != "送られた内容を読み取れませんでした。終了コメントを入力してください" || close.calls != 1 {
		t.Fatalf("壊れた完了を受けている: %d %s calls=%d", rec.Code, rec.Body.String(), close.calls)
	}

	assertTicketErrors(t, func(err error) *httptest.ResponseRecorder {
		close.err = err
		return callTicketClose(t, close, "ticket-1", `{"comment":"直した"}`)
	}, []error{rule.ErrCloseForbidden}, []error{rule.ErrTicketNotFound}, []error{rule.ErrInvalidCloseComment}, []error{rule.ErrNotInProgress}, "チケットを完了できませんでした。しばらくしてから、もう一度試してください")
}

func TestTicketEscalateChangesTheSeverity(t *testing.T) {
	created := time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC)
	severity := &ticketSeverity{ticket: sampleTicket(entity.TicketInProgress, created, created, time.Time{}, "")}
	severity.ticket.Severity = 3
	rec := callTicketEscalate(t, severity, "ticket-1", `{"severity":3,"reason":"広がった"}`)
	want := openTicketJSON(created, created)
	want.Severity = 3
	want.Status = "in_progress"
	if rec.Code != http.StatusOK || !reflect.DeepEqual(responseTicket(t, rec), want) {
		t.Fatalf("緊急度を変えたチケットが違う: %d %s", rec.Code, rec.Body.String())
	}
	if severity.calls != 1 || severity.token != "access-agent-1-1" || severity.ticketID != "ticket-1" || severity.reason != "広がった" || severity.severity != 3 || severity.ctx == nil {
		t.Fatalf("緊急度へ渡した内容が違う: %+v", severity)
	}

	rec = callTicketEscalate(t, severity, "ticket-1", "{")
	if rec.Code != http.StatusBadRequest || responseMessage(t, rec) != "送られた内容を読み取れませんでした。緊急度と理由を入力してください" || severity.calls != 1 {
		t.Fatalf("壊れた緊急度を受けている: %d %s calls=%d", rec.Code, rec.Body.String(), severity.calls)
	}

	assertTicketErrors(t, func(err error) *httptest.ResponseRecorder {
		severity.err = err
		return callTicketEscalate(t, severity, "ticket-1", `{"severity":3,"reason":"広がった"}`)
	}, []error{rule.ErrSeverityRole, rule.ErrSeverityLower, rule.ErrSeverityRaise}, []error{rule.ErrTicketNotFound, rule.ErrCustomerNotFound}, []error{rule.ErrInvalidSeverity, rule.ErrInvalidSeverityReason, rule.ErrSeveritySame}, []error{rule.ErrSeverityClosed}, "緊急度を変更できませんでした。しばらくしてから、もう一度試してください")
}

func TestTicketReleaseReturnsTheTicket(t *testing.T) {
	created := time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC)
	release := &ticketRelease{ticket: sampleTicket(entity.TicketOpen, created, time.Time{}, time.Time{}, "")}
	rec := callTicketRelease(t, release, "ticket-1")
	want := openTicketJSON(created, time.Time{})
	if rec.Code != http.StatusOK || !reflect.DeepEqual(responseTicket(t, rec), want) {
		t.Fatalf("待ちに戻したチケットが違う: %d %s", rec.Code, rec.Body.String())
	}
	if release.calls != 1 || release.token != "access-agent-1-1" || release.ticketID != "ticket-1" || release.ctx == nil {
		t.Fatalf("戻すへ渡した内容が違う: %+v", release)
	}

	rec = callTicketCommand(t, http.MethodPost, "/api/tickets/ticket-1/release", "ticket-1", "{", func(c echo.Context) error {
		return NewTicketAPI(nil, nil, nil, release, nil, nil, nil).Release(c)
	})
	if rec.Code != http.StatusOK || release.calls != 2 {
		t.Fatalf("戻すが本文を読んでいる: %d calls=%d", rec.Code, release.calls)
	}

	assertTicketErrors(t, func(err error) *httptest.ResponseRecorder {
		release.err = err
		return callTicketRelease(t, release, "ticket-1")
	}, []error{rule.ErrReleaseForbidden}, []error{rule.ErrTicketNotFound, rule.ErrCustomerNotFound}, nil, []error{rule.ErrNotInProgress}, "チケットを待ちに戻せませんでした。しばらくしてから、もう一度試してください")
}

func TestTicketAddNoteSavesANote(t *testing.T) {
	noted := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
	note := &ticketNote{note: output.SavedWorkNote{
		ID: "note-1", TicketID: "ticket-1", Body: "確認した", AuthorName: "担当者", CreatedAt: noted,
	}}
	rec := callTicketNote(t, note, "ticket-1", `{"body":"確認した"}`)
	body := responseWorkNote(t, rec)
	want := savedWorkNoteJSON{
		ID: "note-1", TicketID: "ticket-1", Body: "確認した", AuthorName: "担当者", CreatedAt: noted,
	}
	if rec.Code != http.StatusCreated || body != want {
		t.Fatalf("対応メモが違う: %d %+v", rec.Code, body)
	}
	if note.calls != 1 || note.token != "access-agent-1-1" || note.ticketID != "ticket-1" || note.body != "確認した" || note.ctx == nil {
		t.Fatalf("対応メモへ渡した内容が違う: %+v", note)
	}

	rec = callTicketNote(t, note, "ticket-1", "{")
	if rec.Code != http.StatusBadRequest || responseMessage(t, rec) != "送られた内容を読み取れませんでした。対応メモを入力してください" || note.calls != 1 {
		t.Fatalf("壊れた対応メモを受けている: %d %s calls=%d", rec.Code, rec.Body.String(), note.calls)
	}

	assertTicketErrors(t, func(err error) *httptest.ResponseRecorder {
		note.err = err
		return callTicketNote(t, note, "ticket-1", `{"body":"確認した"}`)
	}, []error{rule.ErrWorkNoteRole, rule.ErrWorkNoteAgent}, []error{rule.ErrTicketNotFound}, []error{rule.ErrInvalidWorkNote}, []error{rule.ErrWorkNoteClosed}, "対応メモを保存できませんでした。しばらくしてから、もう一度試してください")
}

func assertTicketErrors(t *testing.T, call func(error) *httptest.ResponseRecorder, forbidden, missing, invalid, conflict []error, fallback string) {
	t.Helper()
	assertCustomerStatus(t, call(rule.ErrUnauthenticated), http.StatusUnauthorized, rule.ErrUnauthenticated.Error())
	for _, err := range forbidden {
		assertCustomerStatus(t, call(err), http.StatusForbidden, err.Error())
	}
	for _, err := range missing {
		assertCustomerStatus(t, call(err), http.StatusNotFound, err.Error())
	}
	for _, err := range invalid {
		assertCustomerStatus(t, call(err), http.StatusBadRequest, err.Error())
	}
	for _, err := range conflict {
		assertCustomerStatus(t, call(err), http.StatusConflict, err.Error())
	}
	assertCustomerStatus(t, call(errors.New("保存先が落ちている")), http.StatusInternalServerError, fallback)
}

func sampleTicket(status entity.TicketStatus, created, claimed, closed time.Time, comment string) entity.Ticket {
	return entity.Ticket{
		ID: "ticket-1", CustomerID: "customer-1", CreatedBy: "user-1", Title: "障害",
		Description: "詳細", Category: entity.CategoryIncident, Severity: 2, Status: status,
		AssigneeID: "agent-1", PriorityScore: 2_010_299, CreatedAt: created, ClaimedAt: claimed,
		ClosedAt: closed, CloseComment: comment,
	}
}

func closedTicketJSON(created, closed time.Time) ticketJSON {
	claimed := created
	body := openTicketJSON(created, claimed)
	body.Status = "closed"
	body.ClosedAt = &closed
	body.CloseComment = "直した"
	return body
}

func openTicketJSON(created, claimed time.Time) ticketJSON {
	body := ticketJSON{
		ID: "ticket-1", CustomerID: "customer-1", CreatedBy: "user-1", Title: "障害",
		Description: "詳細", Category: "incident", Severity: 2, Status: "open",
		AssigneeID: "agent-1", PriorityScore: 2_010_299, CreatedAt: created,
	}
	if !claimed.IsZero() {
		body.ClaimedAt = &claimed
	}
	return body
}

func callTicketClose(t *testing.T, close *ticketClose, id, body string) *httptest.ResponseRecorder {
	t.Helper()
	return callTicketCommand(t, http.MethodPost, "/api/tickets/"+id+"/close", id, body, func(c echo.Context) error {
		return NewTicketAPI(nil, close, nil, nil, nil, nil, nil).Close(c)
	})
}

func callTicketEscalate(t *testing.T, severity *ticketSeverity, id, body string) *httptest.ResponseRecorder {
	t.Helper()
	return callTicketCommand(t, http.MethodPost, "/api/tickets/"+id+"/severity", id, body, func(c echo.Context) error {
		return NewTicketAPI(nil, nil, severity, nil, nil, nil, nil).Escalate(c)
	})
}

func callTicketRelease(t *testing.T, release *ticketRelease, id string) *httptest.ResponseRecorder {
	t.Helper()
	return callTicketCommand(t, http.MethodPost, "/api/tickets/"+id+"/release", id, "", func(c echo.Context) error {
		return NewTicketAPI(nil, nil, nil, release, nil, nil, nil).Release(c)
	})
}

func callTicketNote(t *testing.T, note *ticketNote, id, body string) *httptest.ResponseRecorder {
	t.Helper()
	return callTicketCommand(t, http.MethodPost, "/api/tickets/"+id+"/notes", id, body, func(c echo.Context) error {
		return NewTicketAPI(nil, nil, nil, nil, nil, nil, note).AddNote(c)
	})
}

func callTicketCommand(t *testing.T, method, path, id, body string, handle func(echo.Context) error) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	}
	req.Header.Set("Authorization", "Bearer access-agent-1-1")
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.SetParamNames("id")
	c.SetParamValues(id)
	if err := handle(c); err != nil {
		t.Fatal(err)
	}
	return rec
}

func responseWorkNote(t *testing.T, rec *httptest.ResponseRecorder) savedWorkNoteJSON {
	t.Helper()
	var body savedWorkNoteJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

type ticketClose struct {
	ticket   entity.Ticket
	err      error
	calls    int
	token    string
	ticketID string
	comment  string
	ctx      context.Context
}

func (c *ticketClose) Execute(ctx context.Context, authorization, ticketID, comment string) (entity.Ticket, error) {
	c.calls++
	c.ctx = ctx
	c.token = authorization
	c.ticketID = ticketID
	c.comment = comment
	return c.ticket, c.err
}

type ticketSeverity struct {
	ticket   entity.Ticket
	err      error
	calls    int
	token    string
	ticketID string
	reason   string
	severity int
	ctx      context.Context
}

func (s *ticketSeverity) Execute(ctx context.Context, authorization, ticketID, reason string, severity int) (entity.Ticket, error) {
	s.calls++
	s.ctx = ctx
	s.token = authorization
	s.ticketID = ticketID
	s.reason = reason
	s.severity = severity
	return s.ticket, s.err
}

type ticketRelease struct {
	ticket   entity.Ticket
	err      error
	calls    int
	token    string
	ticketID string
	ctx      context.Context
}

func (r *ticketRelease) Execute(ctx context.Context, authorization, ticketID string) (entity.Ticket, error) {
	r.calls++
	r.ctx = ctx
	r.token = authorization
	r.ticketID = ticketID
	return r.ticket, r.err
}

type ticketNote struct {
	note     output.SavedWorkNote
	err      error
	calls    int
	token    string
	ticketID string
	body     string
	ctx      context.Context
}

func (n *ticketNote) Execute(ctx context.Context, authorization, ticketID, body string) (output.SavedWorkNote, error) {
	n.calls++
	n.ctx = ctx
	n.token = authorization
	n.ticketID = ticketID
	n.body = body
	return n.note, n.err
}
