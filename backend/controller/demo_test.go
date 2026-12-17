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
	"escalator/rule"
)

func TestDemoStartAcceptsARun(t *testing.T) {
	demo := &demoRun{started: sampleDemo(entity.DemoRunning, 0)}
	rec := callDemoStart(t, demo, `{"count":10,"interval_seconds":2,"distribution":"even"}`)
	body := responseDemo(t, rec)
	if rec.Code != http.StatusAccepted || body != sampleDemoJSON(entity.DemoRunning, 0) {
		t.Fatalf("始めたデモを返していない: %d %+v", rec.Code, body)
	}
	if demo.startCalls != 1 || demo.token != "access-admin-1-1" || demo.count != 10 || demo.interval != 2 || demo.distribution != "even" || demo.ctx == nil {
		t.Fatalf("開始へ渡した内容が違う: %+v", demo)
	}

	rec = callDemoStart(t, demo, "{")
	if rec.Code != http.StatusBadRequest || responseMessage(t, rec) != "送られた内容を読み取れませんでした。作る件数、間隔、出方を入力してください" || demo.startCalls != 1 {
		t.Fatalf("壊れた開始を受けている: %d %s calls=%d", rec.Code, rec.Body.String(), demo.startCalls)
	}

	assertDemoErrors(t, func(err error) *httptest.ResponseRecorder {
		demo.err = err
		return callDemoStart(t, demo, demoBody)
	}, "デモを始められませんでした。しばらくしてから、もう一度試してください")
}

func TestDemoStopEndsTheRun(t *testing.T) {
	demo := &demoRun{stopped: sampleDemo(entity.DemoStopped, 4)}
	rec := callDemoStop(t, demo)
	body := responseDemo(t, rec)
	if rec.Code != http.StatusOK || body != sampleDemoJSON(entity.DemoStopped, 4) {
		t.Fatalf("止めたデモを返していない: %d %+v", rec.Code, body)
	}
	if demo.stopCalls != 1 || demo.token != "access-admin-1-1" || demo.ctx == nil {
		t.Fatalf("停止へ渡した内容が違う: %+v", demo)
	}

	assertDemoErrors(t, func(err error) *httptest.ResponseRecorder {
		demo.err = err
		return callDemoStop(t, demo)
	}, "デモを止められませんでした。しばらくしてから、もう一度試してください")
}

const demoBody = `{"count":10,"interval_seconds":2,"distribution":"even"}`

func assertDemoErrors(t *testing.T, call func(error) *httptest.ResponseRecorder, fallback string) {
	t.Helper()
	assertCustomerStatus(t, call(rule.ErrUnauthenticated), http.StatusUnauthorized, rule.ErrUnauthenticated.Error())
	assertCustomerStatus(t, call(rule.ErrForbidden), http.StatusForbidden, rule.ErrForbidden.Error())
	for _, err := range []error{rule.ErrInvalidDemoCount, rule.ErrInvalidDemoInterval, rule.ErrInvalidDemoDistribution} {
		assertCustomerStatus(t, call(err), http.StatusBadRequest, err.Error())
	}
	for _, err := range []error{rule.ErrDemoNeedsApplicant, rule.ErrDemoRunning, rule.ErrDemoNotRunning} {
		assertCustomerStatus(t, call(err), http.StatusConflict, err.Error())
	}
	assertCustomerStatus(t, call(errors.New("保存先が落ちている")), http.StatusInternalServerError, fallback)
}

func callDemoStart(t *testing.T, demo *demoRun, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/demo", strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	req.Header.Set("Authorization", "Bearer access-admin-1-1")
	rec := httptest.NewRecorder()
	if err := NewDemoAPI(demo).Start(echo.New().NewContext(req, rec)); err != nil {
		t.Fatal(err)
	}
	return rec
}

func callDemoStop(t *testing.T, demo *demoRun) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/demo/stop", nil)
	req.Header.Set("Authorization", "Bearer access-admin-1-1")
	rec := httptest.NewRecorder()
	if err := NewDemoAPI(demo).Stop(echo.New().NewContext(req, rec)); err != nil {
		t.Fatal(err)
	}
	return rec
}

func responseDemo(t *testing.T, rec *httptest.ResponseRecorder) demoJSON {
	t.Helper()
	var body demoJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

func sampleDemo(status string, generated int) entity.DemoRun {
	return entity.DemoRun{
		ID: "demo-1", TotalCount: 10, IntervalSec: 2, Distribution: entity.DemoEven,
		Status: status, GeneratedCount: generated,
	}
}

func sampleDemoJSON(status string, generated int) demoJSON {
	return demoJSON{
		ID: "demo-1", TotalCount: 10, IntervalSeconds: 2, Distribution: "even",
		Status: status, GeneratedCount: generated,
	}
}

type demoRun struct {
	started      entity.DemoRun
	stopped      entity.DemoRun
	err          error
	startCalls   int
	stopCalls    int
	token        string
	count        int
	interval     int
	distribution string
	ctx          context.Context
}

func (d *demoRun) Start(ctx context.Context, authorization string, count, intervalSec int, distribution string) (entity.DemoRun, error) {
	d.startCalls++
	d.ctx = ctx
	d.token = authorization
	d.count = count
	d.interval = intervalSec
	d.distribution = distribution
	return d.started, d.err
}

func (d *demoRun) Stop(ctx context.Context, authorization string) (entity.DemoRun, error) {
	d.stopCalls++
	d.ctx = ctx
	d.token = authorization
	return d.stopped, d.err
}
