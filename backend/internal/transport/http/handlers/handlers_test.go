package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"sistemaecommerce/backend/internal/application/services"
	"sistemaecommerce/backend/internal/transport/http/dto"
	"sistemaecommerce/backend/internal/transport/http/handlers"
	"sistemaecommerce/backend/internal/transport/http/middleware"
	"sistemaecommerce/backend/internal/transport/http/routes"
)

type fakeApp struct {
	filter       services.ProductFilter
	orderInput   services.CreateOrderInput
	orderError   error
	created      bool
	loginError   error
	sessionError error
	closed       bool
	active       bool
}

func (f *fakeApp) ListProducts(_ context.Context, q services.ProductFilter) ([]services.ProductDTO, error) {
	f.filter = q
	return []services.ProductDTO{{ID: "p-1", Name: "Lápiz", PriceCents: 15, Active: true}, {ID: "p-2", Name: "Archivador", Active: false}}, nil
}
func (f *fakeApp) GetProduct(_ context.Context, id string) (services.ProductDTO, error) {
	if id != "p-1" {
		return services.ProductDTO{}, services.ErrProductNotFound
	}
	return services.ProductDTO{ID: id, Name: "Lápiz", PriceCents: 15, Active: true}, nil
}
func (f *fakeApp) CreateProduct(context.Context, services.CreateProductInput) (services.ProductDTO, error) {
	f.created = true
	return services.ProductDTO{ID: "p-new", Name: "Goma", Active: true}, nil
}
func (f *fakeApp) UpdateProduct(context.Context, services.UpdateProductInput) (services.ProductDTO, error) {
	return services.ProductDTO{ID: "p-1", Active: true}, nil
}
func (f *fakeApp) ActivateProduct(context.Context, string) (services.ProductDTO, error) {
	return services.ProductDTO{ID: "p-1", Active: true}, nil
}
func (f *fakeApp) DeactivateProduct(context.Context, string) (services.ProductDTO, error) {
	return services.ProductDTO{ID: "p-1"}, nil
}
func (f *fakeApp) GetInventory(context.Context, string) (services.InventoryDTO, error) {
	return services.InventoryDTO{ProductID: "p-1", Stock: 4}, nil
}
func (f *fakeApp) AdjustInventory(context.Context, string, int64) (services.InventoryDTO, error) {
	return services.InventoryDTO{ProductID: "p-1", Stock: 4}, nil
}
func (f *fakeApp) CreateOrder(_ context.Context, v services.CreateOrderInput) (services.OrderDTO, error) {
	f.orderInput = v
	if f.orderError != nil {
		return services.OrderDTO{}, f.orderError
	}
	return services.OrderDTO{ID: "o-1", Status: "pending", TotalCents: 30}, nil
}
func (f *fakeApp) GetOrder(context.Context, string) (services.OrderDTO, error) {
	return services.OrderDTO{}, nil
}
func (f *fakeApp) ListOrders(context.Context) ([]services.OrderDTO, error) {
	return []services.OrderDTO{}, nil
}
func (f *fakeApp) CancelOrder(context.Context, string) (services.OrderDTO, error) {
	return services.OrderDTO{Status: "cancelled"}, nil
}
func (f *fakeApp) CompleteOrder(context.Context, string) (services.OrderDTO, error) {
	return services.OrderDTO{Status: "completed"}, nil
}
func (f *fakeApp) GetSale(context.Context, string) (services.SaleDTO, error) {
	return services.SaleDTO{}, nil
}
func (f *fakeApp) ListSales(context.Context) ([]services.SaleDTO, error) {
	return []services.SaleDTO{}, nil
}
func (f *fakeApp) Authenticate(_ context.Context, c services.AdminCredentials) (services.AdminDTO, error) {
	if f.loginError != nil {
		return services.AdminDTO{}, f.loginError
	}
	if c.Username != "owner" || c.Password != "secret" {
		return services.AdminDTO{}, services.ErrInvalidCredentials
	}
	return services.AdminDTO{ID: "a-1", Username: "owner", Active: true}, nil
}
func (f *fakeApp) Create(_ context.Context, id string) (services.SessionDTO, error) {
	return services.SessionDTO{Token: "opaque-token", CSRFToken: "csrf-secret", ExpiresAt: time.Now().Add(8 * time.Hour)}, nil
}
func (f *fakeApp) Validate(_ context.Context, token string) (services.ValidatedSessionDTO, error) {
	if f.sessionError != nil {
		return services.ValidatedSessionDTO{}, f.sessionError
	}
	if f.closed {
		return services.ValidatedSessionDTO{}, services.ErrInvalidSession
	}
	if token != "opaque-token" {
		return services.ValidatedSessionDTO{}, services.ErrInvalidSession
	}
	return services.ValidatedSessionDTO{AdminID: "a-1", CSRFToken: "csrf-secret", ExpiresAt: time.Now().Add(8 * time.Hour)}, nil
}
func (f *fakeApp) Close(context.Context, string) error { f.closed = true; return nil }

