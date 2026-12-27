package middleware

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"

	"escalator/entity"
	"escalator/port"
	"escalator/scope"
)

func TestAllowRejectsMissingCookieOrHeader(t *testing.T) {
	req := request(t, "same-origin", "escalator_csrf_token", "", "token-value")
	if err := Allow(req, "escalator_csrf_token"); err == nil {
		t.Fatal("Cookie が無い操作を通している")
	}
	req = request(t, "same-origin", "escalator_csrf_token", "token-value", "")
	if err := Allow(req, "escalator_csrf_token"); err == nil {
		t.Fatal("確認用の印が無い操作を通している")
	}
	req = request(t, "same-origin", "escalator_csrf_token", "short", "longer-token")
	if err := Allow(req, "escalator_csrf_token"); err == nil {
		t.Fatal("長さの違う印を通している")
	}
}

func TestCheckCSRFStopsBeforeTheHandler(t *testing.T) {
	called := false
	handler := CheckCSRF("escalator_csrf_token")(func(c echo.Context) error {
		called = true
		return c.NoContent(http.StatusNoContent)
	})

	rec := serve(t, handler, csrfRequest("same-origin", "token-value", "token-value"))
	if rec.Code != http.StatusNoContent || !called {
		t.Fatalf("通してよい操作を止めている: %d called=%v", rec.Code, called)
	}

	called = false
	rec = serve(t, handler, csrfRequest("cross-site", "token-value", "token-value"))
	if rec.Code != http.StatusForbidden || called {
		t.Fatalf("別サイトの操作を通している: %d called=%v", rec.Code, called)
	}
}

