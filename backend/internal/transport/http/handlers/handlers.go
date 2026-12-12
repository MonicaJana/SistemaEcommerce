// Package handlers adapta las solicitudes HTTP a casos de uso de aplicación.
package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"time"

	"sistemaecommerce/backend/internal/application/services"
	"sistemaecommerce/backend/internal/domain/admin"
	"sistemaecommerce/backend/internal/domain/inventory"
	"sistemaecommerce/backend/internal/domain/order"
	"sistemaecommerce/backend/internal/domain/product"
	"sistemaecommerce/backend/internal/transport/http/dto"
	"sistemaecommerce/backend/internal/transport/http/middleware"
)

// CatalogCases describe los casos de uso que exponen el catálogo administrativo y público.
type CatalogCases interface {
	ListProducts(context.Context, services.ProductFilter) ([]services.ProductDTO, error)
	GetProduct(context.Context, string) (services.ProductDTO, error)
	CreateProduct(context.Context, services.CreateProductInput) (services.ProductDTO, error)
	UpdateProduct(context.Context, services.UpdateProductInput) (services.ProductDTO, error)
	ActivateProduct(context.Context, string) (services.ProductDTO, error)
	DeactivateProduct(context.Context, string) (services.ProductDTO, error)
}

// InventoryCases agrupa las consultas y ajustes administrativos de stock.
type InventoryCases interface {
	GetInventory(context.Context, string) (services.InventoryDTO, error)
	AdjustInventory(context.Context, string, int64) (services.InventoryDTO, error)
}

// OrderCases agrupa la creación pública y administración de pedidos.
type OrderCases interface {
	CreateOrder(context.Context, services.CreateOrderInput) (services.OrderDTO, error)
	GetOrder(context.Context, string) (services.OrderDTO, error)
	ListOrders(context.Context) ([]services.OrderDTO, error)
	CancelOrder(context.Context, string) (services.OrderDTO, error)
}

// CompletionCases permite completar un pedido creando su venta en la misma transacción.
type CompletionCases interface {
	CompleteOrder(context.Context, string) (services.OrderDTO, error)
}

// SaleCases expone consultas de ventas.
type SaleCases interface {
	GetSale(context.Context, string) (services.SaleDTO, error)
	ListSales(context.Context) ([]services.SaleDTO, error)
}

// AdminCases realiza la autenticación sin exponer credenciales ni hashes.
type AdminCases interface {
	Authenticate(context.Context, services.AdminCredentials) (services.AdminDTO, error)
}

// SessionCases maneja tokens opacos y su token CSRF asociado.
type SessionCases interface {
	Create(context.Context, string) (services.SessionDTO, error)
	Validate(context.Context, string) (services.ValidatedSessionDTO, error)
	Close(context.Context, string) error
}

// Services contiene los casos de uso inyectados por cmd/api.
type Services struct {
	Catalog    CatalogCases
	Inventory  InventoryCases
	Orders     OrderCases
	Completion CompletionCases
	Sales      SaleCases
	Admin      AdminCases
	Sessions   SessionCases
}

// Handler mantiene dependencias de aplicación y opciones de cookie necesarias en HTTP.
type Handler struct {
	services     Services
	cookieName   string
	cookieSecure bool
}

// New crea los handlers sin acoplarlos a SQLite ni a los repositorios.
func New(s Services, cookieSecure bool) *Handler {
	return &Handler{services: s, cookieName: middleware.SessionCookieName, cookieSecure: cookieSecure}
}

// ListPublicProducts muestra productos activos y convierte page/pageSize al filtro de aplicación.
func (h *Handler) ListPublicProducts(w http.ResponseWriter, r *http.Request) {
	filter, err := productFilter(r, true)
	if err != nil {
		writeError(w, 400, "validation_error", "Solicitud inválida")
		return
	}
	values, err := h.services.Catalog.ListProducts(r.Context(), filter)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, 200, products(values))
}