func newRouter(f *fakeApp) http.Handler {
	return routes.New(handlers.Services{Catalog: f, Inventory: f, Orders: f, Completion: f, Sales: f, Admin: f, Sessions: f}, false, []string{"http://localhost:5173"})
}
func req(router http.Handler, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	return w
}

func TestPublicProductListAndGetHideInactiveProducts(t *testing.T) {
	f := &fakeApp{}
	router := newRouter(f)
	w := req(router, "GET", "/api/v1/products?q=lapiz&page=2&pageSize=5", "", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "p-1") {
		t.Fatalf("list status=%d body=%s", w.Code, w.Body.String())
	}
	if !f.filter.ActiveOnly || f.filter.Offset != 5 || f.filter.Limit != 5 {
		t.Fatalf("filter=%+v", f.filter)
	}
	w = req(router, "GET", "/api/v1/products/p-2", "", nil)
	if w.Code != 404 {
		t.Fatalf("inactive product status=%d", w.Code)
	}
}

func TestPublicOrderRejectsClientPricesAndCreatesWithoutThem(t *testing.T) {
	f := &fakeApp{}
	router := newRouter(f)
	w := req(router, "POST", "/api/v1/orders", `{"customer":{"name":"Ana","phone":"099"},"delivery":{"method":"pickup"},"items":[{"productId":"p-1","quantity":2,"priceCents":1}]}`, map[string]string{"Content-Type": "application/json"})
	if w.Code != 400 || f.orderInput.Items != nil {
		t.Fatalf("manipulated price status=%d input=%+v", w.Code, f.orderInput)
	}
	w = req(router, "POST", "/api/v1/orders", `{"customer":{"name":"Ana","phone":"099"},"delivery":{"method":"pickup"},"items":[{"productId":"p-1","quantity":2}]}`, map[string]string{"Content-Type": "application/json"})
	if w.Code != 201 || f.orderInput.Items[0].Quantity != 2 || f.orderInput.Customer.Name != "Ana" || f.orderInput.DeliveryMethod != "pickup" {
		t.Fatalf("create order status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestPublicOrderReturnsSpecificStructuredConflictDetails(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want dto.ErrorResponse
	}{
		{
			name: "insufficient stock",
			err:  &services.InsufficientStockError{ProductID: "p-1", ProductName: "Esfero", Requested: 2, Available: 1},
			want: dto.ErrorResponse{Error: dto.ErrorDetail{Code: "insufficient_stock", Message: "No hay suficientes unidades disponibles", Data: &dto.ErrorData{ProductID: "p-1", ProductName: "Esfero", Requested: int64Pointer(2), Available: int64Pointer(1)}}},
		},
		{
			name: "product not found",
			err:  &services.OrderProductNotFoundError{ProductID: "p-missing"},
			want: dto.ErrorResponse{Error: dto.ErrorDetail{Code: "not_found", Message: "Producto no encontrado", Data: &dto.ErrorData{ProductID: "p-missing"}}},
		},
		{
			name: "product unavailable",
			err:  &services.OrderProductUnavailableError{ProductID: "p-2", ProductName: "Esfero"},
			want: dto.ErrorResponse{Error: dto.ErrorDetail{Code: "product_unavailable", Message: "El producto ya no está disponible", Data: &dto.ErrorData{ProductID: "p-2", ProductName: "Esfero"}}},
		},
		{
			name: "price changed",
			err:  &services.OrderPriceChangedError{ProductID: "p-3", ProductName: "Cuaderno", PreviousPrice: 100, CurrentPrice: 125},
			want: dto.ErrorResponse{Error: dto.ErrorDetail{Code: "price_changed", Message: "El precio de un producto cambió", Data: &dto.ErrorData{ProductID: "p-3", ProductName: "Cuaderno", PreviousPriceCents: int64Pointer(100), CurrentPriceCents: int64Pointer(125)}}},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			f := &fakeApp{orderError: test.err}
			response := req(newRouter(f), "POST", "/api/v1/orders", `{"customer":{"name":"Ana","phone":"099"},"delivery":{"method":"pickup"},"items":[{"productId":"p-1","quantity":2}]}`, map[string]string{"Content-Type": "application/json"})
			if response.Code != http.StatusConflict && test.want.Error.Code != "not_found" {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
			if test.want.Error.Code == "not_found" && response.Code != http.StatusNotFound {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
			var got dto.ErrorResponse
			if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if got.Error.Code != test.want.Error.Code || got.Error.Message != test.want.Error.Message || !reflect.DeepEqual(got.Error.Data, test.want.Error.Data) {
				t.Fatalf("error body = %+v, want %+v", got.Error, test.want.Error)
			}
		})
	}

	f := &fakeApp{orderError: services.ErrConflict}
	response := req(newRouter(f), "POST", "/api/v1/orders", `{"customer":{"name":"Ana","phone":"099"},"delivery":{"method":"pickup"},"items":[{"productId":"p-1","quantity":2}]}`, map[string]string{"Content-Type": "application/json"})
	if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), `"code":"conflict"`) || strings.Contains(response.Body.String(), `"code":"insufficient_stock"`) {
		t.Fatalf("unclassified conflict was misreported: %d %s", response.Code, response.Body.String())
	}
}

