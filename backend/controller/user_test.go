package controller

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"

	"escalator/entity"
	"escalator/rule"
)

func TestUserListReturnsUsers(t *testing.T) {
	list := &userList{users: []entity.User{managedUser(entity.RoleAgent, entity.StatusActive, "")}}
	rec := callUserList(t, list)
	body := responseUsers(t, rec)
	if rec.Code != http.StatusOK || len(body) != 1 || body[0] != managedUserJSON(entity.RoleAgent, entity.StatusActive, "") {
		t.Fatalf("利用者の一覧が違う: %d %+v", rec.Code, body)
	}
	if list.calls != 1 || list.token != "access-admin-1-1" || list.ctx == nil {
		t.Fatalf("一覧へ渡した内容が違う: %+v", list)
	}

	assertTicketErrors(t, func(err error) *httptest.ResponseRecorder {
		list.err = err
		return callUserList(t, list)
	}, []error{rule.ErrForbidden}, nil, nil, nil, "利用者の一覧をまとめられませんでした。しばらくしてから、もう一度試してください")
}

func TestUserCreateAgentRegistersAnAgent(t *testing.T) {
	create := &agentCreate{user: managedUser(entity.RoleAgent, entity.StatusActive, "")}
	rec := callUserCreate(t, create, `{"name":"担当者","email":"agent@example.com","password":"password1"}`)
	body := responseUser(t, rec)
	want := managedUserJSON(entity.RoleAgent, entity.StatusActive, "")
	if rec.Code != http.StatusCreated || body != want {
		t.Fatalf("登録した担当者が違う: %d %+v", rec.Code, body)
	}
	if create.calls != 1 || create.token != "access-admin-1-1" || create.name != "担当者" || create.email != "agent@example.com" || create.password != "password1" || create.ctx == nil {
		t.Fatalf("登録へ渡した内容が違う: %+v", create)
	}

	rec = callUserCreate(t, create, "{")
	if rec.Code != http.StatusBadRequest || responseMessage(t, rec) != "送られた内容を読み取れませんでした。名前、メールアドレス、パスワードを入力してください" || create.calls != 1 {
		t.Fatalf("壊れた登録を受けている: %d %s calls=%d", rec.Code, rec.Body.String(), create.calls)
	}

	assertTicketErrors(t, func(err error) *httptest.ResponseRecorder {
		create.err = err
		return callUserCreate(t, create, `{"name":"担当者","email":"agent@example.com","password":"password1"}`)
	}, []error{rule.ErrForbidden}, nil, []error{rule.ErrInvalidUserName, rule.ErrInvalidEmail, rule.ErrInvalidPassword}, []error{rule.ErrEmailTaken}, "担当者を登録できませんでした。しばらくしてから、もう一度試してください")
}

func TestUserLinkCustomerConnectsAnApplicant(t *testing.T) {
	link := &applicantLink{user: managedUser(entity.RoleApplicant, entity.StatusActive, "customer-1")}
	rec := callUserLink(t, link, "user-1", `{"customer_id":"customer-1"}`)
	body := responseUser(t, rec)
	want := managedUserJSON(entity.RoleApplicant, entity.StatusActive, "customer-1")
	if rec.Code != http.StatusOK || body != want {
		t.Fatalf("結びつけた申請者が違う: %d %+v", rec.Code, body)
	}
	if link.calls != 1 || link.token != "access-admin-1-1" || link.userID != "user-1" || link.customerID != "customer-1" || link.ctx == nil {
		t.Fatalf("結び付けへ渡した内容が違う: %+v", link)
	}

	rec = callUserLink(t, link, "user-1", "{")
	if rec.Code != http.StatusBadRequest || responseMessage(t, rec) != "送られた内容を読み取れませんでした。結びつける顧客を選んでください" || link.calls != 1 {
		t.Fatalf("壊れた結び付けを受けている: %d %s calls=%d", rec.Code, rec.Body.String(), link.calls)
	}

	assertTicketErrors(t, func(err error) *httptest.ResponseRecorder {
		link.err = err
		return callUserLink(t, link, "user-1", `{"customer_id":"customer-1"}`)
	}, []error{rule.ErrForbidden, rule.ErrNotApplicant}, []error{rule.ErrUserNotFound, rule.ErrCustomerNotFound}, []error{rule.ErrCustomerLink}, nil, "申請者を顧客に結びつけられませんでした。しばらくしてから、もう一度試してください")
}

