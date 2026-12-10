package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"sistemaecommerce/backend/internal/application/services"
	sqliterepositories "sistemaecommerce/backend/internal/infrastructure/sqlite/repositories"
	"sistemaecommerce/backend/internal/transport/http/handlers"
	"sistemaecommerce/backend/internal/transport/http/middleware"
	"sistemaecommerce/backend/internal/transport/http/routes"
)

func TestHTTPAdminAuthenticationCSRFAndLogoutWithSQLite(t *testing.T) {
	db, _, repo := database(t)
	ctx := context.Background()
	if _, err := services.NewAdminService(repo.Admins).CreateInitial(ctx, services.CreateAdminInput{Username: "owner", Password: "integration-test-password"}); err != nil {
		t.Fatal(err)
	}
	tx := sqliterepositories.NewTransactor(db)
	catalog := services.NewCatalogService(repo.Products, repo.Inventory, tx)
	inventoryService := services.NewInventoryService(repo.Products, repo.Inventory)
	orders := services.NewOrderService(repo.Products, repo.Inventory, repo.Orders, tx)
	completion := services.NewOrderCompletionService(repo.Orders, repo.Sales, tx)
	sales := services.NewSalesService(repo.Sales)
	adminService := services.NewAdminService(repo.Admins)
	sessions := services.NewSessionService(repo.Sessions)
	handler := routes.New(handlers.Services{Catalog: catalog, Inventory: inventoryService, Orders: orders, Completion: completion, Sales: sales, Admin: adminService, Sessions: sessions}, false, []string{"http://localhost:5173"})

	request := func(method, path, body, token, csrf string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			r.AddCookie(&http.Cookie{Name: middleware.SessionCookieName, Value: token})
		}
		if csrf != "" {
			r.Header.Set("X-CSRF-Token", csrf)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	login := func(username, password string) *httptest.ResponseRecorder {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"username": username, "password": password})
		return request(http.MethodPost, "/api/v1/admin/auth/login", string(body), "", "")
	}
	missingUser := login("missing", "integration-test-password")
	wrongPassword := login("owner", "wrong-password")
	if missingUser.Code != http.StatusUnauthorized || wrongPassword.Code != http.StatusUnauthorized || !bytes.Equal(missingUser.Body.Bytes(), wrongPassword.Body.Bytes()) {
		t.Fatalf("credential failures differ: user=%d %s password=%d %s", missingUser.Code, missingUser.Body, wrongPassword.Code, wrongPassword.Body)
	}

	loginResponse := login("owner", "integration-test-password")
	if loginResponse.Code != http.StatusOK {
		t.Fatalf("login status=%d", loginResponse.Code)
	}
	cookies := loginResponse.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != middleware.SessionCookieName || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteLaxMode {
		t.Fatalf("session cookie=%+v", cookies)
	}
	var loginResult struct {
		CSRFToken string `json:"csrfToken"`
	}
	if err := json.Unmarshal(loginResponse.Body.Bytes(), &loginResult); err != nil || loginResult.CSRFToken == "" {
		t.Fatalf("login response=%s: %v", loginResponse.Body, err)
	}
	if bytes.Contains(loginResponse.Body.Bytes(), []byte(cookies[0].Value)) {
		t.Fatal("login response exposed the session token")
	}

	productPath := "/api/v1/admin/products"
	body := `{"name":"Goma","priceCents":25,"initialStock":3}`
	noCSRF := request(http.MethodPost, productPath, body, cookies[0].Value, "")
	if noCSRF.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF status=%d", noCSRF.Code)
	}
	wrongCSRF := request(http.MethodPost, productPath, body, cookies[0].Value, "wrong")
	if wrongCSRF.Code != http.StatusForbidden {
		t.Fatalf("wrong CSRF status=%d", wrongCSRF.Code)
	}
	validCSRF := request(http.MethodPost, productPath, body, cookies[0].Value, loginResult.CSRFToken)
	if validCSRF.Code != http.StatusCreated {
		t.Fatalf("valid CSRF status=%d body=%s", validCSRF.Code, validCSRF.Body)
	}

	logout := request(http.MethodPost, "/api/v1/admin/auth/logout", "", cookies[0].Value, loginResult.CSRFToken)
	if logout.Code != http.StatusNoContent {
		t.Fatalf("logout status=%d", logout.Code)
	}
	cleared := logout.Result().Cookies()
	if len(cleared) != 1 || cleared[0].MaxAge >= 0 {
		t.Fatalf("logout did not clear the cookie: %+v", cleared)
	}
	afterLogout := request(http.MethodGet, "/api/v1/admin/orders", "", cookies[0].Value, "")
	if afterLogout.Code != http.StatusUnauthorized {
		t.Fatalf("closed session authorized: status=%d", afterLogout.Code)
	}
}
