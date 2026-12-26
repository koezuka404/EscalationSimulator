package controller

import (
	"net/http"

	"github.com/labstack/echo/v4"
)

// 起動確認の窓口。ログインは求めない
type HealthAPI struct {
	check checkHealthUsecase
}

func NewHealthAPI(check checkHealthUsecase) *HealthAPI {
	return &HealthAPI{check: check}
}

// データベースと待ち順の保存先が応答するかを返す
// どちらも応答すれば 200 と「動いています」を返す
// どちらかが応答しなければ、今は使えないので 503 を返す
func (a *HealthAPI) Show(c echo.Context) error {
	if err := a.check.Execute(c.Request().Context()); err != nil {
		return c.JSON(http.StatusServiceUnavailable, messageJSON{Message: err.Error()})
	}
	return c.JSON(http.StatusOK, messageJSON{Message: "動いています"})
}
