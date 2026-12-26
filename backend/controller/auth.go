package controller

import (
	"errors"
	"net/http"
	"time"

	"github.com/labstack/echo/v4"

	"escalator/entity"
	"escalator/rule"
)

// 会員登録、ログイン、ログアウト、ログイン用トークンの再発行を受け持つ
type AuthAPI struct {
	signUp            signUpUsecase
	logIn             logInUsecase
	logOut            logOutUsecase
	refresh           refreshUsecase
	refreshCookieName string
	csrfCookieName    string
	cookieSecure      bool
	refreshTTL        int
}

func NewAuthAPI(signUp signUpUsecase, logIn logInUsecase, logOut logOutUsecase, refresh refreshUsecase, refreshCookieName, csrfCookieName string, cookieSecure bool, refreshTTLSeconds int) *AuthAPI {
	return &AuthAPI{
		signUp:            signUp,
		logIn:             logIn,
		logOut:            logOut,
		refresh:           refresh,
		refreshCookieName: refreshCookieName,
		csrfCookieName:    csrfCookieName,
		cookieSecure:      cookieSecure,
		refreshTTL:        refreshTTLSeconds,
	}
}

// 会員登録を受ける
// 新しく作れたときは 201 と、作った利用者を返す
// この時点ではまだログインしていないので、Cookie は付けない
func (a *AuthAPI) Register(c echo.Context) error {
	var body registerJSON
	if err := c.Bind(&body); err != nil {
		return c.JSON(http.StatusBadRequest, messageJSON{Message: "送られた内容を読み取れませんでした。名前、メールアドレス、パスワードを入力してください"})
	}
	user, err := a.signUp.Execute(c.Request().Context(), body.Name, body.Email, body.Password)
	if err != nil {
		return writeSignUpError(c, err)
	}
	return c.JSON(http.StatusCreated, toUserJSON(user))
}

// ログインを受ける
// 成功したときは 200 と、ログイン用トークンと利用者を返す
// 再ログイン用トークンと確認用の印は Cookie に入れる
func (a *AuthAPI) Login(c echo.Context) error {
	var body loginJSON
	if err := c.Bind(&body); err != nil {
		return c.JSON(http.StatusBadRequest, messageJSON{Message: "送られた内容を読み取れませんでした。メールアドレスとパスワードを入力してください"})
	}
	result, err := a.logIn.Execute(c.Request().Context(), body.Email, body.Password)
	if err != nil {
		return writeLoginError(c, err)
	}
	//再ログイン用トークンは HttpOnly にして、画面のスクリプトから読めないようにする
	c.SetCookie(sessionCookie(a.refreshCookieName, result.RefreshToken, a.refreshTTL, true, a.cookieSecure))
	//確認用の印は、画面がヘッダーへ写して送る必要があるので HttpOnly にしない
	c.SetCookie(sessionCookie(a.csrfCookieName, result.CSRFToken, a.refreshTTL, false, a.cookieSecure))
	//expires_in は、画面が「あと何秒で切れるか」を使えるように、期限までの秒数にする
	return c.JSON(http.StatusOK, loginResponseJSON{
		AccessToken: result.AccessToken,
		ExpiresIn:   int(time.Until(result.ExpiresAt).Seconds()),
		User:        toUserJSON(result.User),
	})
}

// ログアウトを受ける
// Cookie が無くても、画面側のログイン状態は終わらせるので成功として返す
func (a *AuthAPI) Logout(c echo.Context) error {
	refreshToken := ""
	//再ログイン用の Cookie があれば、その値でサーバ側のログインも無効にする
	if cookie, err := c.Cookie(a.refreshCookieName); err == nil {
		refreshToken = cookie.Value
	}
	if err := a.logOut.Execute(c.Request().Context(), refreshToken); err != nil {
		return c.JSON(http.StatusInternalServerError, messageJSON{Message: "ログアウトできませんでした。しばらくしてから、もう一度試してください"})
	}
	//MaxAge を -1 にすると、ブラウザはその Cookie をすぐ捨てる
	c.SetCookie(sessionCookie(a.refreshCookieName, "", -1, true, a.cookieSecure))
	c.SetCookie(sessionCookie(a.csrfCookieName, "", -1, false, a.cookieSecure))
	return c.JSON(http.StatusOK, messageJSON{Message: "ログアウトしました"})
}

