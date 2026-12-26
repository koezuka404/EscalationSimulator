package controller

import (
	"github.com/labstack/echo/v4"

	"escalator/httpx"
)

// リクエストの Authorization から、ログイン用トークンだけを取り出す
// ヘッダーが無い、または Bearer の形でないときは空文字になる
func accessToken(c echo.Context) string {
	return httpx.BearerToken(c.Request().Header.Get("Authorization"))
}