// GetPublicProduct oculta los productos inactivos en el catálogo público.
func (h *Handler) GetPublicProduct(w http.ResponseWriter, r *http.Request) {
	v, err := h.services.Catalog.GetProduct(r.Context(), r.PathValue("id"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	if !v.Active {
		writeError(w, 404, "not_found", "Recurso no encontrado")
		return
	}
	writeJSON(w, 200, productDTO(v))
}

// CreatePublicOrder traduce el contrato público y deja que Go consulte precio y stock.
func (h *Handler) CreatePublicOrder(w http.ResponseWriter, r *http.Request) {
	var body dto.OrderCreateRequest
	if !decodeJSON(w, r, &body) {
		return
	}
	items := make([]services.OrderLineInput, 0, len(body.Items))
	for _, item := range body.Items {
		items = append(items, services.OrderLineInput{ProductID: item.ProductID, Quantity: item.Quantity})
	}
	v, err := h.services.Orders.CreateOrder(r.Context(), services.CreateOrderInput{
		Items: items, Customer: services.CustomerInput{Name: body.Customer.Name, Phone: body.Customer.Phone, Email: body.Customer.Email},
		DeliveryMethod: body.Delivery.Method,
	})
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, 201, orderDTO(v))
}

// Login autentica al administrador y envía el token de sesión solo en la cookie HttpOnly.
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	owner, err := h.services.Admin.Authenticate(r.Context(), services.AdminCredentials{Username: body.Username, Password: body.Password})
	if err != nil {
		writeAppError(w, err)
		return
	}
	session, err := h.services.Sessions.Create(r.Context(), owner.ID)
	if err != nil {
		writeAppError(w, err)
		return
	}
	h.setSessionCookie(w, session.Token, session.ExpiresAt)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, struct {
		Admin     dto.Admin `json:"admin"`
		CSRFToken string    `json:"csrfToken"`
	}{adminDTO(owner), session.CSRFToken})
}

// CurrentSession entrega el token CSRF de la sesión autenticada para las mutaciones siguientes.
func (h *Handler) CurrentSession(w http.ResponseWriter, r *http.Request) {
	session := middleware.SessionFrom(r.Context())
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, struct {
		AdminID   string    `json:"adminId"`
		CSRFToken string    `json:"csrfToken"`
		ExpiresAt time.Time `json:"expiresAt"`
	}{session.AdminID, session.CSRFToken, session.ExpiresAt})
}

// Logout invalida el token almacenado y elimina la cookie del navegador.
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(h.cookieName)
	if err == nil {
		if err = h.services.Sessions.Close(r.Context(), cookie.Value); err != nil {
			writeAppError(w, err)
			return
		}
	}
	h.clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

// ListAdminProducts incluye productos activos e inactivos para la administración.
func (h *Handler) ListAdminProducts(w http.ResponseWriter, r *http.Request) {
	filter, err := productFilter(r, false)
	if err != nil {
		writeError(w, 400, "validation_error", "Solicitud inválida")
		return
	}
	v, err := h.services.Catalog.ListProducts(r.Context(), filter)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, 200, products(v))
}

// CreateProduct crea el producto y su inventario inicial mediante el caso de uso.
func (h *Handler) CreateProduct(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Name         string `json:"name"`
		Description  string `json:"description"`
		PriceCents   int64  `json:"priceCents"`
		InitialStock int64  `json:"initialStock"`
	}
	if !decodeJSON(w, r, &b) {
		return
	}
	v, err := h.services.Catalog.CreateProduct(r.Context(), services.CreateProductInput{Name: b.Name, Description: b.Description, PriceCents: b.PriceCents, InitialStock: b.InitialStock})
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, 201, productDTO(v))
}

