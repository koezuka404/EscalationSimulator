package controller

import (
	"errors"
	"net/http"

	"github.com/labstack/echo/v4"

	"escalator/rule"
)

// 担当者の稼働の切り替えを受け持つ
type AgentAPI struct {
	status changeAgentStatusUsecase
}

func NewAgentAPI(status changeAgentStatusUsecase) *AgentAPI {
	return &AgentAPI{status: status}
}

// 稼働の切り替えを受ける
// 本文の user_id が空なら、ログインしている本人の稼働を変える
// 成功したときは 200 と、切り替えたあとの稼働を返す
func (a *AgentAPI) Update(c echo.Context) error {
	var body agentStatusJSON
	if err := c.Bind(&body); err != nil {
		return c.JSON(http.StatusBadRequest, messageJSON{Message: "送られた内容を読み取れませんでした。待機中か離席を選んでください"})
	}
	status, err := a.status.Execute(c.Request().Context(), accessToken(c), body.UserID, body.Status)
	if err != nil {
		return writeAgentStatusError(c, err)
	}
	//内部の稼働は型なので、画面へ返すときは文字列にする
	return c.JSON(http.StatusOK, agentStatusJSON{UserID: status.UserID, Status: string(status.Status)})
}

// 稼働の切り替えで画面が送り、結果としても返す JSON
// user_id は空のことがあるので、空なら JSON から省く
type agentStatusJSON struct {
	UserID string `json:"user_id,omitempty"`
	Status string `json:"status"`
}

// 稼働切り替えの失敗を、画面が分かる HTTP の状態に分ける
func writeAgentStatusError(c echo.Context, err error) error {
	switch {
	//ログインしていないので 401
	case errors.Is(err, rule.ErrUnauthenticated):
		return c.JSON(http.StatusUnauthorized, messageJSON{Message: err.Error()})
	//担当者以外、または他人の稼働を変えようとした。許されない操作なので 403
	case errors.Is(err, rule.ErrAvailabilityRole),
		errors.Is(err, rule.ErrAvailabilityOthers):
		return c.JSON(http.StatusForbidden, messageJSON{Message: err.Error()})
	//指定した利用者か、その人に関係する顧客が見つからないので 404
	case errors.Is(err, rule.ErrUserNotFound),
		errors.Is(err, rule.ErrCustomerNotFound):
		return c.JSON(http.StatusNotFound, messageJSON{Message: err.Error()})
	//今の稼働では待機中にできない。今の状態とぶつかるので 409
	case errors.Is(err, rule.ErrCannotBecomeAvailable):
		return c.JSON(http.StatusConflict, messageJSON{Message: err.Error()})
	//稼働の値が違う、または画面から選べない状態を送った。送り直しで直せるので 400
	case errors.Is(err, rule.ErrInvalidAvailability),
		errors.Is(err, rule.ErrAvailabilityOfflineOnly):
		return c.JSON(http.StatusBadRequest, messageJSON{Message: err.Error()})
	default:
		return c.JSON(http.StatusInternalServerError, messageJSON{Message: "稼働を切り替えられませんでした。しばらくしてから、もう一度試してください"})
	}
}
