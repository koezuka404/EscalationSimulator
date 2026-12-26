package controller

import (
	"errors"
	"net/http"

	"github.com/labstack/echo/v4"

	"escalator/entity"
	"escalator/rule"
)

// 顧客の一覧、登録、更新を受け持つ
type CustomerAPI struct {
	customers customersUsecase
}

func NewCustomerAPI(customers customersUsecase) *CustomerAPI {
	return &CustomerAPI{customers: customers}
}

// 顧客の一覧を返す
// 成功したときは 200 と、顧客を並べた配列を返す
func (a *CustomerAPI) List(c echo.Context) error {
	customers, err := a.customers.List(c.Request().Context(), accessToken(c))
	if err != nil {
		return writeCustomerError(c, err)
	}
	//件数が 0 でも null ではなく空の配列を返す
	body := make([]customerJSON, 0, len(customers))
	for _, customer := range customers {
		body = append(body, toCustomerJSON(customer))
	}
	return c.JSON(http.StatusOK, body)
}

// 顧客の登録を受ける
// 新しく作れたときは 201 と、作った顧客を返す
func (a *CustomerAPI) Create(c echo.Context) error {
	//登録と更新で、画面が送る項目は同じなので同じ型で読む
	var body updateCustomerJSON
	if err := c.Bind(&body); err != nil {
		return c.JSON(http.StatusBadRequest, messageJSON{Message: "送られた内容を読み取れませんでした。顧客名、プラン、目標時間を入力してください"})
	}
	//JSON の plan は文字列なので、内部のプラン型に直してから渡す
	customer, err := a.customers.Create(c.Request().Context(), accessToken(c), body.Name, entity.Plan(body.Plan), body.SLAMinutes)
	if err != nil {
		return writeCustomerError(c, err)
	}
	return c.JSON(http.StatusCreated, toCustomerJSON(customer))
}

// 顧客の名前、プラン、目標時間を更新する
// URL の id が更新する顧客。成功したときは 200 と、更新したあとの顧客を返す
func (a *CustomerAPI) Update(c echo.Context) error {
	var body updateCustomerJSON
	if err := c.Bind(&body); err != nil {
		return c.JSON(http.StatusBadRequest, messageJSON{Message: "送られた内容を読み取れませんでした。顧客名、プラン、目標時間を入力してください"})
	}
	customer, err := a.customers.Update(
		c.Request().Context(),
		accessToken(c),
		c.Param("id"),
		body.Name,
		entity.Plan(body.Plan),
		body.SLAMinutes,
	)
	if err != nil {
		return writeCustomerError(c, err)
	}
	return c.JSON(http.StatusOK, toCustomerJSON(customer))
}

// 画面へ返す顧客1件
type customerJSON struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Plan       string `json:"plan"`
	SLAMinutes int    `json:"sla_minutes"`
}

// 登録と更新で画面が送る JSON
type updateCustomerJSON struct {
	Name       string `json:"name"`
	Plan       string `json:"plan"`
	SLAMinutes int    `json:"sla_minutes"`
}

// 失敗したときに画面へ返す短い説明
// 他の窓口でも同じ形を使う
type messageJSON struct {
	Message string `json:"message"`
}

// 内部の顧客を、画面が読む JSON の形に写す
// Plan は内部の型なので、文字列にしてから入れる
func toCustomerJSON(customer entity.Customer) customerJSON {
	return customerJSON{
		ID:         customer.ID,
		Name:       customer.Name,
		Plan:       string(customer.Plan),
		SLAMinutes: customer.SLAMinutes,
	}
}

// 顧客の一覧、登録、更新で共通の失敗を、画面が分かる HTTP の状態に分ける
func writeCustomerError(c echo.Context, err error) error {
	switch {
	//ログインしていないので 401
	case errors.Is(err, rule.ErrUnauthenticated):
		return c.JSON(http.StatusUnauthorized, messageJSON{Message: err.Error()})
	//顧客を扱える権限がないので 403
	case errors.Is(err, rule.ErrForbidden):
		return c.JSON(http.StatusForbidden, messageJSON{Message: err.Error()})
	//更新しようとした顧客が見つからないので 404
	case errors.Is(err, rule.ErrCustomerNotFound):
		return c.JSON(http.StatusNotFound, messageJSON{Message: err.Error()})
	//名前、プラン、目標時間の値が違う。送り直しで直せるので 400
	case errors.Is(err, rule.ErrInvalidCustomerName),
		errors.Is(err, rule.ErrInvalidPlan),
		errors.Is(err, rule.ErrInvalidSLAMinutes):
		return c.JSON(http.StatusBadRequest, messageJSON{Message: err.Error()})
	default:
		return c.JSON(http.StatusInternalServerError, messageJSON{Message: "顧客を保存できませんでした。しばらくしてから、もう一度試してください"})
	}
}
