package controller

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"

	"escalator/entity"
	"escalator/rule"
)

func TestCustomerListReturnsCustomers(t *testing.T) {
	store := &customerStore{listed: []entity.Customer{sampleCustomer()}}
	rec := callCustomerList(t, store, "Bearer access-admin-1-1")
	body := responseCustomers(t, rec)
	if rec.Code != http.StatusOK || len(body) != 1 || body[0] != sampleCustomerJSON() {
		t.Fatalf("一覧が違う: %d %+v", rec.Code, body)
	}
	if store.token != "access-admin-1-1" || store.ctx == nil || store.listCalls != 1 {
		t.Fatalf("一覧へ渡した内容が違う: %+v", store)
	}

	store.err = rule.ErrUnauthenticated
	rec = callCustomerList(t, store, "Bearer access-admin-1-1")
	assertCustomerStatus(t, rec, http.StatusUnauthorized, rule.ErrUnauthenticated.Error())

	store.err = rule.ErrForbidden
	rec = callCustomerList(t, store, "Bearer access-admin-1-1")
	assertCustomerStatus(t, rec, http.StatusForbidden, rule.ErrForbidden.Error())

	store.err = errors.New("保存先が落ちている")
	rec = callCustomerList(t, store, "Bearer access-admin-1-1")
	assertCustomerStatus(t, rec, http.StatusInternalServerError, "顧客を保存できませんでした。しばらくしてから、もう一度試してください")
}

func TestCustomerCreateSavesACustomer(t *testing.T) {
	store := &customerStore{saved: sampleCustomer()}
	rec := callCustomerCreate(t, store, `{"name":"サンプル","plan":"pro","sla_minutes":60}`)
	body := responseCustomer(t, rec)
	if rec.Code != http.StatusCreated || body != sampleCustomerJSON() {
		t.Fatalf("登録した顧客を返していない: %d %+v", rec.Code, body)
	}
	if store.createCalls != 1 || store.token != "access-admin-1-1" || store.name != "サンプル" || store.plan != entity.PlanPro || store.sla != 60 || store.ctx == nil {
		t.Fatalf("登録へ渡した内容が違う: %+v", store)
	}

	rec = callCustomerCreate(t, store, "{")
	if rec.Code != http.StatusBadRequest || responseMessage(t, rec) != "送られた内容を読み取れませんでした。顧客名、プラン、目標時間を入力してください" || store.createCalls != 1 {
		t.Fatalf("壊れた登録を受けている: %d %s calls=%d", rec.Code, rec.Body.String(), store.createCalls)
	}

	store.err = rule.ErrUnauthenticated
	rec = callCustomerCreate(t, store, customerBody)
	assertCustomerStatus(t, rec, http.StatusUnauthorized, rule.ErrUnauthenticated.Error())
	store.err = rule.ErrForbidden
	rec = callCustomerCreate(t, store, customerBody)
	assertCustomerStatus(t, rec, http.StatusForbidden, rule.ErrForbidden.Error())
	for _, err := range []error{rule.ErrInvalidCustomerName, rule.ErrInvalidPlan, rule.ErrInvalidSLAMinutes} {
		store.err = err
		rec = callCustomerCreate(t, store, customerBody)
		assertCustomerStatus(t, rec, http.StatusBadRequest, err.Error())
	}
	store.err = errors.New("保存先が落ちている")
	rec = callCustomerCreate(t, store, customerBody)
	assertCustomerStatus(t, rec, http.StatusInternalServerError, "顧客を保存できませんでした。しばらくしてから、もう一度試してください")
}

