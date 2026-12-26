package controller

import (
	"errors"
	"net/http"

	"github.com/labstack/echo/v4"

	"escalator/output"
	"escalator/rule"
)

// 管理者向けの現場の数字を返す窓口
type DashboardAPI struct {
	show showDashboardUsecase
}

func NewDashboardAPI(show showDashboardUsecase) *DashboardAPI {
	return &DashboardAPI{show: show}
}

// 管理者に現場の数字を返す
// 成功したときは 200 と、待ち件数や超過件数などをまとめた JSON を返す
func (a *DashboardAPI) Show(c echo.Context) error {
	numbers, err := a.show.Execute(c.Request().Context(), accessToken(c))
	if err != nil {
		return writeDashboardError(c, err)
	}
	return c.JSON(http.StatusOK, toDashboardJSON(numbers))
}

// ダッシュボードに出す数字。画面は snake_case の名前で読む
type dashboardJSON struct {
	WaitingCount                int `json:"waiting_count"`
	InProgressCount             int `json:"in_progress_count"`
	AverageHandleMinutes        int `json:"average_handle_minutes"`
	AverageFirstResponseMinutes int `json:"average_first_response_minutes"`
	OverdueCount                int `json:"overdue_count"`
	Overdue24hCount             int `json:"overdue_24h_count"`
	AvailableCount              int `json:"available_count"`
	BusyCount                   int `json:"busy_count"`
	OfflineCount                int `json:"offline_count"`
}

// 内部の集計結果を、画面が読む JSON の形に写す
func toDashboardJSON(numbers output.Dashboard) dashboardJSON {
	return dashboardJSON{
		WaitingCount:                numbers.WaitingCount,
		InProgressCount:             numbers.InProgressCount,
		AverageHandleMinutes:        numbers.AverageHandleMinutes,
		AverageFirstResponseMinutes: numbers.AverageFirstResponseMinutes,
		OverdueCount:                numbers.OverdueCount,
		Overdue24hCount:             numbers.Overdue24hCount,
		AvailableCount:              numbers.AvailableCount,
		BusyCount:                   numbers.BusyCount,
		OfflineCount:                numbers.OfflineCount,
	}
}

// ダッシュボードの失敗を、画面が分かる HTTP の状態に分ける
func writeDashboardError(c echo.Context, err error) error {
	switch {
	//ログインしていないので 401
	case errors.Is(err, rule.ErrUnauthenticated):
		return c.JSON(http.StatusUnauthorized, messageJSON{Message: err.Error()})
	//現場の数字を見られるのは管理者だけなので 403
	case errors.Is(err, rule.ErrForbidden):
		return c.JSON(http.StatusForbidden, messageJSON{Message: err.Error()})
	default:
		return c.JSON(http.StatusInternalServerError, messageJSON{Message: "現場の数字をまとめられませんでした。しばらくしてから、もう一度試してください"})
	}
}