func TestUserChangeRoleReplacesTheRole(t *testing.T) {
	role := &roleChange{user: managedUser(entity.RoleApplicant, entity.StatusActive, "customer-1")}
	rec := callUserRole(t, role, "user-1", `{"role":"applicant","customer_id":"customer-1"}`)
	body := responseUser(t, rec)
	want := managedUserJSON(entity.RoleApplicant, entity.StatusActive, "customer-1")
	if rec.Code != http.StatusOK || body != want {
		t.Fatalf("役割を変えた利用者が違う: %d %+v", rec.Code, body)
	}
	if role.calls != 1 || role.token != "access-admin-1-1" || role.userID != "user-1" || role.role != "applicant" || role.customerID != "customer-1" || role.ctx == nil {
		t.Fatalf("役割変更へ渡した内容が違う: %+v", role)
	}

	rec = callUserRole(t, role, "user-1", "{")
	if rec.Code != http.StatusBadRequest || responseMessage(t, rec) != "送られた内容を読み取れませんでした。役割を選んでください" || role.calls != 1 {
		t.Fatalf("壊れた役割変更を受けている: %d %s calls=%d", rec.Code, rec.Body.String(), role.calls)
	}

	assertTicketErrors(t, func(err error) *httptest.ResponseRecorder {
		role.err = err
		return callUserRole(t, role, "user-1", `{"role":"applicant","customer_id":"customer-1"}`)
	}, []error{rule.ErrForbidden, rule.ErrChangeOwnRole}, []error{rule.ErrUserNotFound, rule.ErrCustomerNotFound}, []error{rule.ErrInvalidRole, rule.ErrApplicantNeedsCustomer}, []error{rule.ErrRoleSame}, "役割を変えられませんでした。しばらくしてから、もう一度試してください")
}

func TestUserSuspendStopsTheUser(t *testing.T) {
	suspend := &userCommand{user: managedUser(entity.RoleAgent, entity.StatusSuspended, "")}
	rec := callUserSuspend(t, suspend, "user-1", "")
	assertManagedUser(t, rec, http.StatusOK, entity.RoleAgent, entity.StatusSuspended, "")
	if suspend.calls != 1 || suspend.token != "access-admin-1-1" || suspend.userID != "user-1" || suspend.ctx == nil {
		t.Fatalf("停止へ渡した内容が違う: %+v", suspend)
	}
	rec = callUserSuspend(t, suspend, "user-1", "{")
	if rec.Code != http.StatusOK || suspend.calls != 2 {
		t.Fatalf("停止が本文を読んでいる: %d calls=%d", rec.Code, suspend.calls)
	}

	assertTicketErrors(t, func(err error) *httptest.ResponseRecorder {
		suspend.err = err
		return callUserSuspend(t, suspend, "user-1", "")
	}, []error{rule.ErrForbidden, rule.ErrSuspendSelf}, []error{rule.ErrUserNotFound}, nil, []error{rule.ErrAlreadySuspended}, "利用者を停止できませんでした。しばらくしてから、もう一度試してください")
}

