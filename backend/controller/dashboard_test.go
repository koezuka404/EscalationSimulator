package controller

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"

	"escalator/output"
	"escalator/rule"
)

func TestDashboardShowReturnsTheNumbers(t *testing.T) {
	show := &dashboardShow{numbers: output.Dashboard{
		WaitingCount: 2, InProgressCount: 1,
		AverageHandleMinutes: 60, AverageFirstResponseMinutes: 15,
		OverdueCount: 1, Overdue24hCount: 1,
		AvailableCount: 3, BusyCount: 2, OfflineCount: 4,
	}}
	rec := callDashboard(t, show, "Bearer access-admin-1-1")
	body := responseDashboard(t, rec)
	want := dashboardJSON{
		WaitingCount: 2, InProgressCount: 1,
		AverageHandleMinutes: 60, AverageFirstResponseMinutes: 15,
		OverdueCount: 1, Overdue24hCount: 1,
		AvailableCount: 3, BusyCount: 2, OfflineCount: 4,
	}
	if rec.Code != http.StatusOK || body != want {
		t.Fatalf("現場の数字が違う: %d %+v", rec.Code, body)
	}
	if show.calls != 1 || show.token != "access-admin-1-1" || show.ctx == nil {
		t.Fatalf("現場の数字へ渡した内容が違う: %+v", show)
	}

	show.err = rule.ErrUnauthenticated
	rec = callDashboard(t, show, "Bearer access-admin-1-1")
	assertCustomerStatus(t, rec, http.StatusUnauthorized, rule.ErrUnauthenticated.Error())
	show.err = rule.ErrForbidden
	rec = callDashboard(t, show, "Bearer access-admin-1-1")
	assertCustomerStatus(t, rec, http.StatusForbidden, rule.ErrForbidden.Error())
	show.err = errors.New("保存先が落ちている")
	rec = callDashboard(t, show, "Bearer access-admin-1-1")
	assertCustomerStatus(t, rec, http.StatusInternalServerError, "現場の数字をまとめられませんでした。しばらくしてから、もう一度試してください")
}

func callDashboard(t *testing.T, show *dashboardShow, authorization string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/dashboard", nil)
	req.Header.Set("Authorization", authorization)
	rec := httptest.NewRecorder()
	if err := NewDashboardAPI(show).Show(echo.New().NewContext(req, rec)); err != nil {
		t.Fatal(err)
	}
	return rec
}

func responseDashboard(t *testing.T, rec *httptest.ResponseRecorder) dashboardJSON {
	t.Helper()
	var body dashboardJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

type dashboardShow struct {
	numbers output.Dashboard
	err     error
	calls   int
	token   string
	ctx     context.Context
}

func (d *dashboardShow) Execute(ctx context.Context, authorization string) (output.Dashboard, error) {
	d.calls++
	d.ctx = ctx
	d.token = authorization
	return d.numbers, d.err
}
