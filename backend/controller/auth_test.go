package controller

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v4"

	"escalator/entity"
	"escalator/output"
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

func TestLoginSetsTheSessionCookies(t *testing.T) {
	login := &logInUser{result: sampleLogin()}
	rec := callLogin(t, login, `{"email":"user@example.com","password":"abcde123"}`)
	body := responseLogin(t, rec)
	if rec.Code != http.StatusOK || body.AccessToken != "access-user-1-1" || body.ExpiresIn < 80 || body.ExpiresIn > 90 || body.User.ID != "user-1" || body.User.Email != "user@example.com" {
		t.Fatalf("ログインの応答が違う: %d %+v", rec.Code, body)
	}
	if login.calls != 1 || login.email != "user@example.com" || login.password != "abcde123" || login.ctx == nil {
		t.Fatalf("ログインへ渡した内容が違う: %+v", login)
	}
	refresh, csrf := sessionCookies(t, rec)
	assertSessionCookie(t, refresh, "refresh-raw", 3600, true)
	assertSessionCookie(t, csrf, "csrf-raw", 3600, false)

	rec = callLogin(t, login, "{")
	if rec.Code != http.StatusBadRequest || responseMessage(t, rec) != "送られた内容を読み取れませんでした。メールアドレスとパスワードを入力してください" || login.calls != 1 || len(rec.Result().Cookies()) != 0 {
		t.Fatalf("壊れたログインを受けている: %d %s calls=%d", rec.Code, rec.Body.String(), login.calls)
	}

	login.err = rule.ErrLoginFailed
	rec = callLogin(t, login, `{"email":"user@example.com","password":"wrong"}`)
	if rec.Code != http.StatusUnauthorized || responseMessage(t, rec) != rule.ErrLoginFailed.Error() || len(rec.Result().Cookies()) != 0 {
		t.Fatalf("失敗の応答が違う: %d %s", rec.Code, rec.Body.String())
	}

	login.err = rule.ErrLoginLocked
	rec = callLogin(t, login, `{"email":"user@example.com","password":"wrong"}`)
	if rec.Code != http.StatusTooManyRequests || responseMessage(t, rec) != rule.ErrLoginLocked.Error() || len(rec.Result().Cookies()) != 0 {
		t.Fatalf("ロックの応答が違う: %d %s", rec.Code, rec.Body.String())
	}

	login.err = context.DeadlineExceeded
	rec = callLogin(t, login, `{"email":"user@example.com","password":"abcde123"}`)
	if rec.Code != http.StatusInternalServerError || responseMessage(t, rec) != "ログインできませんでした。しばらくしてから、もう一度試してください" || len(rec.Result().Cookies()) != 0 {
		t.Fatalf("ログインできないときの応答が違う: %d %s", rec.Code, rec.Body.String())
	}
}

func TestLogoutClearsTheSessionCookies(t *testing.T) {
	logout := &logOutUser{}
	rec := callLogout(t, logout, "")
	if rec.Code != http.StatusOK || responseMessage(t, rec) != "ログアウトしました" || logout.token != "" || logout.ctx == nil {
		t.Fatalf("印が無いログアウトが違う: %d %s token=%q", rec.Code, rec.Body.String(), logout.token)
	}
	refresh, csrf := sessionCookies(t, rec)
	assertSessionCookie(t, refresh, "", -1, true)
	assertSessionCookie(t, csrf, "", -1, false)

	rec = callLogout(t, logout, "old-refresh")
	if rec.Code != http.StatusOK || logout.token != "old-refresh" {
		t.Fatalf("印を渡していない: %d %q", rec.Code, logout.token)
	}

	logout.err = context.DeadlineExceeded
	rec = callLogout(t, logout, "old-refresh")
	if rec.Code != http.StatusInternalServerError || responseMessage(t, rec) != "ログアウトできませんでした。しばらくしてから、もう一度試してください" || len(rec.Result().Cookies()) != 0 {
		t.Fatalf("失敗したログアウトで Cookie を消している: %d %s", rec.Code, rec.Body.String())
	}
}

