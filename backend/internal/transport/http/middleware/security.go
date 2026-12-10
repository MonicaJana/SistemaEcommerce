// Package middleware aplica controles comunes antes de ejecutar los handlers.
package middleware

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"

	"sistemaecommerce/backend/internal/application/services"
	"sistemaecommerce/backend/internal/transport/http/dto"
)

const SessionCookieName = "ecommerce_session"

type sessionContextKey struct{}

// SessionFrom obtiene la sesión validada que el middleware agregó al contexto.
func SessionFrom(ctx context.Context) services.ValidatedSessionDTO {
	value, _ := ctx.Value(sessionContextKey{}).(services.ValidatedSessionDTO)
	return value
}

// SessionValidator es la parte del servicio de sesión que necesita autenticación.
type SessionValidator interface {
	Validate(context.Context, string) (services.ValidatedSessionDTO, error)
}

// RequireSession verifica la cookie y guarda los datos validados en el contexto.
func RequireSession(sessions SessionValidator, secureCookie bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(SessionCookieName)
		if err != nil || cookie.Value == "" {
			write(w, 401, "unauthorized", "Autenticación requerida")
			return
		}
		value, err := sessions.Validate(r.Context(), cookie.Value)
		if err != nil {
			if errors.Is(err, services.ErrInvalidSession) || errors.Is(err, services.ErrSessionExpired) {
				clearCookie(w, secureCookie)
				write(w, 401, "unauthorized", "Autenticación requerida")
				return
			}
			write(w, 500, "internal_error", "Ocurrió un error interno")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), sessionContextKey{}, value)))
	})
}

// RequireCSRF compara el header con el secreto asociado a la sesión validada.
func RequireCSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		session := SessionFrom(r.Context())
		header := r.Header.Get("X-CSRF-Token")
		if header == "" || subtle.ConstantTimeCompare([]byte(header), []byte(session.CSRFToken)) != 1 {
			write(w, 403, "csrf_invalid", "La validación CSRF falló")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// CORS limita las respuestas con credenciales a los orígenes configurados.
func CORS(origins []string, next http.Handler) http.Handler {
	allowed := make(map[string]struct{}, len(origins))
	for _, origin := range origins {
		allowed[origin] = struct{}{}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" {
			if _, ok := allowed[origin]; !ok {
				write(w, 403, "origin_forbidden", "Origen no permitido")
				return
			}
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Add("Vary", "Origin")
		}
		if r.Method == http.MethodOptions {
			if origin == "" {
				write(w, 403, "origin_required", "Origen requerido")
				return
			}
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-CSRF-Token")
			w.Header().Set("Access-Control-Max-Age", "600")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
func clearCookie(w http.ResponseWriter, secure bool) {
	http.SetCookie(w, &http.Cookie{Name: SessionCookieName, Value: "", Path: "/api/v1/admin", MaxAge: -1, HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode})
}
func write(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(dto.ErrorResponse{Error: dto.ErrorDetail{Code: code, Message: message, Details: []string{}}})
}

// IsMutation identifica métodos que cambian datos y por tanto requieren CSRF.
func IsMutation(method string) bool {
	return method == http.MethodPost || method == http.MethodPatch || method == http.MethodPut || method == http.MethodDelete
}

// RequireCSRFForMutation evita aplicar el token a consultas que no modifican estado.
func RequireCSRFForMutation(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if IsMutation(r.Method) {
			RequireCSRF(next).ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}