func TestCustomerUpdateReplacesACustomer(t *testing.T) {
	store := &customerStore{saved: sampleCustomer()}
	rec := callCustomerUpdate(t, store, "customer-1", customerBody)
	body := responseCustomer(t, rec)
	if rec.Code != http.StatusOK || body != sampleCustomerJSON() {
		t.Fatalf("更新した顧客を返していない: %d %+v", rec.Code, body)
	}
	if store.updateCalls != 1 || store.id != "customer-1" || store.plan != entity.PlanPro || store.name != "サンプル" || store.sla != 60 || store.token != "access-admin-1-1" {
		t.Fatalf("更新へ渡した内容が違う: %+v", store)
	}

	rec = callCustomerUpdate(t, store, "customer-1", "{")
	if rec.Code != http.StatusBadRequest || responseMessage(t, rec) != "送られた内容を読み取れませんでした。顧客名、プラン、目標時間を入力してください" || store.updateCalls != 1 {
		t.Fatalf("壊れた更新を受けている: %d %s calls=%d", rec.Code, rec.Body.String(), store.updateCalls)
	}

	store.err = rule.ErrUnauthenticated
	rec = callCustomerUpdate(t, store, "customer-1", customerBody)
	assertCustomerStatus(t, rec, http.StatusUnauthorized, rule.ErrUnauthenticated.Error())
	store.err = rule.ErrForbidden
	rec = callCustomerUpdate(t, store, "customer-1", customerBody)
	assertCustomerStatus(t, rec, http.StatusForbidden, rule.ErrForbidden.Error())
	store.err = rule.ErrCustomerNotFound
	rec = callCustomerUpdate(t, store, "missing", customerBody)
	assertCustomerStatus(t, rec, http.StatusNotFound, rule.ErrCustomerNotFound.Error())
	if store.id != "missing" {
		t.Fatalf("パスの id を渡していない: %q", store.id)
	}
	for _, err := range []error{rule.ErrInvalidCustomerName, rule.ErrInvalidPlan, rule.ErrInvalidSLAMinutes} {
		store.err = err
		rec = callCustomerUpdate(t, store, "customer-1", customerBody)
		assertCustomerStatus(t, rec, http.StatusBadRequest, err.Error())
	}
	store.err = errors.New("保存先が落ちている")
	rec = callCustomerUpdate(t, store, "customer-1", customerBody)
	assertCustomerStatus(t, rec, http.StatusInternalServerError, "顧客を保存できませんでした。しばらくしてから、もう一度試してください")
}

const customerBody = `{"name":"サンプル","plan":"pro","sla_minutes":60}`

func callCustomerList(t *testing.T, store *customerStore, authorization string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/customers", nil)
	req.Header.Set("Authorization", authorization)
	rec := httptest.NewRecorder()
	if err := NewCustomerAPI(store).List(echo.New().NewContext(req, rec)); err != nil {
		t.Fatal(err)
	}
	return rec
}

func callCustomerCreate(t *testing.T, store *customerStore, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := customerRequest(t, http.MethodPost, "/api/customers", body)
	rec := httptest.NewRecorder()
	if err := NewCustomerAPI(store).Create(echo.New().NewContext(req, rec)); err != nil {
		t.Fatal(err)
	}
	return rec
}

func callCustomerUpdate(t *testing.T, store *customerStore, id, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := customerRequest(t, http.MethodPut, "/api/customers/"+id, body)
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.SetParamNames("id")
	c.SetParamValues(id)
	if err := NewCustomerAPI(store).Update(c); err != nil {
		t.Fatal(err)
	}
	return rec
}

func customerRequest(t *testing.T, method, path, body string) *http.Request {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	req.Header.Set("Authorization", "Bearer access-admin-1-1")
	return req
}

func responseCustomers(t *testing.T, rec *httptest.ResponseRecorder) []customerJSON {
	t.Helper()
	var body []customerJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

func responseCustomer(t *testing.T, rec *httptest.ResponseRecorder) customerJSON {
	t.Helper()
	var body customerJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

func assertCustomerStatus(t *testing.T, rec *httptest.ResponseRecorder, status int, message string) {
	t.Helper()
	if rec.Code != status || responseMessage(t, rec) != message {
		t.Fatalf("応答が違う: got %d %s, want %d %s", rec.Code, rec.Body.String(), status, message)
	}
}

func sampleCustomer() entity.Customer {
	return entity.Customer{ID: "customer-1", Name: "サンプル", Plan: entity.PlanPro, SLAMinutes: 60}
}

func sampleCustomerJSON() customerJSON {
	return customerJSON{ID: "customer-1", Name: "サンプル", Plan: "pro", SLAMinutes: 60}
}

type customerStore struct {
	listed      []entity.Customer
	saved       entity.Customer
	err         error
	token       string
	ctx         context.Context
	name        string
	plan        entity.Plan
	sla         int
	id          string
	listCalls   int
	createCalls int
	updateCalls int
}

func (s *customerStore) List(ctx context.Context, authorization string) ([]entity.Customer, error) {
	s.listCalls++
	s.ctx = ctx
	s.token = authorization
	return s.listed, s.err
}

func (s *customerStore) Create(ctx context.Context, authorization, name string, plan entity.Plan, slaMinutes int) (entity.Customer, error) {
	s.createCalls++
	s.ctx = ctx
	s.token = authorization
	s.name = name
	s.plan = plan
	s.sla = slaMinutes
	return s.saved, s.err
}

func (s *customerStore) Update(ctx context.Context, authorization, id, name string, plan entity.Plan, slaMinutes int) (entity.Customer, error) {
	s.updateCalls++
	s.ctx = ctx
	s.token = authorization
	s.id = id
	s.name = name
	s.plan = plan
	s.sla = slaMinutes
	return s.saved, s.err
}
