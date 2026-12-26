package controller

import (
	"errors"
	"net/http"

	"github.com/labstack/echo/v4"

	"escalator/rule"
)

// 利用者の一覧、担当者の登録、停止、再開、削除、役割の変更を受け持つ
type UserAPI struct {
	link    linkApplicantUsecase
	create  createAgentUsecase
	list    listUsersUsecase
	suspend suspendUserUsecase
	resume  resumeUserUsecase
	remove  deleteUserUsecase
	role    changeRoleUsecase
}

func NewUserAPI(link linkApplicantUsecase, create createAgentUsecase, list listUsersUsecase, suspend suspendUserUsecase, resume resumeUserUsecase, remove deleteUserUsecase, role changeRoleUsecase) *UserAPI {
	return &UserAPI{link: link, create: create, list: list, suspend: suspend, resume: resume, remove: remove, role: role}
}

// 利用者の一覧を返す
// 成功したときは 200 と、利用者を並べた配列を返す
func (a *UserAPI) List(c echo.Context) error {
	users, err := a.list.Execute(c.Request().Context(), accessToken(c))
	if err != nil {
		return writeListUsersError(c, err)
	}
	//件数が 0 でも null ではなく空の配列を返すため、先に空の入れ物を作る
	body := make([]userJSON, 0, len(users))
	for _, user := range users {
		body = append(body, toUserJSON(user))
	}
	return c.JSON(http.StatusOK, body)
}

// 担当者の登録を受ける
// 新しく作れたときは 201 と、作った担当者を返す
func (a *UserAPI) CreateAgent(c echo.Context) error {
	var body registerJSON
	//JSON が読めないときは、中身を確かめずに 400 を返す
	if err := c.Bind(&body); err != nil {
		return c.JSON(http.StatusBadRequest, messageJSON{Message: "送られた内容を読み取れませんでした。名前、メールアドレス、パスワードを入力してください"})
	}
	user, err := a.create.Execute(c.Request().Context(), accessToken(c), body.Name, body.Email, body.Password)
	if err != nil {
		return writeCreateAgentError(c, err)
	}
	return c.JSON(http.StatusCreated, toUserJSON(user))
}

// 申請者を顧客に結びつける
// URL の id が申請者、本文の customer_id が結びつける顧客
// 成功したときは 200 と、結びつけたあとの利用者を返す
func (a *UserAPI) LinkCustomer(c echo.Context) error {
	var body linkCustomerJSON
	if err := c.Bind(&body); err != nil {
		return c.JSON(http.StatusBadRequest, messageJSON{Message: "送られた内容を読み取れませんでした。結びつける顧客を選んでください"})
	}
	user, err := a.link.Execute(c.Request().Context(), accessToken(c), c.Param("id"), body.CustomerID)
	if err != nil {
		return writeLinkError(c, err)
	}
	return c.JSON(http.StatusOK, toUserJSON(user))
}

// 利用者の停止を受ける
// URL の id が止める相手。成功したときは 200 と、停止したあとの利用者を返す
func (a *UserAPI) Suspend(c echo.Context) error {
	user, err := a.suspend.Execute(c.Request().Context(), accessToken(c), c.Param("id"))
	if err != nil {
		return writeSuspendError(c, err)
	}
	return c.JSON(http.StatusOK, toUserJSON(user))
}

// 利用者を利用中に戻す
// URL の id が戻す相手。成功したときは 200 と、戻したあとの利用者を返す
func (a *UserAPI) Resume(c echo.Context) error {
	user, err := a.resume.Execute(c.Request().Context(), accessToken(c), c.Param("id"))
	if err != nil {
		return writeResumeError(c, err)
	}
	return c.JSON(http.StatusOK, toUserJSON(user))
}

// 利用者の削除を受ける
// URL の id が消す相手。成功したときは 200 と、削除したあとの利用者を返す
func (a *UserAPI) Delete(c echo.Context) error {
	user, err := a.remove.Execute(c.Request().Context(), accessToken(c), c.Param("id"))
	if err != nil {
		return writeDeleteError(c, err)
	}
	return c.JSON(http.StatusOK, toUserJSON(user))
}

