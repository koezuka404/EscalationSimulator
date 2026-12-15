package controller

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"

	"escalator/entity"
	"escalator/rule"
)

func TestRegisterAcceptsANewApplicant(t *testing.T) {
	signUp := &signUpUser{
		user: entity.User{
			ID: "user-1", Name: "申請者", Email: "user@example.com",
			Role: entity.RoleApplicant, Status: entity.StatusActive,
		},
	}
	rec := callRegister(t, signUp, `{"name":" 申請者 ","email":"user@example.com","password":"abcde123"}`)
	body := responseUser(t, rec)
	want := userJSON{
		ID: "user-1", Name: "申請者", Email: "user@example.com",
		Role: "applicant", Status: "active",
	}
	if rec.Code != http.StatusCreated || body != want {
		t.Fatalf("登録した利用者を返していない: %d %+v", rec.Code, body)
	}
	if !signUp.called || signUp.name != " 申請者 " || signUp.email != "user@example.com" || signUp.password != "abcde123" || signUp.ctx == nil {
		t.Fatalf("登録へ渡した内容が違う: %+v", signUp)
	}

	rec = callRegister(t, signUp, "{")
	if rec.Code != http.StatusBadRequest || responseMessage(t, rec) != "送られた内容を読み取れませんでした。名前、メールアドレス、パスワードを入力してください" || signUp.calls != 1 {
		t.Fatalf("壊れた登録を受けている: %d %s calls=%d", rec.Code, rec.Body.String(), signUp.calls)
	}

	for _, err := range []error{rule.ErrInvalidUserName, rule.ErrInvalidEmail, rule.ErrInvalidPassword} {
		signUp.err = err
		rec = callRegister(t, signUp, `{"name":"申請者","email":"user@example.com","password":"abcde123"}`)
		if rec.Code != http.StatusBadRequest || responseMessage(t, rec) != err.Error() {
			t.Fatalf("入力の拒否が違う: %v %d %s", err, rec.Code, rec.Body.String())
		}
	}

	signUp.err = rule.ErrEmailTaken
	rec = callRegister(t, signUp, `{"name":"申請者","email":"user@example.com","password":"abcde123"}`)
	if rec.Code != http.StatusConflict || responseMessage(t, rec) != rule.ErrEmailTaken.Error() {
		t.Fatalf("重複の応答が違う: %d %s", rec.Code, rec.Body.String())
	}

	signUp.err = context.DeadlineExceeded
	rec = callRegister(t, signUp, `{"name":"申請者","email":"user@example.com","password":"abcde123"}`)
	if rec.Code != http.StatusInternalServerError || responseMessage(t, rec) != "登録できませんでした。しばらくしてから、もう一度試してください" {
		t.Fatalf("登録できないときの応答が違う: %d %s", rec.Code, rec.Body.String())
	}
}

func callRegister(t *testing.T, signUp signUpUsecase, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/auth/register", strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	api := NewAuthAPI(signUp, nil, nil, nil, "refresh", "csrf", false, 3600)
	if err := api.Register(echo.New().NewContext(req, rec)); err != nil {
		t.Fatal(err)
	}
	return rec
}

type signUpUser struct {
	user     entity.User
	err      error
	called   bool
	calls    int
	name     string
	email    string
	password string
	ctx      context.Context
}

func (s *signUpUser) Execute(ctx context.Context, name, email, password string) (entity.User, error) {
	s.called = true
	s.calls++
	s.ctx = ctx
	s.name = name
	s.email = email
	s.password = password
	return s.user, s.err
}