func int64Pointer(value int64) *int64 { return &value }

func TestLoginUsesHttpOnlyCookieAndDoesNotReturnSessionToken(t *testing.T) {
	f := &fakeApp{}
	router := newRouter(f)
	w := req(router, "POST", "/api/v1/admin/auth/login", `{"username":"owner","password":"secret"}`, map[string]string{"Content-Type": "application/json"})
	if w.Code != 200 {
		t.Fatalf("login status=%d body=%s", w.Code, w.Body.String())
	}
	cookie := w.Result().Cookies()[0]
	if cookie.Name != middleware.SessionCookieName || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("cookie=%+v", cookie)
	}
	if strings.Contains(w.Body.String(), "opaque-token") || !strings.Contains(w.Body.String(), "csrfToken") {
		t.Fatalf("unsafe login response=%s", w.Body.String())
	}
	f.loginError = services.ErrInvalidCredentials
	wrongPassword := req(router, "POST", "/api/v1/admin/auth/login", `{"username":"owner","password":"wrong"}`, map[string]string{"Content-Type": "application/json"})
	unknownUser := req(router, "POST", "/api/v1/admin/auth/login", `{"username":"missing","password":"wrong"}`, map[string]string{"Content-Type": "application/json"})
	if wrongPassword.Code != 401 || unknownUser.Code != 401 || wrongPassword.Body.String() != unknownUser.Body.String() {
		t.Fatalf("unsafe authentication responses: password=%d %s user=%d %s", wrongPassword.Code, wrongPassword.Body.String(), unknownUser.Code, unknownUser.Body.String())
	}
}

func TestCurrentSessionAndLogoutUseCSRFAndClearCookie(t *testing.T) {
	f := &fakeApp{}
	router := newRouter(f)
	base := map[string]string{"Cookie": middleware.SessionCookieName + "=opaque-token"}
	current := req(router, "GET", "/api/v1/admin/auth/session", "", base)
	if current.Code != http.StatusOK || !strings.Contains(current.Body.String(), "csrf-secret") {
		t.Fatalf("current session=%d %s", current.Code, current.Body.String())
	}
	base["X-CSRF-Token"] = "csrf-secret"
	logout := req(router, "POST", "/api/v1/admin/auth/logout", "", base)
	if logout.Code != http.StatusNoContent || !f.closed || len(logout.Body.Bytes()) != 0 {
		t.Fatalf("logout=%d closed=%v body=%s", logout.Code, f.closed, logout.Body.String())
	}
	cleared := logout.Result().Cookies()[0]
	if cleared.MaxAge >= 0 || cleared.HttpOnly != true || cleared.SameSite != http.SameSiteLaxMode {
		t.Fatalf("cleared cookie=%+v", cleared)
	}
	afterLogout := req(router, "GET", "/api/v1/admin/orders", "", map[string]string{"Cookie": middleware.SessionCookieName + "=opaque-token"})
	if afterLogout.Code != http.StatusUnauthorized {
		t.Fatalf("closed session still authorized: status=%d", afterLogout.Code)
	}
}