// GetAdminProduct consulta productos sin filtrar su estado activo.
func (h *Handler) GetAdminProduct(w http.ResponseWriter, r *http.Request) {
	v, err := h.services.Catalog.GetProduct(r.Context(), r.PathValue("id"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, 200, productDTO(v))
}

// PatchProduct distingue entre cambios de datos y cambios de estado para evitar operaciones ambiguas.
func (h *Handler) PatchProduct(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Name        *string `json:"name"`
		Description *string `json:"description"`
		PriceCents  *int64  `json:"priceCents"`
		Active      *bool   `json:"active"`
	}
	if !decodeJSON(w, r, &b) {
		return
	}
	id := r.PathValue("id")
	if b.Active != nil {
		if b.Name != nil || b.Description != nil || b.PriceCents != nil {
			writeError(w, 400, "validation_error", "Actualice el estado o los datos, no ambos")
			return
		}
		var v services.ProductDTO
		var err error
		if *b.Active {
			v, err = h.services.Catalog.ActivateProduct(r.Context(), id)
		} else {
			v, err = h.services.Catalog.DeactivateProduct(r.Context(), id)
		}
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, 200, productDTO(v))
		return
	}
	if b.Name == nil && b.Description == nil && b.PriceCents == nil {
		writeError(w, 400, "validation_error", "Debe indicar datos para actualizar")
		return
	}
	current, err := h.services.Catalog.GetProduct(r.Context(), id)
	if err != nil {
		writeAppError(w, err)
		return
	}
	name, description, price := current.Name, current.Description, current.PriceCents
	if b.Name != nil {
		name = *b.Name
	}
	if b.Description != nil {
		description = *b.Description
	}
	if b.PriceCents != nil {
		price = *b.PriceCents
	}
	v, err := h.services.Catalog.UpdateProduct(r.Context(), services.UpdateProductInput{ID: id, Name: name, Description: description, PriceCents: price})
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, 200, productDTO(v))
}

// GetInventory consulta las existencias de un producto.
func (h *Handler) GetInventory(w http.ResponseWriter, r *http.Request) {
	v, err := h.services.Inventory.GetInventory(r.Context(), r.PathValue("productId"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, 200, inventoryDTO(v))
}

// AdjustInventory aplica un delta solicitado y deja la validación de stock a la aplicación.
func (h *Handler) AdjustInventory(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Delta *int64 `json:"delta"`
	}
	if !decodeJSON(w, r, &b) {
		return
	}
	if b.Delta == nil {
		writeError(w, 400, "validation_error", "delta es requerido")
		return
	}
	v, err := h.services.Inventory.AdjustInventory(r.Context(), r.PathValue("productId"), *b.Delta)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, 200, inventoryDTO(v))
}

// ListOrders devuelve los pedidos disponibles para administración.
func (h *Handler) ListOrders(w http.ResponseWriter, r *http.Request) {
	v, err := h.services.Orders.ListOrders(r.Context())
	if err != nil {
		writeAppError(w, err)
		return
	}
	out := make([]dto.Order, 0, len(v))
	for _, x := range v {
		out = append(out, orderDTO(x))
	}
	writeJSON(w, 200, out)
}

