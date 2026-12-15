package controller

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"

	"escalator/entity"
	"escalator/rule"
)

func TestMeShowReturnsTheCurrentUser(t *testing.T) {
	current := &currentUser{
		user: entity.User{
			ID: "user-1", Name: "申請者", Email: "user@example.com",
			Role: entity.RoleApplicant, CustomerID: "customer-1", Status: entity.StatusActive,
		},
	}
	rec := callMe(t, current, "Bearer access-user-1-1")
	body := responseUser(t, rec)
	want := userJSON{
		ID: "user-1", Name: "申請者", Email: "user@example.com",
		Role: "applicant", CustomerID: "customer-1", Status: "active",
	}
	if rec.Code != http.StatusOK || body != want {
		t.Fatalf("利用者を返していない: %d %+v", rec.Code, body)
	}
	if current.token != "access-user-1-1" || current.ctx == nil {
		t.Fatalf("トークンを渡していない: %q", current.token)
	}

	current.err = rule.ErrUnauthenticated
	rec = callMe(t, current, "Bearer access-user-1-1")
	if rec.Code != http.StatusUnauthorized || responseMessage(t, rec) != rule.ErrUnauthenticated.Error() {
		t.Fatalf("未ログインの応答が違う: %d %s", rec.Code, rec.Body.String())
	}

	current.err = errors.New("保存先が落ちている")
	rec = callMe(t, current, "Bearer access-user-1-1")
	if rec.Code != http.StatusInternalServerError || responseMessage(t, rec) != "ログイン中の利用者を確認できませんでした。もう一度ログインしてください" {
		t.Fatalf("確認できないときの応答が違う: %d %s", rec.Code, rec.Body.String())
	}
}

func callMe(t *testing.T, current *currentUser, authorization string) *httptest.ResponseRecorder {
	t.Helper()
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req.Header.Set("Authorization", authorization)
	rec := httptest.NewRecorder()
	if err := NewMeAPI(current).Show(e.NewContext(req, rec)); err != nil {
		t.Fatal(err)
	}
	return rec
}

func responseUser(t *testing.T, rec *httptest.ResponseRecorder) userJSON {
	t.Helper()
	var body userJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

type currentUser struct {
	user  entity.User
	err   error
	token string
	ctx   context.Context
}

func (c *currentUser) Execute(ctx context.Context, authorization string) (entity.User, error) {
	c.ctx = ctx
	c.token = authorization
	return c.user, c.err
}