func TestRefreshRotatesTheSessionCookies(t *testing.T) {
	refresh := &refreshUser{result: sampleLogin()}
	refresh.result.RefreshToken = "refresh-new"
	refresh.result.CSRFToken = "csrf-new"
	rec := callRefresh(t, refresh, "")
	body := responseLogin(t, rec)
	if rec.Code != http.StatusOK || body.AccessToken != "access-user-1-1" || body.ExpiresIn < 80 || body.ExpiresIn > 90 || body.User.ID != "user-1" || refresh.token != "" {
		t.Fatalf("印が無い再ログインが違う: %d %+v token=%q", rec.Code, body, refresh.token)
	}

	rec = callRefresh(t, refresh, "old-refresh")
	if refresh.token != "old-refresh" || refresh.ctx == nil {
		t.Fatalf("印を渡していない: %q", refresh.token)
	}
	refreshCookie, csrf := sessionCookies(t, rec)
	assertSessionCookie(t, refreshCookie, "refresh-new", 3600, true)
	assertSessionCookie(t, csrf, "csrf-new", 3600, false)

	refresh.err = rule.ErrInvalidRefresh
	rec = callRefresh(t, refresh, "old-refresh")
	if rec.Code != http.StatusUnauthorized || responseMessage(t, rec) != rule.ErrInvalidRefresh.Error() {
		t.Fatalf("無効な印の応答が違う: %d %s", rec.Code, rec.Body.String())
	}
	refreshCookie, csrf = sessionCookies(t, rec)
	assertSessionCookie(t, refreshCookie, "", -1, true)
	assertSessionCookie(t, csrf, "", -1, false)

	refresh.err = context.DeadlineExceeded
	rec = callRefresh(t, refresh, "old-refresh")
	if rec.Code != http.StatusInternalServerError || responseMessage(t, rec) != "ログインを延長できませんでした。もう一度ログインしてください" || len(rec.Result().Cookies()) != 0 {
		t.Fatalf("延長できないときに Cookie を消している: %d %s", rec.Code, rec.Body.String())
	}
}

func callLogin(t *testing.T, login logInUsecase, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	return callAuth(t, req, func(api *AuthAPI, c echo.Context) error { return api.Login(c) }, login, nil, nil)
}

func callLogout(t *testing.T, logout logOutUsecase, refreshToken string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	if refreshToken != "" {
		req.AddCookie(&http.Cookie{Name: "refresh_token", Value: refreshToken})
	}
	return callAuth(t, req, func(api *AuthAPI, c echo.Context) error { return api.Logout(c) }, nil, logout, nil)
}

func callRefresh(t *testing.T, refresh refreshUsecase, refreshToken string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", nil)
	if refreshToken != "" {
		req.AddCookie(&http.Cookie{Name: "refresh_token", Value: refreshToken})
	}
	return callAuth(t, req, func(api *AuthAPI, c echo.Context) error { return api.Refresh(c) }, nil, nil, refresh)
}

func callAuth(t *testing.T, req *http.Request, run func(*AuthAPI, echo.Context) error, login logInUsecase, logout logOutUsecase, refresh refreshUsecase) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	api := NewAuthAPI(nil, login, logout, refresh, "refresh_token", "csrf_token", true, 3600)
	if err := run(api, echo.New().NewContext(req, rec)); err != nil {
		t.Fatal(err)
	}
	return rec
}

func responseLogin(t *testing.T, rec *httptest.ResponseRecorder) loginResponseJSON {
	t.Helper()
	var body loginResponseJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

func sessionCookies(t *testing.T, rec *httptest.ResponseRecorder) (refresh, csrf *http.Cookie) {
	t.Helper()
	for _, cookie := range rec.Result().Cookies() {
		switch cookie.Name {
		case "refresh_token":
			refresh = cookie
		case "csrf_token":
			csrf = cookie
		default:
			t.Fatalf("知らない Cookie がある: %s", cookie.Name)
		}
	}
	return refresh, csrf
}

func assertSessionCookie(t *testing.T, cookie *http.Cookie, value string, maxAge int, httpOnly bool) {
	t.Helper()
	if cookie == nil || cookie.Value != value || cookie.Path != "/" || cookie.MaxAge != maxAge || cookie.HttpOnly != httpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("Cookie が違う: %+v", cookie)
	}
}

func sampleLogin() output.LoginResult {
	return output.LoginResult{
		AccessToken:  "access-user-1-1",
		ExpiresAt:    time.Now().Add(90 * time.Second),
		RefreshToken: "refresh-raw",
		CSRFToken:    "csrf-raw",
		User: entity.User{
			ID: "user-1", Name: "申請者", Email: "user@example.com",
			Role: entity.RoleApplicant, Status: entity.StatusActive,
		},
	}
}

type logInUser struct {
	result   output.LoginResult
	err      error
	calls    int
	email    string
	password string
	ctx      context.Context
}

func (l *logInUser) Execute(ctx context.Context, email, password string) (output.LoginResult, error) {
	l.calls++
	l.ctx = ctx
	l.email = email
	l.password = password
	return l.result, l.err
}

type logOutUser struct {
	err   error
	calls int
	token string
	ctx   context.Context
}

func (l *logOutUser) Execute(ctx context.Context, refreshToken string) error {
	l.calls++
	l.ctx = ctx
	l.token = refreshToken
	return l.err
}

type refreshUser struct {
	result output.LoginResult
	err    error
	token  string
	ctx    context.Context
}

func (r *refreshUser) Execute(ctx context.Context, refreshToken string) (output.LoginResult, error) {
	r.ctx = ctx
	r.token = refreshToken
	return r.result, r.err
}