// ログイン用トークンの再発行を受ける
// 本文ではなく、Cookie に入っている再ログイン用トークンを使う
// 成功したときは 200 と、新しいログイン用トークンを返す
func (a *AuthAPI) Refresh(c echo.Context) error {
	refreshToken := ""
	if cookie, err := c.Cookie(a.refreshCookieName); err == nil {
		refreshToken = cookie.Value
	}
	result, err := a.refresh.Execute(c.Request().Context(), refreshToken)
	if err != nil {
		return writeRefreshError(c, a, err)
	}
	//古い Cookie を新しい値で上書きする
	c.SetCookie(sessionCookie(a.refreshCookieName, result.RefreshToken, a.refreshTTL, true, a.cookieSecure))
	c.SetCookie(sessionCookie(a.csrfCookieName, result.CSRFToken, a.refreshTTL, false, a.cookieSecure))
	//expires_in は、画面が「あと何秒で切れるか」を使えるように、期限までの秒数にする
	return c.JSON(http.StatusOK, loginResponseJSON{
		AccessToken: result.AccessToken,
		ExpiresIn:   int(time.Until(result.ExpiresAt).Seconds()),
		User:        toUserJSON(result.User),
	})
}

// 会員登録と担当者登録で画面が送る JSON
type registerJSON struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

// ログインで画面が送る JSON
type loginJSON struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// ログインと再発行の成功時に返す JSON
// expires_in は、ログイン用トークンがあと何秒使えるか
type loginResponseJSON struct {
	AccessToken string   `json:"access_token"`
	ExpiresIn   int      `json:"expires_in"`
	User        userJSON `json:"user"`
}

// 画面へ返す利用者1件。パスワードは入れない
type userJSON struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Email      string `json:"email"`
	Role       string `json:"role"`
	CustomerID string `json:"customer_id"`
	Status     string `json:"status"`
}

// 内部の利用者を、画面が読む JSON の形に写す
// Role と Status は内部の型なので、文字列にしてから入れる
func toUserJSON(user entity.User) userJSON {
	return userJSON{
		ID:         user.ID,
		Name:       user.Name,
		Email:      user.Email,
		Role:       string(user.Role),
		CustomerID: user.CustomerID,
		Status:     string(user.Status),
	}
}

// 会員登録の失敗を、画面が分かる HTTP の状態に分ける
func writeSignUpError(c echo.Context, err error) error {
	switch {
	//名前、メール、パスワードの形が違う。送り直しで直せるので 400
	case errors.Is(err, rule.ErrInvalidUserName),
		errors.Is(err, rule.ErrInvalidEmail),
		errors.Is(err, rule.ErrInvalidPassword):
		return c.JSON(http.StatusBadRequest, messageJSON{Message: err.Error()})
	//同じメールがすでに使われている。今の状態とぶつかるので 409
	case errors.Is(err, rule.ErrEmailTaken):
		return c.JSON(http.StatusConflict, messageJSON{Message: err.Error()})
	default:
		return c.JSON(http.StatusInternalServerError, messageJSON{Message: "登録できませんでした。しばらくしてから、もう一度試してください"})
	}
}

// 再発行の失敗を、画面が分かる HTTP の状態に分ける
func writeRefreshError(c echo.Context, api *AuthAPI, err error) error {
	if errors.Is(err, rule.ErrInvalidRefresh) {
		//使えない印が残っていると、次も同じ失敗になるので Cookie を消す
		c.SetCookie(sessionCookie(api.refreshCookieName, "", -1, true, api.cookieSecure))
		c.SetCookie(sessionCookie(api.csrfCookieName, "", -1, false, api.cookieSecure))
		//ログインし直してもらうので 401
		return c.JSON(http.StatusUnauthorized, messageJSON{Message: err.Error()})
	}
	return c.JSON(http.StatusInternalServerError, messageJSON{Message: "ログインを延長できませんでした。もう一度ログインしてください"})
}

// ログインの失敗を、画面が分かる HTTP の状態に分ける
func writeLoginError(c echo.Context, err error) error {
	switch {
	//メールかパスワードが違う。誰であるか確かめられなかったので 401
	case errors.Is(err, rule.ErrLoginFailed):
		return c.JSON(http.StatusUnauthorized, messageJSON{Message: err.Error()})
	//失敗が続いて止まっている。今は受け付けないので 429
	case errors.Is(err, rule.ErrLoginLocked):
		return c.JSON(http.StatusTooManyRequests, messageJSON{Message: err.Error()})
	default:
		return c.JSON(http.StatusInternalServerError, messageJSON{Message: "ログインできませんでした。しばらくしてから、もう一度試してください"})
	}
}

// ログイン用の Cookie を1つ作る
// Path を / にして、どの画面の操作でも同じ Cookie が付くようにする
// SameSite を Lax にして、別のサイトからの POST では Cookie が付かないようにする
func sessionCookie(name, value string, maxAge int, httpOnly, secure bool) *http.Cookie {
	return &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: httpOnly,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	}
}