// 利用者の役割の変更を受ける
// URL の id が変える相手。本文の role が新しい役割で、申請者にするときは customer_id も使う
// 成功したときは 200 と、変えたあとの利用者を返す
func (a *UserAPI) ChangeRole(c echo.Context) error {
	var body changeRoleJSON
	if err := c.Bind(&body); err != nil {
		return c.JSON(http.StatusBadRequest, messageJSON{Message: "送られた内容を読み取れませんでした。役割を選んでください"})
	}
	user, err := a.role.Execute(c.Request().Context(), accessToken(c), c.Param("id"), body.Role, body.CustomerID)
	if err != nil {
		return writeRoleError(c, err)
	}
	return c.JSON(http.StatusOK, toUserJSON(user))
}

// 役割変更で画面が送る JSON
// 申請者にするときだけ customer_id が必要になる
type changeRoleJSON struct {
	Role       string `json:"role"`
	CustomerID string `json:"customer_id"`
}

// 顧客との結びつけで画面が送る JSON
type linkCustomerJSON struct {
	CustomerID string `json:"customer_id"`
}

// 担当者登録の失敗を、画面が分かる HTTP の状態に分ける
func writeCreateAgentError(c echo.Context, err error) error {
	switch {
	//ログインしていない人には、登録をさせないので 401
	case errors.Is(err, rule.ErrUnauthenticated):
		return c.JSON(http.StatusUnauthorized, messageJSON{Message: err.Error()})
	//ログインはしているが管理者ではないので 403
	case errors.Is(err, rule.ErrForbidden):
		return c.JSON(http.StatusForbidden, messageJSON{Message: err.Error()})
	//名前、メール、パスワードの形が違う。送り直しで直せるので 400
	case errors.Is(err, rule.ErrInvalidUserName),
		errors.Is(err, rule.ErrInvalidEmail),
		errors.Is(err, rule.ErrInvalidPassword):
		return c.JSON(http.StatusBadRequest, messageJSON{Message: err.Error()})
	//同じメールがすでに使われている。今の状態とぶつかるので 409
	case errors.Is(err, rule.ErrEmailTaken):
		return c.JSON(http.StatusConflict, messageJSON{Message: err.Error()})
	default:
		//上のどれにも当てはまらない失敗は、サーバ側の問題として 500
		return c.JSON(http.StatusInternalServerError, messageJSON{Message: "担当者を登録できませんでした。しばらくしてから、もう一度試してください"})
	}
}

// 利用者一覧の失敗を、画面が分かる HTTP の状態に分ける
func writeListUsersError(c echo.Context, err error) error {
	switch {
	//ログインしていないので 401
	case errors.Is(err, rule.ErrUnauthenticated):
		return c.JSON(http.StatusUnauthorized, messageJSON{Message: err.Error()})
	//一覧を見られる権限がないので 403
	case errors.Is(err, rule.ErrForbidden):
		return c.JSON(http.StatusForbidden, messageJSON{Message: err.Error()})
	default:
		return c.JSON(http.StatusInternalServerError, messageJSON{Message: "利用者の一覧をまとめられませんでした。しばらくしてから、もう一度試してください"})
	}
}

// 顧客との結びつけの失敗を、画面が分かる HTTP の状態に分ける
func writeLinkError(c echo.Context, err error) error {
	switch {
	//ログインしていないので 401
	case errors.Is(err, rule.ErrUnauthenticated):
		return c.JSON(http.StatusUnauthorized, messageJSON{Message: err.Error()})
	//権限がない、または相手が申請者ではない。操作そのものが許されないので 403
	case errors.Is(err, rule.ErrForbidden), errors.Is(err, rule.ErrNotApplicant):
		return c.JSON(http.StatusForbidden, messageJSON{Message: err.Error()})
	//指定した利用者か顧客が見つからないので 404
	case errors.Is(err, rule.ErrUserNotFound), errors.Is(err, rule.ErrCustomerNotFound):
		return c.JSON(http.StatusNotFound, messageJSON{Message: err.Error()})
	//結びつける顧客が選ばれていない。送り直しで直せるので 400
	case errors.Is(err, rule.ErrCustomerLink):
		return c.JSON(http.StatusBadRequest, messageJSON{Message: err.Error()})
	default:
		return c.JSON(http.StatusInternalServerError, messageJSON{Message: "申請者を顧客に結びつけられませんでした。しばらくしてから、もう一度試してください"})
	}
}

