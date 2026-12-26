package middleware

import (
	"strings"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
)

const RequestIDHeader = "X-Request-ID"

const requestIDKey = "request_id"

// 操作ごとに番号を付け、応答にも載せる
// あとからログを探すとき、同じ操作の記録をこの番号でつなぐ
func RequestID() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			id := strings.TrimSpace(c.Request().Header.Get(RequestIDHeader))
			//画面が付けた番号が使えない形なら、サーバ側で新しい番号を作る
			if !acceptableRequestID(id) {
				id = uuid.NewString()
			}
			c.Set(requestIDKey, id)
			c.Response().Header().Set(RequestIDHeader, id)
			return next(c)
		}
	}
}

// この操作に付けた番号を返す
// まだ付けていなければ空文字
func RequestIDFrom(c echo.Context) string {
	id, _ := c.Get(requestIDKey).(string)
	return id
}

// 画面から届いた番号を、そのまま使ってよいか確かめる
// 空、長すぎる、英数字と - _ . 以外が入っている、のときは使わない
func acceptableRequestID(id string) bool {
	if id == "" || len(id) > 80 {
		return false
	}
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= 'A' && r <= 'Z':
		case r >= '0' && r <= '9':
		case r == '-' || r == '_' || r == '.':
		default:
			return false
		}
	}
	return true
}
