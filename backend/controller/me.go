package controller

import (
	"errors"
	"net/http"

	"github.com/labstack/echo/v4"

	"escalator/rule"
)

// 今ログインしている人を返す窓口
type MeAPI struct {
	current currentUserUsecase
}

func NewMeAPI(current currentUserUsecase) *MeAPI {
	return &MeAPI{current: current}
}

// 今ログインしている人を返す
// 成功したときは 200 と、その利用者の JSON を返す
func (a *MeAPI) Show(c echo.Context) error {
	user, err := a.current.Execute(c.Request().Context(), accessToken(c))
	if err != nil {
		//トークンが無い、期限切れ、無効、のときはログインし直してもらうので 401
		if errors.Is(err, rule.ErrUnauthenticated) {
			return c.JSON(http.StatusUnauthorized, messageJSON{Message: err.Error()})
		}
		//上以外の失敗は、利用者の確認そのものができなかったので 500
		return c.JSON(http.StatusInternalServerError, messageJSON{Message: "ログイン中の利用者を確認できませんでした。もう一度ログインしてください"})
	}
	return c.JSON(http.StatusOK, toUserJSON(user))
}
