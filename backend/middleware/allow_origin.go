package middleware

import (
	"net/http"

	"github.com/labstack/echo/v4"
)

// 許可した画面からの通信だけ、ブラウザに通す
// 画面とサーバの住所が違うとき、ブラウザは先に許可を確かめる
func AllowOrigin(origin string) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			requestOrigin := c.Request().Header.Get("Origin")
			//設定した画面と同じ Origin のときだけ、ブラウザ向けの許可ヘッダーを付ける
			if origin != "" && requestOrigin == origin {
				header := c.Response().Header()
				header.Set("Access-Control-Allow-Origin", origin)
				//Cookie を付けた通信も許す
				header.Set("Access-Control-Allow-Credentials", "true")
				//同じ URL でも Origin によって応答が変わることを、途中の保存先に伝える
				header.Add("Vary", "Origin")
				header.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-CSRF-Token, X-Request-ID")
				header.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			}
			//ブラウザの事前確認は OPTIONS で来る
			//許可した画面からの確認なら、中身なしの 204 で答えて、本来の処理には進まない
			if c.Request().Method == http.MethodOptions && origin != "" && requestOrigin == origin {
				return c.NoContent(http.StatusNoContent)
			}
			return next(c)
		}
	}
}
