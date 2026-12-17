package controller

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"

	"escalator/entity"
	"escalator/output"
	"escalator/rule"
)

func TestAgentUpdateChangesAvailability(t *testing.T) {
	status := &agentStatus{saved: output.AgentStatus{UserID: "agent-1", Status: entity.AgentOffline}}
	rec := callAgentUpdate(t, status, `{"user_id":"agent-1","status":"offline"}`)
	body := responseAgentStatus(t, rec)
	if rec.Code != http.StatusOK || body != (agentStatusJSON{UserID: "agent-1", Status: "offline"}) {
		t.Fatalf("稼働を返していない: %d %+v", rec.Code, body)
	}
	if status.calls != 1 || status.token != "access-admin-1-1" || status.targetID != "agent-1" || status.raw != "offline" || status.ctx == nil {
		t.Fatalf("稼働へ渡した内容が違う: %+v", status)
	}

	rec = callAgentUpdate(t, status, "{")
	if rec.Code != http.StatusBadRequest || responseMessage(t, rec) != "送られた内容を読み取れませんでした。待機中か離席を選んでください" || status.calls != 1 {
		t.Fatalf("壊れた稼働を受けている: %d %s calls=%d", rec.Code, rec.Body.String(), status.calls)
	}

	status.err = rule.ErrUnauthenticated
	rec = callAgentUpdate(t, status, agentStatusBody)
	assertCustomerStatus(t, rec, http.StatusUnauthorized, rule.ErrUnauthenticated.Error())
	for _, err := range []error{rule.ErrAvailabilityRole, rule.ErrAvailabilityOthers} {
		status.err = err
		rec = callAgentUpdate(t, status, agentStatusBody)
		assertCustomerStatus(t, rec, http.StatusForbidden, err.Error())
	}
	for _, err := range []error{rule.ErrUserNotFound, rule.ErrCustomerNotFound} {
		status.err = err
		rec = callAgentUpdate(t, status, agentStatusBody)
		assertCustomerStatus(t, rec, http.StatusNotFound, err.Error())
	}
	status.err = rule.ErrCannotBecomeAvailable
	rec = callAgentUpdate(t, status, agentStatusBody)
	assertCustomerStatus(t, rec, http.StatusConflict, rule.ErrCannotBecomeAvailable.Error())
	for _, err := range []error{rule.ErrInvalidAvailability, rule.ErrAvailabilityOfflineOnly} {
		status.err = err
		rec = callAgentUpdate(t, status, agentStatusBody)
		assertCustomerStatus(t, rec, http.StatusBadRequest, err.Error())
	}
	status.err = errors.New("保存先が落ちている")
	rec = callAgentUpdate(t, status, agentStatusBody)
	assertCustomerStatus(t, rec, http.StatusInternalServerError, "稼働を切り替えられませんでした。しばらくしてから、もう一度試してください")
}

const agentStatusBody = `{"user_id":"agent-1","status":"offline"}`

func callAgentUpdate(t *testing.T, status *agentStatus, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/agents/status", strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	req.Header.Set("Authorization", "Bearer access-admin-1-1")
	rec := httptest.NewRecorder()
	if err := NewAgentAPI(status).Update(echo.New().NewContext(req, rec)); err != nil {
		t.Fatal(err)
	}
	return rec
}

func responseAgentStatus(t *testing.T, rec *httptest.ResponseRecorder) agentStatusJSON {
	t.Helper()
	var body agentStatusJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

type agentStatus struct {
	saved    output.AgentStatus
	err      error
	calls    int
	token    string
	targetID string
	raw      string
	ctx      context.Context
}

func (a *agentStatus) Execute(ctx context.Context, authorization, targetID, rawStatus string) (output.AgentStatus, error) {
	a.calls++
	a.ctx = ctx
	a.token = authorization
	a.targetID = targetID
	a.raw = rawStatus
	return a.saved, a.err
}
