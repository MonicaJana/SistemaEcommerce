// Package dto contiene los contratos JSON de transporte, separados del dominio.
package dto

import "time"

type ErrorResponse struct {
	Error ErrorDetail `json:"error"`
}
type ErrorDetail struct {
	Code    string     `json:"code"`
	Message string     `json:"message"`
	Details []string   `json:"details"`
	Data    *ErrorData `json:"data,omitempty"`
}
type ErrorData struct {
	ProductID          string `json:"productId,omitempty"`
	ProductName        string `json:"productName,omitempty"`
	Requested          *int64 `json:"requested,omitempty"`
	Available          *int64 `json:"available,omitempty"`
	PreviousPriceCents *int64 `json:"previousPriceCents,omitempty"`
	CurrentPriceCents  *int64 `json:"currentPriceCents,omitempty"`
}

type Product struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	PriceCents  int64  `json:"priceCents"`
	Active      bool   `json:"active"`
}
type Inventory struct {
	ProductID string `json:"productId"`
	Stock     int64  `json:"stock"`
}
type Customer struct {
	Name  string `json:"name"`
	Phone string `json:"phone"`
	Email string `json:"email,omitempty"`
}
type Delivery struct {
	Method string `json:"method"`
}
type OrderCreateLine struct {
	ProductID string `json:"productId"`
	Quantity  int64  `json:"quantity"`
}
type OrderCreateRequest struct {
	Items    []OrderCreateLine `json:"items"`
	Customer Customer          `json:"customer"`
	Delivery Delivery          `json:"delivery"`
}
type OrderLine struct {
	ProductID      string `json:"productId"`
	Description    string `json:"description"`
	Quantity       int64  `json:"quantity"`
	UnitPriceCents int64  `json:"unitPriceCents"`
	LineTotalCents int64  `json:"lineTotalCents"`
}
type Order struct {
	ID          string      `json:"id"`
	Customer    Customer    `json:"customer"`
	Delivery    Delivery    `json:"delivery"`
	Status      string      `json:"status"`
	Items       []OrderLine `json:"items"`
	TotalCents  int64       `json:"totalCents"`
	CreatedAt   time.Time   `json:"createdAt"`
	CompletedAt *time.Time  `json:"completedAt,omitempty"`
	CancelledAt *time.Time  `json:"cancelledAt,omitempty"`
}
type SaleLine struct {
	ProductID      string `json:"productId"`
	Description    string `json:"description"`
	Quantity       int64  `json:"quantity"`
	UnitPriceCents int64  `json:"unitPriceCents"`
	LineTotalCents int64  `json:"lineTotalCents"`
}
type Sale struct {
	ID         string     `json:"id"`
	OrderID    string     `json:"orderId"`
	Items      []SaleLine `json:"items"`
	TotalCents int64      `json:"totalCents"`
	SoldAt     time.Time  `json:"soldAt"`
}
type Admin struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Active   bool   `json:"active"`
}