func TestUserResumeRestoresTheUser(t *testing.T) {
	resume := &userCommand{user: managedUser(entity.RoleAgent, entity.StatusActive, "")}
	rec := callUserResume(t, resume, "user-1", "")
	assertManagedUser(t, rec, http.StatusOK, entity.RoleAgent, entity.StatusActive, "")
	if resume.calls != 1 || resume.token != "access-admin-1-1" || resume.userID != "user-1" || resume.ctx == nil {
		t.Fatalf("再開へ渡した内容が違う: %+v", resume)
	}
	rec = callUserResume(t, resume, "user-1", "{")
	if rec.Code != http.StatusOK || resume.calls != 2 {
		t.Fatalf("再開が本文を読んでいる: %d calls=%d", rec.Code, resume.calls)
	}

	assertTicketErrors(t, func(err error) *httptest.ResponseRecorder {
		resume.err = err
		return callUserResume(t, resume, "user-1", "")
	}, []error{rule.ErrForbidden}, []error{rule.ErrUserNotFound}, nil, []error{rule.ErrAlreadyActive}, "利用者を利用中に戻せませんでした。しばらくしてから、もう一度試してください")
}

func TestUserDeleteRemovesTheUser(t *testing.T) {
	remove := &userCommand{user: managedUser(entity.RoleAgent, entity.StatusDeleted, "")}
	rec := callUserDelete(t, remove, "user-1", "")
	assertManagedUser(t, rec, http.StatusOK, entity.RoleAgent, entity.StatusDeleted, "")
	if remove.calls != 1 || remove.token != "access-admin-1-1" || remove.userID != "user-1" || remove.ctx == nil {
		t.Fatalf("削除へ渡した内容が違う: %+v", remove)
	}
	rec = callUserDelete(t, remove, "user-1", "{")
	if rec.Code != http.StatusOK || remove.calls != 2 {
		t.Fatalf("削除が本文を読んでいる: %d calls=%d", rec.Code, remove.calls)
	}

	assertTicketErrors(t, func(err error) *httptest.ResponseRecorder {
		remove.err = err
		return callUserDelete(t, remove, "user-1", "")
	}, []error{rule.ErrForbidden}, []error{rule.ErrUserNotFound}, nil, []error{rule.ErrDeleteOnlySuspended}, "利用者を削除できませんでした。しばらくしてから、もう一度試してください")
}

func assertManagedUser(t *testing.T, rec *httptest.ResponseRecorder, status int, role entity.Role, account entity.AccountStatus, customerID string) {
	t.Helper()
	body := responseUser(t, rec)
	want := managedUserJSON(role, account, customerID)
	if rec.Code != status || body != want {
		t.Fatalf("利用者が違う: %d %+v", rec.Code, body)
	}
}

func managedUser(role entity.Role, status entity.AccountStatus, customerID string) entity.User {
	return entity.User{
		ID: "user-1", Name: "担当者", Email: "agent@example.com",
		Role: role, CustomerID: customerID, Status: status,
	}
}

func managedUserJSON(role entity.Role, status entity.AccountStatus, customerID string) userJSON {
	return userJSON{
		ID: "user-1", Name: "担当者", Email: "agent@example.com",
		Role: string(role), CustomerID: customerID, Status: string(status),
	}
}

func callUserList(t *testing.T, list *userList) *httptest.ResponseRecorder {
	t.Helper()
	return callUser(t, http.MethodGet, "/api/users", "", "", func(c echo.Context) error {
		return NewUserAPI(nil, nil, list, nil, nil, nil, nil).List(c)
	})
}

func callUserCreate(t *testing.T, create *agentCreate, body string) *httptest.ResponseRecorder {
	t.Helper()
	return callUser(t, http.MethodPost, "/api/users", "", body, func(c echo.Context) error {
		return NewUserAPI(nil, create, nil, nil, nil, nil, nil).CreateAgent(c)
	})
}

func callUserLink(t *testing.T, link *applicantLink, id, body string) *httptest.ResponseRecorder {
	t.Helper()
	return callUser(t, http.MethodPut, "/api/users/"+id+"/customer", id, body, func(c echo.Context) error {
		return NewUserAPI(link, nil, nil, nil, nil, nil, nil).LinkCustomer(c)
	})
}

