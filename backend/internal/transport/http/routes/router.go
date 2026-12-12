// Package routes conecta las rutas HTTP con handlers y middleware.
package routes

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"

	"sistemaecommerce/backend/internal/transport/http/handlers"
	"sistemaecommerce/backend/internal/transport/http/middleware"
)

// New registra la API v1 y aplica CORS, autenticación y CSRF en los grupos correspondientes.
func New(s handlers.Services, cookieSecure bool, origins []string) http.Handler {
	h := handlers.New(s, cookieSecure)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/products", h.ListPublicProducts)
	mux.HandleFunc("GET /api/v1/products/{id}", h.GetPublicProduct)
	mux.HandleFunc("POST /api/v1/orders", h.CreatePublicOrder)
	mux.HandleFunc("POST /api/v1/admin/auth/login", h.Login)
	protected := func(handler http.HandlerFunc) http.Handler {
		return middleware.RequireSession(s.Sessions, cookieSecure, middleware.RequireCSRFForMutation(handler))
	}
	mux.Handle("GET /api/v1/admin/auth/session", protected(h.CurrentSession))
	mux.Handle("POST /api/v1/admin/auth/logout", protected(h.Logout))
	mux.Handle("GET /api/v1/admin/products", protected(h.ListAdminProducts))
	mux.Handle("POST /api/v1/admin/products", protected(h.CreateProduct))
	mux.Handle("GET /api/v1/admin/products/{id}", protected(h.GetAdminProduct))
	mux.Handle("PATCH /api/v1/admin/products/{id}", protected(h.PatchProduct))
	mux.Handle("GET /api/v1/admin/inventory/{productId}", protected(h.GetInventory))
	mux.Handle("PATCH /api/v1/admin/inventory/{productId}", protected(h.AdjustInventory))
	mux.Handle("GET /api/v1/admin/orders", protected(h.ListOrders))
	mux.Handle("GET /api/v1/admin/orders/{id}", protected(h.GetOrder))
	mux.Handle("POST /api/v1/admin/orders/{id}/cancel", protected(h.CancelOrder))
	mux.Handle("POST /api/v1/admin/orders/{id}/complete", protected(h.CompleteOrder))
	mux.Handle("GET /api/v1/admin/sales", protected(h.ListSales))
	mux.Handle("GET /api/v1/admin/sales/{id}", protected(h.GetSale))
	return middleware.CORS(origins, normalizeMethodErrors(mux))
}

// normalizeMethodErrors conserva Allow y presenta los 405 con el mismo JSON de error de la API.
func normalizeMethodErrors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured := &responseCapture{header: make(http.Header)}
		next.ServeHTTP(captured, r)
		for key, values := range captured.header {
			for _, value := range values {
				w.Header().Add(key, value)
			}
		}
		if captured.status == http.StatusMethodNotAllowed {
			writeCommonError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Método HTTP no permitido")
			return
		}
		if captured.status == http.StatusNotFound && !strings.HasPrefix(captured.header.Get("Content-Type"), "application/json") {
			writeCommonError(w, http.StatusNotFound, "not_found", "Recurso no encontrado")
			return
		}
		status := captured.status
		if status == 0 {
			status = http.StatusOK
		}
		w.WriteHeader(status)
		_, _ = bytes.NewBuffer(captured.body.Bytes()).WriteTo(w)
	})
}

func writeCommonError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": code, "message": message, "details": []string{}}})
}

type responseCapture struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (w *responseCapture) Header() http.Header { return w.header }
func (w *responseCapture) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
}
func (w *responseCapture) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.body.Write(body)
}