// 停止の失敗を、画面が分かる HTTP の状態に分ける
func writeSuspendError(c echo.Context, err error) error {
	switch {
	//ログインしていないので 401
	case errors.Is(err, rule.ErrUnauthenticated):
		return c.JSON(http.StatusUnauthorized, messageJSON{Message: err.Error()})
	//権限がない、または自分自身を止めようとした。許されない操作なので 403
	case errors.Is(err, rule.ErrForbidden), errors.Is(err, rule.ErrSuspendSelf):
		return c.JSON(http.StatusForbidden, messageJSON{Message: err.Error()})
	//止める相手が見つからないので 404
	case errors.Is(err, rule.ErrUserNotFound):
		return c.JSON(http.StatusNotFound, messageJSON{Message: err.Error()})
	//すでに止まっている。今の状態とぶつかるので 409
	case errors.Is(err, rule.ErrAlreadySuspended):
		return c.JSON(http.StatusConflict, messageJSON{Message: err.Error()})
	default:
		return c.JSON(http.StatusInternalServerError, messageJSON{Message: "利用者を停止できませんでした。しばらくしてから、もう一度試してください"})
	}
}

// 利用中に戻す失敗を、画面が分かる HTTP の状態に分ける
func writeResumeError(c echo.Context, err error) error {
	switch {
	//ログインしていないので 401
	case errors.Is(err, rule.ErrUnauthenticated):
		return c.JSON(http.StatusUnauthorized, messageJSON{Message: err.Error()})
	//権限がないので 403
	case errors.Is(err, rule.ErrForbidden):
		return c.JSON(http.StatusForbidden, messageJSON{Message: err.Error()})
	//戻す相手が見つからないので 404
	case errors.Is(err, rule.ErrUserNotFound):
		return c.JSON(http.StatusNotFound, messageJSON{Message: err.Error()})
	//すでに利用中。今の状態とぶつかるので 409
	case errors.Is(err, rule.ErrAlreadyActive):
		return c.JSON(http.StatusConflict, messageJSON{Message: err.Error()})
	default:
		return c.JSON(http.StatusInternalServerError, messageJSON{Message: "利用者を利用中に戻せませんでした。しばらくしてから、もう一度試してください"})
	}
}

// 削除の失敗を、画面が分かる HTTP の状態に分ける
func writeDeleteError(c echo.Context, err error) error {
	switch {
	//ログインしていないので 401
	case errors.Is(err, rule.ErrUnauthenticated):
		return c.JSON(http.StatusUnauthorized, messageJSON{Message: err.Error()})
	//権限がないので 403
	case errors.Is(err, rule.ErrForbidden):
		return c.JSON(http.StatusForbidden, messageJSON{Message: err.Error()})
	//消す相手が見つからないので 404
	case errors.Is(err, rule.ErrUserNotFound):
		return c.JSON(http.StatusNotFound, messageJSON{Message: err.Error()})
	//削除できるのは停止中の人だけ。今の状態とぶつかるので 409
	case errors.Is(err, rule.ErrDeleteOnlySuspended):
		return c.JSON(http.StatusConflict, messageJSON{Message: err.Error()})
	default:
		return c.JSON(http.StatusInternalServerError, messageJSON{Message: "利用者を削除できませんでした。しばらくしてから、もう一度試してください"})
	}
}

// 役割変更の失敗を、画面が分かる HTTP の状態に分ける
func writeRoleError(c echo.Context, err error) error {
	switch {
	//ログインしていないので 401
	case errors.Is(err, rule.ErrUnauthenticated):
		return c.JSON(http.StatusUnauthorized, messageJSON{Message: err.Error()})
	//権限がない、または自分の役割を変えようとした。許されない操作なので 403
	case errors.Is(err, rule.ErrForbidden), errors.Is(err, rule.ErrChangeOwnRole):
		return c.JSON(http.StatusForbidden, messageJSON{Message: err.Error()})
	//変える相手か、結びつける顧客が見つからないので 404
	case errors.Is(err, rule.ErrUserNotFound), errors.Is(err, rule.ErrCustomerNotFound):
		return c.JSON(http.StatusNotFound, messageJSON{Message: err.Error()})
	//役割の値が違う、または申請者なのに顧客が無い。送り直しで直せるので 400
	case errors.Is(err, rule.ErrInvalidRole), errors.Is(err, rule.ErrApplicantNeedsCustomer):
		return c.JSON(http.StatusBadRequest, messageJSON{Message: err.Error()})
	//今と同じ役割が送られた。今の状態とぶつかるので 409
	case errors.Is(err, rule.ErrRoleSame):
		return c.JSON(http.StatusConflict, messageJSON{Message: err.Error()})
	default:
		return c.JSON(http.StatusInternalServerError, messageJSON{Message: "役割を変えられませんでした。しばらくしてから、もう一度試してください"})
	}
}
