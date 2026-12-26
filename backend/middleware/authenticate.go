package middleware

import (
	"context"
	"net/http"

	"github.com/labstack/echo/v4"

	"escalator/entity"
	"escalator/httpx"
	"escalator/rule"
)

// ログイン用トークンから利用者を確かめ、通らなければ先へ進まない
// 通らないときは 401 を返し、本来の処理は呼ばない
func RequireLogin(lookup func(context.Context, string) (entity.User, error)) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			//Authorization からトークンだけを取り出し、その人を探す
			if _, err := lookup(c.Request().Context(), httpx.BearerToken(c.Request().Header.Get("Authorization"))); err != nil {
				return c.JSON(http.StatusUnauthorized, map[string]string{
					"message": rule.ErrUnauthenticated.Error(),
				})
			}
			return next(c)
		}
	}
}