// GetOrder consulta un pedido por su identificador.
func (h *Handler) GetOrder(w http.ResponseWriter, r *http.Request) {
	v, err := h.services.Orders.GetOrder(r.Context(), r.PathValue("id"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, 200, orderDTO(v))
}

// CancelOrder delega la cancelación transaccional al servicio de aplicación.
func (h *Handler) CancelOrder(w http.ResponseWriter, r *http.Request) {
	v, err := h.services.Orders.CancelOrder(r.Context(), r.PathValue("id"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, 200, orderDTO(v))
}

// CompleteOrder delega la finalización y creación atómica de venta al servicio.
func (h *Handler) CompleteOrder(w http.ResponseWriter, r *http.Request) {
	v, err := h.services.Completion.CompleteOrder(r.Context(), r.PathValue("id"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, 200, orderDTO(v))
}

// ListSales devuelve las ventas registradas.
func (h *Handler) ListSales(w http.ResponseWriter, r *http.Request) {
	v, err := h.services.Sales.ListSales(r.Context())
	if err != nil {
		writeAppError(w, err)
		return
	}
	out := make([]dto.Sale, 0, len(v))
	for _, x := range v {
		out = append(out, saleDTO(x))
	}
	writeJSON(w, 200, out)
}

// GetSale consulta una venta con sus instantáneas históricas.
func (h *Handler) GetSale(w http.ResponseWriter, r *http.Request) {
	v, err := h.services.Sales.GetSale(r.Context(), r.PathValue("id"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, 200, saleDTO(v))
}

func (h *Handler) setSessionCookie(w http.ResponseWriter, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{Name: h.cookieName, Value: token, Path: "/api/v1/admin", Expires: expires, HttpOnly: true, Secure: h.cookieSecure, SameSite: http.SameSiteLaxMode})
}
func (h *Handler) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: h.cookieName, Value: "", Path: "/api/v1/admin", MaxAge: -1, HttpOnly: true, Secure: h.cookieSecure, SameSite: http.SameSiteLaxMode})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	mediaType, _, mediaErr := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mediaErr != nil || mediaType != "application/json" {
		writeError(w, 400, "invalid_json", "Se requiere Content-Type application/json")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	content, err := io.ReadAll(r.Body)
	if err != nil || len(bytes.TrimSpace(content)) == 0 || bytes.TrimSpace(content)[0] != '{' {
		writeError(w, 400, "invalid_json", "El cuerpo debe ser un objeto JSON")
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeError(w, 400, "invalid_json", "El cuerpo JSON es inválido")
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		writeError(w, 400, "invalid_json", "El cuerpo debe contener un solo objeto JSON")
		return false
	}
	return true
}
func productFilter(r *http.Request, active bool) (services.ProductFilter, error) {
	q := r.URL.Query()
	for key := range q {
		if key != "q" && key != "page" && key != "pageSize" {
			return services.ProductFilter{}, fmt.Errorf("parámetro desconocido")
		}
	}
	page, pageSize := 1, 20
	var err error
	if raw := q.Get("page"); raw != "" {
		page, err = strconv.Atoi(raw)
		if err != nil || page < 1 || page > 1_000_000 {
			return services.ProductFilter{}, fmt.Errorf("page")
		}
	}
	if raw := q.Get("pageSize"); raw != "" {
		pageSize, err = strconv.Atoi(raw)
		if err != nil || pageSize < 1 || pageSize > 200 {
			return services.ProductFilter{}, fmt.Errorf("pageSize")
		}
	}
	if len(q.Get("q")) > 200 {
		return services.ProductFilter{}, fmt.Errorf("q")
	}
	return services.ProductFilter{Search: q.Get("q"), Offset: (page - 1) * pageSize, Limit: pageSize, ActiveOnly: active}, nil
}

func products(values []services.ProductDTO) []dto.Product {
	out := make([]dto.Product, 0, len(values))
	for _, v := range values {
		out = append(out, productDTO(v))
	}
	return out
}
func productDTO(v services.ProductDTO) dto.Product {
	return dto.Product{ID: v.ID, Name: v.Name, Description: v.Description, PriceCents: v.PriceCents, Active: v.Active}
}
func inventoryDTO(v services.InventoryDTO) dto.Inventory {
	return dto.Inventory{ProductID: v.ProductID, Stock: v.Stock}
}
func orderDTO(v services.OrderDTO) dto.Order {
	items := make([]dto.OrderLine, 0, len(v.Items))
	for _, i := range v.Items {
		items = append(items, dto.OrderLine{ProductID: i.ProductID, Description: i.Description, Quantity: i.Quantity, UnitPriceCents: i.UnitPriceCents, LineTotalCents: i.LineTotalCents})
	}
	return dto.Order{ID: v.ID, Customer: dto.Customer{Name: v.Customer.Name, Phone: v.Customer.Phone, Email: v.Customer.Email}, Delivery: dto.Delivery{Method: v.Delivery}, Status: v.Status, Items: items, TotalCents: v.TotalCents, CreatedAt: v.CreatedAt, CompletedAt: v.CompletedAt, CancelledAt: v.CancelledAt}
}
func saleDTO(v services.SaleDTO) dto.Sale {
	items := make([]dto.SaleLine, 0, len(v.Items))
	for _, i := range v.Items {
		items = append(items, dto.SaleLine{ProductID: i.ProductID, Description: i.Description, Quantity: i.Quantity, UnitPriceCents: i.UnitPriceCents, LineTotalCents: i.LineTotalCents})
	}
	return dto.Sale{ID: v.ID, OrderID: v.OrderID, Items: items, TotalCents: v.TotalCents, SoldAt: v.SoldAt}
}
func adminDTO(v services.AdminDTO) dto.Admin {
	return dto.Admin{ID: v.ID, Username: v.Username, Active: v.Active}
}

func writeAppError(w http.ResponseWriter, err error) {
	var insufficientStock *services.InsufficientStockError
	if errors.As(err, &insufficientStock) {
		requested, available := insufficientStock.Requested, insufficientStock.Available
		writeOrderError(w, 409, "insufficient_stock", "No hay suficientes unidades disponibles", dto.ErrorData{
			ProductID: insufficientStock.ProductID, ProductName: insufficientStock.ProductName,
			Requested: &requested, Available: &available,
		})
		return
	}
	var productNotFound *services.OrderProductNotFoundError
	if errors.As(err, &productNotFound) {
		writeOrderError(w, 404, "not_found", "Producto no encontrado", dto.ErrorData{ProductID: productNotFound.ProductID})
		return
	}
	var productUnavailable *services.OrderProductUnavailableError
	if errors.As(err, &productUnavailable) {
		writeOrderError(w, 409, "product_unavailable", "El producto ya no está disponible", dto.ErrorData{
			ProductID: productUnavailable.ProductID, ProductName: productUnavailable.ProductName,
		})
		return
	}
	var priceChanged *services.OrderPriceChangedError
	if errors.As(err, &priceChanged) {
		previous, current := priceChanged.PreviousPrice, priceChanged.CurrentPrice
		writeOrderError(w, 409, "price_changed", "El precio de un producto cambió", dto.ErrorData{
			ProductID: priceChanged.ProductID, ProductName: priceChanged.ProductName,
			PreviousPriceCents: &previous, CurrentPriceCents: &current,
		})
		return
	}
	switch {
	case errors.Is(err, services.ErrInvalidCredentials):
		writeError(w, 401, "invalid_credentials", "Credenciales inválidas")
	case errors.Is(err, services.ErrInvalidSession), errors.Is(err, services.ErrSessionExpired):
		writeError(w, 401, "unauthorized", "Autenticación requerida")
	case errors.Is(err, services.ErrProductNotFound), errors.Is(err, services.ErrInventoryNotFound), errors.Is(err, services.ErrOrderNotFound), errors.Is(err, services.ErrSaleNotFound), errors.Is(err, services.ErrAdminNotFound):
		writeError(w, 404, "not_found", "Recurso no encontrado")
	case errors.Is(err, services.ErrConflict), errors.Is(err, services.ErrAdminAlreadyExists), errors.Is(err, services.ErrSaleDuplicate), errors.Is(err, order.ErrInvalidTransition):
		writeError(w, 409, "conflict", "La operación entra en conflicto con el estado actual")
	case errors.Is(err, services.ErrInvalidInput), errors.Is(err, product.ErrInvalidProduct), errors.Is(err, product.ErrInvalidPrice), errors.Is(err, inventory.ErrInvalidInventory), errors.Is(err, inventory.ErrInvalidQuantity), errors.Is(err, inventory.ErrStockOverflow), errors.Is(err, order.ErrInvalidOrder), errors.Is(err, order.ErrInvalidQuantity), errors.Is(err, order.ErrQuantityOverflow), errors.Is(err, order.ErrInvalidCustomerInfo), errors.Is(err, order.ErrInvalidDeliveryInfo), errors.Is(err, order.ErrInvalidMoney), errors.Is(err, order.ErrMoneyOverflow), errors.Is(err, admin.ErrInvalidAdmin):
		writeError(w, 400, "validation_error", "Los datos de la solicitud no son válidos")
	case errors.Is(err, services.ErrInsufficientStock), errors.Is(err, product.ErrProductUnavailable):
		writeError(w, 409, "business_conflict", "La operación no puede completarse con el estado actual")
	default:
		writeError(w, 500, "internal_error", "Ocurrió un error interno")
	}
}
func writeOrderError(w http.ResponseWriter, status int, code, message string, data dto.ErrorData) {
	writeJSON(w, status, dto.ErrorResponse{Error: dto.ErrorDetail{
		Code: code, Message: message, Details: []string{}, Data: &data,
	}})
}
func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, dto.ErrorResponse{Error: dto.ErrorDetail{Code: code, Message: message, Details: []string{}}})
}
func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if status != http.StatusNoContent {
		_ = json.NewEncoder(w).Encode(value)
	}
}