func TestProductionLoginCookieIsSecure(t *testing.T) {
	f := &fakeApp{}
	router := routes.New(handlers.Services{Catalog: f, Inventory: f, Orders: f, Completion: f, Sales: f, Admin: f, Sessions: f}, true, []string{"http://localhost:5173"})
	w := req(router, "POST", "/api/v1/admin/auth/login", `{"username":"owner","password":"secret"}`, map[string]string{"Content-Type": "application/json"})
	if w.Code != http.StatusOK || len(w.Result().Cookies()) == 0 || !w.Result().Cookies()[0].Secure {
		t.Fatalf("production cookie response=%d cookies=%+v", w.Code, w.Result().Cookies())
	}
}

func TestAdminRequiresAuthenticationAndCSRF(t *testing.T) {
	f := &fakeApp{}
	router := newRouter(f)
	w := req(router, "POST", "/api/v1/admin/products", `{"name":"Goma","priceCents":10,"initialStock":2}`, map[string]string{"Content-Type": "application/json"})
	if w.Code != 401 {
		t.Fatalf("unauthenticated status=%d", w.Code)
	}
	base := map[string]string{"Content-Type": "application/json", "Cookie": middleware.SessionCookieName + "=opaque-token"}
	w = req(router, "POST", "/api/v1/admin/products", `{"name":"Goma","priceCents":10,"initialStock":2}`, base)
	if w.Code != 403 || f.created {
		t.Fatalf("invalid CSRF status=%d created=%v", w.Code, f.created)
	}
	base["X-CSRF-Token"] = "csrf-secret"
	w = req(router, "POST", "/api/v1/admin/products", `{"name":"Goma","priceCents":10,"initialStock":2}`, base)
	if w.Code != 201 || !f.created {
		t.Fatalf("authorized status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestExpiredSessionAndCommonErrorsDoNotLeakDetails(t *testing.T) {
	f := &fakeApp{sessionError: services.ErrSessionExpired}
	router := newRouter(f)
	w := req(router, "GET", "/api/v1/admin/orders", "", map[string]string{"Cookie": middleware.SessionCookieName + "=opaque-token"})
	if w.Code != 401 {
		t.Fatalf("expired session status=%d", w.Code)
	}
	f.sessionError = nil
	w = req(router, "GET", "/api/v1/products/missing", "", nil)
	var body map[string]any
	if json.Unmarshal(w.Body.Bytes(), &body) != nil || w.Code != 404 {
		t.Fatalf("not found response status=%d body=%s", w.Code, w.Body.String())
	}
	f.loginError = errors.New("sensitive database diagnostic")
	w = req(router, "POST", "/api/v1/admin/auth/login", `{"username":"owner","password":"secret"}`, map[string]string{"Content-Type": "application/json"})
	if w.Code != 500 || strings.Contains(w.Body.String(), "sensitive") {
		t.Fatalf("unexpected error exposure status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestCORSAndMethodErrors(t *testing.T) {
	router := newRouter(&fakeApp{})
	blocked := req(router, "GET", "/api/v1/products", "", map[string]string{"Origin": "https://untrusted.example"})
	if blocked.Code != http.StatusForbidden || !strings.Contains(blocked.Body.String(), `"origin_forbidden"`) {
		t.Fatalf("blocked origin response=%d %s", blocked.Code, blocked.Body.String())
	}
	allowed := req(router, "GET", "/api/v1/products", "", map[string]string{"Origin": "http://localhost:5173"})
	if allowed.Header().Get("Access-Control-Allow-Origin") != "http://localhost:5173" || allowed.Header().Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatalf("CORS headers=%v", allowed.Header())
	}
	wrongMethod := req(router, "DELETE", "/api/v1/products", "", nil)
	if wrongMethod.Code != http.StatusMethodNotAllowed || !strings.Contains(wrongMethod.Body.String(), `"method_not_allowed"`) {
		t.Fatalf("method response=%d %s", wrongMethod.Code, wrongMethod.Body.String())
	}
}
