package middleware

import (
	"context"
	"log"
	"strconv"
	"time"

	"github.com/labstack/echo/v4"

	"escalator/httpx"
	"escalator/port"
)

// 受け付けた操作を、あとから見られる場所へ残す口
type RequestRecorder interface {
	Save(ctx context.Context, requestID, userID, method, path string, status, latencyMS int, errorCode string)
}

// 受け付けた操作の番号、経路、状態、かかった時間を残す
// 本来の処理が終わってから記録するので、失敗した操作も残る
func AccessLog(tokens port.TokenVerifier, records RequestRecorder) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			started := time.Now()
			err := next(c)
			status := c.Response().Status
			//状態がまだ書かれていないときは、成功の 200 として残す
			if status == 0 {
				status = 200
			}
			latency := time.Since(started).Truncate(time.Millisecond)
			log.Printf("受け付けました 番号=%s %s %s 状態=%d 経過=%s",
				RequestIDFrom(c),
				c.Request().Method,
				c.Request().URL.Path,
				status,
				latency,
			)
			if records != nil {
				//記録の保存が遅れても、画面への応答を長く待たせない
				saveCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				records.Save(saveCtx, RequestIDFrom(c), accessUserID(c, tokens), c.Request().Method, c.Request().URL.Path, status, int(latency.Milliseconds()), errorCode(status))
				cancel()
			}
			return err
		}
	}
}

// ログに残す利用者番号を、ログイン用トークンから取り出す
// トークンが無い、読めない、のときは空文字にして、誰の操作かは残さない
func accessUserID(c echo.Context, tokens port.TokenVerifier) string {
	raw := httpx.BearerToken(c.Request().Header.Get("Authorization"))
	if raw == "" || tokens == nil {
		return ""
	}
	userID, _, err := tokens.Parse(raw)
	if err != nil {
		return ""
	}
	return userID
}

// 失敗した操作だけ、状態の数字を失敗の種類として残す
// 400 未満は成功なので、失敗の種類は空にする
func errorCode(status int) string {
	if status < 400 {
		return ""
	}
	return strconv.Itoa(status)
}