func callUserRole(t *testing.T, role *roleChange, id, body string) *httptest.ResponseRecorder {
	t.Helper()
	return callUser(t, http.MethodPut, "/api/users/"+id+"/role", id, body, func(c echo.Context) error {
		return NewUserAPI(nil, nil, nil, nil, nil, nil, role).ChangeRole(c)
	})
}

func callUserSuspend(t *testing.T, suspend *userCommand, id, body string) *httptest.ResponseRecorder {
	t.Helper()
	return callUser(t, http.MethodPost, "/api/users/"+id+"/suspend", id, body, func(c echo.Context) error {
		return NewUserAPI(nil, nil, nil, suspend, nil, nil, nil).Suspend(c)
	})
}

func callUserResume(t *testing.T, resume *userCommand, id, body string) *httptest.ResponseRecorder {
	t.Helper()
	return callUser(t, http.MethodPost, "/api/users/"+id+"/resume", id, body, func(c echo.Context) error {
		return NewUserAPI(nil, nil, nil, nil, resume, nil, nil).Resume(c)
	})
}

func callUserDelete(t *testing.T, remove *userCommand, id, body string) *httptest.ResponseRecorder {
	t.Helper()
	return callUser(t, http.MethodDelete, "/api/users/"+id, id, body, func(c echo.Context) error {
		return NewUserAPI(nil, nil, nil, nil, nil, remove, nil).Delete(c)
	})
}

func callUser(t *testing.T, method, path, id, body string, handle func(echo.Context) error) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	}
	req.Header.Set("Authorization", "Bearer access-admin-1-1")
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	if id != "" {
		c.SetParamNames("id")
		c.SetParamValues(id)
	}
	if err := handle(c); err != nil {
		t.Fatal(err)
	}
	return rec
}

func responseUsers(t *testing.T, rec *httptest.ResponseRecorder) []userJSON {
	t.Helper()
	var body []userJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

type userList struct {
	users []entity.User
	err   error
	calls int
	token string
	ctx   context.Context
}

func (l *userList) Execute(ctx context.Context, authorization string) ([]entity.User, error) {
	l.calls++
	l.ctx = ctx
	l.token = authorization
	return l.users, l.err
}

type agentCreate struct {
	user     entity.User
	err      error
	calls    int
	token    string
	name     string
	email    string
	password string
	ctx      context.Context
}

func (a *agentCreate) Execute(ctx context.Context, authorization, name, email, password string) (entity.User, error) {
	a.calls++
	a.ctx = ctx
	a.token = authorization
	a.name = name
	a.email = email
	a.password = password
	return a.user, a.err
}

type applicantLink struct {
	user       entity.User
	err        error
	calls      int
	token      string
	userID     string
	customerID string
	ctx        context.Context
}

func (l *applicantLink) Execute(ctx context.Context, authorization, userID, customerID string) (entity.User, error) {
	l.calls++
	l.ctx = ctx
	l.token = authorization
	l.userID = userID
	l.customerID = customerID
	return l.user, l.err
}

type roleChange struct {
	user       entity.User
	err        error
	calls      int
	token      string
	userID     string
	role       string
	customerID string
	ctx        context.Context
}

func (r *roleChange) Execute(ctx context.Context, authorization, userID, role, customerID string) (entity.User, error) {
	r.calls++
	r.ctx = ctx
	r.token = authorization
	r.userID = userID
	r.role = role
	r.customerID = customerID
	return r.user, r.err
}

type userCommand struct {
	user   entity.User
	err    error
	calls  int
	token  string
	userID string
	ctx    context.Context
}

func (u *userCommand) Execute(ctx context.Context, authorization, userID string) (entity.User, error) {
	u.calls++
	u.ctx = ctx
	u.token = authorization
	u.userID = userID
	return u.user, u.err
}
