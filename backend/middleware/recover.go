package middleware

import (
	"log"
	"net/http"
	"runtime/debug"

	"github.com/labstack/echo/v4"
)

// 操作の途中で止まったとき、画面には短い説明だけを返す
// プログラムが想定外に落ちても、サーバ全体は止めない
func Recover() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) (err error) {
			defer func() {
				recovered := recover()
				//落ちていなければ、何もしない
				if recovered == nil {
					return
				}
				//原因は画面には出さず、操作の番号と一緒にログへ残す
				log.Printf("操作の途中で止まったため、結果を返せませんでした 番号=%s: %v\n%s", RequestIDFrom(c), recovered, debug.Stack())
				//すでに画面へ書き始めているときは、別の JSON を重ねて返せない
				if c.Response().Committed {
					return
				}
				//想定外の失敗なので 500 を返す
				err = c.JSON(http.StatusInternalServerError, map[string]string{
					"message": "操作を完了できませんでした。しばらくしてから、もう一度試してください",
				})
			}()
			return next(c)
		}
	}
}