func TestAccessLogRecordsTheFinishedRequest(t *testing.T) {
	records := &savedRequests{}
	tokens := tokenParser{userID: "user-1"}
	handler := AccessLog(tokens, records)(func(c echo.Context) error {
		c.Set(requestIDKey, "req-1")
		return c.NoContent(http.StatusCreated)
	})
	req := httptest.NewRequest(http.MethodPost, "/api/tickets", nil)
	req.Header.Set("Authorization", "Bearer access-user-1")
	rec := serve(t, handler, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("本来の応答が違う: %d", rec.Code)
	}
	if records.userID != "user-1" || records.status != http.StatusCreated || records.errorCode != "" || records.path != "/api/tickets" {
		t.Fatalf("残した記録が違う: %+v", records)
	}

	records = &savedRequests{}
	handler = AccessLog(tokenParser{err: errors.New("読めない")}, records)(func(c echo.Context) error {
		return c.NoContent(http.StatusBadRequest)
	})
	req = httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req.Header.Set("Authorization", "Bearer broken")
	serve(t, handler, req)
	if records.userID != "" || records.errorCode != "400" {
		t.Fatalf("失敗の記録が違う: %+v", records)
	}

	handler = AccessLog(nil, nil)(func(c echo.Context) error { return nil })
	rec = serve(t, handler, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	if rec.Code != http.StatusOK && rec.Code != 0 {
		t.Fatalf("記録先が無いときに応答が変わっている: %d", rec.Code)
	}

	records = &savedRequests{}
	handler = AccessLog(nil, records)(func(c echo.Context) error {
		return c.NoContent(http.StatusOK)
	})
	serve(t, handler, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	if records.userID != "" {
		t.Fatalf("確認できない利用者を残している: %+v", records)
	}
}

func TestAllowOriginAnswersOnlyTheConfiguredScreen(t *testing.T) {
	called := false
	handler := AllowOrigin("http://localhost:5180")(func(c echo.Context) error {
		called = true
		return c.NoContent(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req.Header.Set("Origin", "http://localhost:5180")
	rec := serve(t, handler, req)
	if rec.Code != http.StatusOK || !called || rec.Header().Get("Access-Control-Allow-Origin") != "http://localhost:5180" {
		t.Fatalf("許可した画面を通していない: %d", rec.Code)
	}

	called = false
	req = httptest.NewRequest(http.MethodOptions, "/api/me", nil)
	req.Header.Set("Origin", "http://localhost:5180")
	rec = serve(t, handler, req)
	if rec.Code != http.StatusNoContent || called {
		t.Fatalf("事前確認を本来の処理へ進めている: %d called=%v", rec.Code, called)
	}

	called = false
	req = httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req.Header.Set("Origin", "http://evil.example")
	rec = serve(t, handler, req)
	if !called || rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("許可していない画面に許可を出している")
	}
}

func TestRequireLoginRejectsAMissingUser(t *testing.T) {
	called := false
	handler := RequireLogin(func(context.Context, string) (entity.User, error) {
		return entity.User{ID: "user-1"}, nil
	})(func(c echo.Context) error {
		called = true
		return c.NoContent(http.StatusNoContent)
	})
	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req.Header.Set("Authorization", "Bearer access-user-1")
	rec := serve(t, handler, req)
	if rec.Code != http.StatusNoContent || !called {
		t.Fatalf("ログイン済みを止している: %d", rec.Code)
	}

	called = false
	handler = RequireLogin(func(context.Context, string) (entity.User, error) {
		return entity.User{}, errors.New("いない")
	})(func(c echo.Context) error {
		called = true
		return nil
	})
	rec = serve(t, handler, httptest.NewRequest(http.MethodGet, "/api/me", nil))
	if rec.Code != http.StatusUnauthorized || called {
		t.Fatalf("未ログインを通している: %d called=%v", rec.Code, called)
	}
}

func TestRememberClientIPAndProcess(t *testing.T) {
	var ip string
	handler := RememberClientIP()(func(c echo.Context) error {
		ip = scope.ClientIP(c.Request().Context())
		return c.NoContent(http.StatusNoContent)
	})
	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req.RemoteAddr = "192.0.2.10:1234"
	serve(t, handler, req)
	if ip != "192.0.2.10" {
		t.Fatalf("接続元が違う: %q", ip)
	}

	life, cancel := context.WithCancel(context.Background())
	defer cancel()
	var got context.Context
	handler = RememberProcess(life)(func(c echo.Context) error {
		got = scope.Process(c.Request().Context())
		return c.NoContent(http.StatusNoContent)
	})
	serve(t, handler, httptest.NewRequest(http.MethodGet, "/api/me", nil))
	if got != life {
		t.Fatal("生存期間を残していない")
	}
}

func TestRecoverReturnsAShortFailure(t *testing.T) {
	handler := Recover()(func(c echo.Context) error {
		return c.NoContent(http.StatusNoContent)
	})
	rec := serve(t, handler, httptest.NewRequest(http.MethodGet, "/api/me", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("普通の操作を変えている: %d", rec.Code)
	}

	handler = Recover()(func(c echo.Context) error {
		panic("止まった")
	})
	rec = serve(t, handler, httptest.NewRequest(http.MethodGet, "/api/me", nil))
	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "操作を完了できませんでした") {
		t.Fatalf("途中で止まった応答が違う: %d %s", rec.Code, rec.Body.String())
	}

	handler = Recover()(func(c echo.Context) error {
		if err := c.NoContent(http.StatusAccepted); err != nil {
			return err
		}
		panic("書いたあとで止まった")
	})
	rec = serve(t, handler, httptest.NewRequest(http.MethodGet, "/api/me", nil))
	if rec.Code != http.StatusAccepted || strings.Contains(rec.Body.String(), "操作を完了できませんでした") {
		t.Fatalf("書き始めた応答に失敗を重ねている: %d %s", rec.Code, rec.Body.String())
	}
}

func TestRequestIDKeepsOrReplacesTheHeader(t *testing.T) {
	var seen string
	handler := RequestID()(func(c echo.Context) error {
		seen = RequestIDFrom(c)
		return c.NoContent(http.StatusNoContent)
	})
	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req.Header.Set(RequestIDHeader, "Req-1_A.z")
	rec := serve(t, handler, req)
	if seen != "Req-1_A.z" || rec.Header().Get(RequestIDHeader) != "Req-1_A.z" {
		t.Fatalf("使える番号を置き換えている: %q", seen)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req.Header.Set(RequestIDHeader, "bad id")
	serve(t, handler, req)
	if seen == "" || seen == "bad id" {
		t.Fatalf("使えない番号を残している: %q", seen)
	}
	if RequestIDFrom(echo.New().NewContext(req, httptest.NewRecorder())) != "" {
		t.Fatal("番号が無いのに返している")
	}
	if acceptableRequestID("") || acceptableRequestID(strings.Repeat("a", 81)) {
		t.Fatal("空か長すぎる番号を受けている")
	}
}

func TestUserIDFromRefreshHidesAnInvalidToken(t *testing.T) {
	lookup := UserIDFromRefresh(refreshLookup{userID: "user-1"})
	userID, err := lookup(context.Background(), "hash")
	if err != nil || userID != "user-1" {
		t.Fatalf("利用者を返していない: %q %v", userID, err)
	}
	lookup = UserIDFromRefresh(refreshLookup{err: port.ErrInvalidRefresh})
	userID, err = lookup(context.Background(), "hash")
	if err != nil || userID != "" {
		t.Fatalf("無効な印を失敗にしている: %q %v", userID, err)
	}
	lookup = UserIDFromRefresh(refreshLookup{err: errors.New("保存先が落ちている")})
	if _, err = lookup(context.Background(), "hash"); err == nil {
		t.Fatal("保存先の失敗を隠している")
	}
}

func TestLimiterCountsEachOperation(t *testing.T) {
	taker := &limitTaker{allowed: true}
	operations := &limitLog{}
	limiter := NewLimiter(taker, tokenParser{userID: "user-1"}, secretHash{}, "refresh_token", func(context.Context, string) (string, error) {
		return "user-1", nil
	}, operations)
	ok := func(c echo.Context) error { return c.NoContent(http.StatusNoContent) }

	req := httptest.NewRequest(http.MethodPost, "/api/auth/register", nil)
	req.RemoteAddr = "192.0.2.10:1234"
	if rec := serve(t, limiter.Register(ok), req); rec.Code != http.StatusNoContent || taker.key != "register:192.0.2.10" {
		t.Fatalf("会員登録を数えていない: %d %s", rec.Code, taker.key)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"email":" User@Example.com "}`))
	req.RemoteAddr = "192.0.2.10:1234"
	if rec := serve(t, limiter.Login(ok), req); rec.Code != http.StatusNoContent || taker.key != "login:192.0.2.10:user@example.com" {
		t.Fatalf("ログインを数えていない: %d %s", rec.Code, taker.key)
	}
	body, _ := io.ReadAll(req.Body)
	if string(body) != `{"email":" User@Example.com "}` {
		t.Fatalf("ログインの本文を戻していない: %s", body)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/auth/refresh", nil)
	if rec := serve(t, limiter.Refresh(ok), req); rec.Code != http.StatusNoContent {
		t.Fatalf("Cookie の無い再発行を止めている: %d", rec.Code)
	}
	req = httptest.NewRequest(http.MethodPost, "/api/auth/refresh", nil)
	req.AddCookie(&http.Cookie{Name: "refresh_token", Value: "refresh-raw"})
	if rec := serve(t, limiter.Refresh(ok), req); rec.Code != http.StatusNoContent || taker.key != "refresh:user-1" {
		t.Fatalf("再発行を数えていない: %d %s", rec.Code, taker.key)
	}

	limiter.userByHash = func(context.Context, string) (string, error) { return "", nil }
	req = httptest.NewRequest(http.MethodPost, "/api/auth/refresh", nil)
	req.AddCookie(&http.Cookie{Name: "refresh_token", Value: "refresh-raw"})
	if rec := serve(t, limiter.Refresh(ok), req); rec.Code != http.StatusNoContent {
		t.Fatalf("利用者の分からない再発行を止めている: %d", rec.Code)
	}
	limiter.userByHash = func(context.Context, string) (string, error) { return "", errors.New("探せない") }
	req = httptest.NewRequest(http.MethodPost, "/api/auth/refresh", nil)
	req.AddCookie(&http.Cookie{Name: "refresh_token", Value: "refresh-raw"})
	if rec := serve(t, limiter.Refresh(ok), req); rec.Code != http.StatusInternalServerError {
		t.Fatalf("再発行の確認失敗が違う: %d", rec.Code)
	}

	for _, call := range []struct {
		name string
		run  func(echo.HandlerFunc) echo.HandlerFunc
		key  string
	}{
		{name: "起票", run: limiter.CreateTicket, key: "ticket:user-1"},
		{name: "引き取り", run: limiter.Claim, key: "claim:user-1"},
		{name: "緊急度", run: limiter.ChangeSeverity, key: "severity:user-1"},
		{name: "デモ", run: limiter.StartDemo, key: "demo:user-1"},
	} {
		req = httptest.NewRequest(http.MethodPost, "/api/tickets", nil)
		req.Header.Set("Authorization", "Bearer access-user-1")
		if rec := serve(t, call.run(ok), req); rec.Code != http.StatusNoContent || taker.key != call.key {
			t.Fatalf("%s を数えていない: %d %s", call.name, rec.Code, taker.key)
		}
	}

	req = httptest.NewRequest(http.MethodPost, "/api/tickets", nil)
	if rec := serve(t, limiter.CreateTicket(ok), req); rec.Code != http.StatusNoContent {
		t.Fatalf("トークンの無い起票を止めている: %d", rec.Code)
	}
	limiter.tokens = tokenParser{err: errors.New("読めない")}
	req = httptest.NewRequest(http.MethodPost, "/api/tickets", nil)
	req.Header.Set("Authorization", "Bearer broken")
	if rec := serve(t, limiter.CreateTicket(ok), req); rec.Code != http.StatusNoContent {
		t.Fatalf("読めないトークンの起票を止めている: %d", rec.Code)
	}

	limiter.tokens = tokenParser{userID: "user-1"}
	taker.allowed = false
	req = httptest.NewRequest(http.MethodPost, "/api/tickets", nil)
	req.Header.Set("Authorization", "Bearer access-user-1")
	rec := serve(t, limiter.CreateTicket(ok), req)
	if rec.Code != http.StatusTooManyRequests || operations.details != "起票" {
		t.Fatalf("回数超過の応答が違う: %d %+v", rec.Code, operations)
	}
	limiter.operations = nil
	rec = serve(t, limiter.CreateTicket(ok), req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("記録先が無くても超過を返していない: %d", rec.Code)
	}

	taker.err = errors.New("数えられない")
	rec = serve(t, limiter.CreateTicket(ok), req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("回数を確認できない応答が違う: %d", rec.Code)
	}
}

func TestClientIPPrefersTheForwardedAddress(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Forwarded-For", "198.51.100.1, 203.0.113.10")
	req.RemoteAddr = "192.0.2.10:1234"
	if got := clientIP(req); got != "203.0.113.10" {
		t.Fatalf("転送された接続元が違う: %q", got)
	}
	req.Header.Set("X-Forwarded-For", "not-an-ip")
	if got := clientIP(req); got != "192.0.2.10" {
		t.Fatalf("読めない転送先のときに接続元が違う: %q", got)
	}
	req.Header.Del("X-Forwarded-For")
	req.RemoteAddr = "192.0.2.10"
	if got := clientIP(req); got != "192.0.2.10" {
		t.Fatalf("ポートの無い接続元が違う: %q", got)
	}

	req = httptest.NewRequest(http.MethodPost, "/", errReader{})
	if got := loginEmail(echo.New().NewContext(req, httptest.NewRecorder())); got != "" {
		t.Fatalf("読めない本文からメールを返している: %q", got)
	}
	req = httptest.NewRequest(http.MethodPost, "/", strings.NewReader("{"))
	if got := loginEmail(echo.New().NewContext(req, httptest.NewRecorder())); got != "" {
		t.Fatalf("壊れた本文からメールを返している: %q", got)
	}
}

func serve(t *testing.T, handler echo.HandlerFunc, req *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	if err := handler(echo.New().NewContext(req, rec)); err != nil {
		t.Fatal(err)
	}
	return rec
}

func csrfRequest(site, cookie, header string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", nil)
	req.Header.Set("Sec-Fetch-Site", site)
	req.AddCookie(&http.Cookie{Name: "escalator_csrf_token", Value: cookie})
	req.Header.Set(CSRFHeaderName, header)
	return req
}

type savedRequests struct {
	userID    string
	status    int
	errorCode string
	path      string
}

func (s *savedRequests) Save(_ context.Context, _, userID, _, path string, status, _ int, errorCode string) {
	s.userID = userID
	s.status = status
	s.path = path
	s.errorCode = errorCode
}

type tokenParser struct {
	userID string
	err    error
}

func (p tokenParser) Parse(string) (string, int, error) {
	return p.userID, 1, p.err
}

type refreshLookup struct {
	userID string
	err    error
}

func (r refreshLookup) FindUserIDByHash(context.Context, string) (string, error) {
	return r.userID, r.err
}

type limitTaker struct {
	allowed bool
	err     error
	key     string
}

func (t *limitTaker) Take(_ context.Context, key string, _ int, _ float64) (bool, error) {
	t.key = key
	return t.allowed, t.err
}

type limitLog struct {
	details string
}

func (l *limitLog) Record(_ context.Context, _, _, _, _, details string) {
	l.details = details
}

type secretHash struct{}

func (secretHash) New() (string, string, error) { return "", "", nil }
func (secretHash) Hash(raw string) string       { return "hash:" + raw }

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("読めない") }
