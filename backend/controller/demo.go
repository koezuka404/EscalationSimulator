package controller

import (
	"errors"
	"net/http"

	"github.com/labstack/echo/v4"

	"escalator/entity"
	"escalator/rule"
)

// デモの開始と停止を受け持つ
type DemoAPI struct {
	demo runDemoUsecase
}

func NewDemoAPI(demo runDemoUsecase) *DemoAPI {
	return &DemoAPI{demo: demo}
}

// デモの開始を受ける
// チケットはすぐ全部作らず、裏で順に作るので、受け付けた印として 202 を返す
func (a *DemoAPI) Start(c echo.Context) error {
	var body startDemoJSON
	if err := c.Bind(&body); err != nil {
		return c.JSON(http.StatusBadRequest, messageJSON{Message: "送られた内容を読み取れませんでした。作る件数、間隔、出方を入力してください"})
	}
	run, err := a.demo.Start(c.Request().Context(), accessToken(c), body.Count, body.IntervalSeconds, body.Distribution)
	if err != nil {
		return writeDemoError(c, err, "デモを始められませんでした。しばらくしてから、もう一度試してください")
	}
	return c.JSON(http.StatusAccepted, toDemoJSON(run))
}

// デモの停止を受ける
// 止めたあとの状態をすぐ返すので 200
func (a *DemoAPI) Stop(c echo.Context) error {
	run, err := a.demo.Stop(c.Request().Context(), accessToken(c))
	if err != nil {
		return writeDemoError(c, err, "デモを止められませんでした。しばらくしてから、もう一度試してください")
	}
	return c.JSON(http.StatusOK, toDemoJSON(run))
}

// デモ開始で画面が送る JSON
// count は作る件数、interval_seconds は次の1件までの秒、distribution は緊急度の出方
type startDemoJSON struct {
	Count           int    `json:"count"`
	IntervalSeconds int    `json:"interval_seconds"`
	Distribution    string `json:"distribution"`
}

// デモの進み具合を画面へ返す JSON
type demoJSON struct {
	ID              string `json:"id"`
	TotalCount      int    `json:"total_count"`
	IntervalSeconds int    `json:"interval_seconds"`
	Distribution    string `json:"distribution"`
	Status          string `json:"status"`
	GeneratedCount  int    `json:"generated_count"`
}

// 内部のデモの記録を、画面が読む JSON の形に写す
// IntervalSec は JSON では interval_seconds という名前で出す
func toDemoJSON(run entity.DemoRun) demoJSON {
	return demoJSON{
		ID:              run.ID,
		TotalCount:      run.TotalCount,
		IntervalSeconds: run.IntervalSec,
		Distribution:    run.Distribution,
		Status:          run.Status,
		GeneratedCount:  run.GeneratedCount,
	}
}

// デモの開始と停止で共通の失敗を、画面が分かる HTTP の状態に分ける
// fallback は、開始か停止かで違う 500 の文
func writeDemoError(c echo.Context, err error, fallback string) error {
	switch {
	//ログインしていないので 401
	case errors.Is(err, rule.ErrUnauthenticated):
		return c.JSON(http.StatusUnauthorized, messageJSON{Message: err.Error()})
	//デモを動かせる権限がないので 403
	case errors.Is(err, rule.ErrForbidden):
		return c.JSON(http.StatusForbidden, messageJSON{Message: err.Error()})
	//件数、間隔、出方の値が違う。送り直しで直せるので 400
	case errors.Is(err, rule.ErrInvalidDemoCount),
		errors.Is(err, rule.ErrInvalidDemoInterval),
		errors.Is(err, rule.ErrInvalidDemoDistribution):
		return c.JSON(http.StatusBadRequest, messageJSON{Message: err.Error()})
	//申請者がいない、すでに動いている、動いていない、は今の状態とぶつかるので 409
	case errors.Is(err, rule.ErrDemoNeedsApplicant),
		errors.Is(err, rule.ErrDemoRunning),
		errors.Is(err, rule.ErrDemoNotRunning):
		return c.JSON(http.StatusConflict, messageJSON{Message: err.Error()})
	default:
		return c.JSON(http.StatusInternalServerError, messageJSON{Message: fallback})
	}
}
