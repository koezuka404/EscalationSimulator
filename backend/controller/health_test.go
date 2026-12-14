package controller

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
)

func TestHealthShowReportsWhetherTheServiceIsUp(t *testing.T) {
	check := &healthCheck{}
	rec := callHealth(t, check)
	if rec.Code != http.StatusOK || responseMessage(t, rec) != "動いています" {
		t.Fatalf("成功を返していない: %d %s", rec.Code, rec.Body.String())
	}
	if !check.called || check.ctx == nil {
		t.Fatal("健康確認を呼んでいない")
	}

	check.err = errors.New("データベースに接続できませんでした。しばらくしてから、もう一度試してください")
	rec = callHealth(t, check)
	if rec.Code != http.StatusServiceUnavailable || responseMessage(t, rec) != check.err.Error() {
		t.Fatalf("落ちているときの応答が違う: %d %s", rec.Code, rec.Body.String())
	}
}

func callHealth(t *testing.T, check *healthCheck) *httptest.ResponseRecorder {
	t.Helper()
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	rec := httptest.NewRecorder()
	if err := NewHealthAPI(check).Show(e.NewContext(req, rec)); err != nil {
		t.Fatal(err)
	}
	return rec
}

func responseMessage(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body messageJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body.Message
}

type healthCheck struct {
	err    error
	called bool
	ctx    context.Context
}

func (h *healthCheck) Execute(ctx context.Context) error {
	h.called = true
	h.ctx = ctx
	return h.err
}
