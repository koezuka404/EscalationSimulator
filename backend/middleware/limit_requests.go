package middleware

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"

	"github.com/labstack/echo/v4"

	"escalator/entity"
	"escalator/httpx"
	"escalator/port"
)

const (
	tooManyMessage = "短い時間に同じ操作が続いたため、今は受け付けられません。時間を空けてから、もう一度試してください"
	checkMessage   = "回数を確認できませんでした。しばらくしてから、もう一度試してください"
)

// 指定した鍵について、今この操作を受けてよいかを数える口
type Taker interface {
	Take(ctx context.Context, key string, capacity int, perSecond float64) (bool, error)
}

// 回数を超えた操作を、あとから見られる場所へ残す口
type OperationLog interface {
	Record(ctx context.Context, userID, action, targetType, targetID, details string)
}

// 操作の回数を数えるための道具
type Limiter struct {
	taker       Taker
	tokens      port.TokenVerifier
	secrets     port.SecretTokens
	refreshName string
	userByHash  func(context.Context, string) (string, error)
	operations  OperationLog
}

type messageBody struct {
	Message string `json:"message"`
}

// 回数を数える準備をする
func NewLimiter(taker Taker, tokens port.TokenVerifier, secrets port.SecretTokens, refreshCookie string, userByHash func(context.Context, string) (string, error), operations OperationLog) *Limiter {
	return &Limiter{
		taker:       taker,
		tokens:      tokens,
		secrets:     secrets,
		operations:  operations,
		refreshName: refreshCookie,
		userByHash:  userByHash,
	}
}

// 会員登録を、接続元ごとに数える
// 同じ接続元から、続けて 3 回まで。そのあとは 1 時間に 3 回の速さで戻る
func (l *Limiter) Register(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		return l.decide(c, next, "register:"+clientIP(c.Request()), "", "会員登録", 3, 3.0/3600)
	}
}

// ログインを、接続元とアカウントごとに数える
// 同じ組み合わせで、続けて 5 回まで。そのあとは 1 分に 1 回の速さで戻る
func (l *Limiter) Login(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		return l.decide(c, next, "login:"+clientIP(c.Request())+":"+loginEmail(c), "", "ログイン", 5, 1.0/60)
	}
}

// ログイン用トークンの再発行を、利用者ごとに数える
// Cookie が無い、または利用者が分からないときは、回数を数えずに先へ進める
func (l *Limiter) Refresh(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		raw := cookieValue(c, l.refreshName)
		if raw == "" {
			return next(c)
		}
		//Cookie の値そのものではなく、ハッシュにしてから利用者を探す
		userID, err := l.userByHash(c.Request().Context(), l.secrets.Hash(raw))
		if err != nil {
			//回数を確かめられないときは、受け付けてよいか判断できないので 500
			return c.JSON(http.StatusInternalServerError, messageBody{Message: checkMessage})
		}
		if userID == "" {
			return next(c)
		}
		//同じ利用者で、続けて 10 回まで。そのあとは 1 分に 5 回の速さで戻る
		return l.decide(c, next, "refresh:"+userID, userID, "再発行", 10, 5.0/60)
	}
}

// 起票を、利用者ごとに数える
// 同じ利用者で、続けて 10 回まで。そのあとは 1 分に 5 回の速さで戻る
func (l *Limiter) CreateTicket(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		return l.forUser(c, next, "ticket", "起票", 10, 5.0/60)
	}
}

// 次のチケットの引き取りを、利用者ごとに数える
// 同じ利用者で、続けて 10 回まで。そのあとは 1 分に 5 回の速さで戻る
func (l *Limiter) Claim(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		return l.forUser(c, next, "claim", "引き取り", 10, 5.0/60)
	}
}

// 緊急度の変更を、利用者ごとに数える
// 同じ利用者で、続けて 10 回まで。そのあとは 1 分に 5 回の速さで戻る
func (l *Limiter) ChangeSeverity(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		return l.forUser(c, next, "severity", "緊急度の変更", 10, 5.0/60)
	}
}

// デモの開始を、利用者ごとに数える
// 同じ利用者で、続けて 3 回まで。そのあとは 10 分に 3 回の速さで戻る
func (l *Limiter) StartDemo(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		return l.forUser(c, next, "demo", "デモの開始", 3, 3.0/600)
	}
}

// ログイン用トークンから利用者を取り、その人ごとに回数を数える
// トークンが無い、読めない、のときは回数を数えずに先へ進める
// ログインの確認は、このあとの処理が行う
func (l *Limiter) forUser(c echo.Context, next echo.HandlerFunc, name, details string, capacity int, perSecond float64) error {
	header := c.Request().Header.Get("Authorization")
	raw := httpx.BearerToken(header)
	if raw == "" {
		return next(c)
	}
	userID, _, err := l.tokens.Parse(raw)
	if err != nil || userID == "" {
		return next(c)
	}
	return l.decide(c, next, name+":"+userID, userID, details, capacity, perSecond)
}

// 回数を1つ使い、受けてよければ本来の処理へ進む
func (l *Limiter) decide(c echo.Context, next echo.HandlerFunc, key, userID, details string, capacity int, perSecond float64) error {
	allowed, err := l.taker.Take(c.Request().Context(), key, capacity, perSecond)
	if err != nil {
		//回数を確かめられないときは、受け付けてよいか判断できないので 500
		return c.JSON(http.StatusInternalServerError, messageBody{Message: checkMessage})
	}
	if !allowed {
		if l.operations != nil {
			l.operations.Record(c.Request().Context(), userID, entity.AuditRateLimited, "limit", "", details)
		}
		//短い時間に同じ操作が続いたので 429
		return c.JSON(http.StatusTooManyRequests, messageBody{Message: tooManyMessage})
	}
	return next(c)
}

// ログインの本文からメールアドレスを取り出す
// 本文は一度読むと空になるので、読んだあと元に戻して、このあとのログイン処理が読めるようにする
func loginEmail(c echo.Context) string {
	body, err := io.ReadAll(c.Request().Body)
	c.Request().Body = io.NopCloser(bytes.NewReader(body))
	if err != nil {
		return ""
	}
	var payload struct {
		Email string `json:"email"`
	}
	if json.Unmarshal(body, &payload) != nil {
		return ""
	}
	//大文字と小文字、前後の空白の違いで、別人として数えないようにする
	return strings.ToLower(strings.TrimSpace(payload.Email))
}

// 指定した名前の Cookie の値を返す
// 無ければ空文字
func cookieValue(c echo.Context, name string) string {
	cookie, err := c.Cookie(name)
	if err != nil {
		return ""
	}
	return cookie.Value
}

// プロキシが足した接続元を返す
// X-Forwarded-For があるときは、いちばん右の住所を使う
// 右端は、このサーバの直前のプロキシが足した値なので、途中で書き換えられにくい
func clientIP(r *http.Request) string {
	if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
		parts := strings.Split(forwarded, ",")
		last := strings.TrimSpace(parts[len(parts)-1])
		if ip := net.ParseIP(last); ip != nil {
			return ip.String()
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
