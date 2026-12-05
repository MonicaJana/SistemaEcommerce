package product

import (
	"errors"
	"testing"
)

func TestNewProduct(t *testing.T) {
	tests := []struct {
		name        string
		id          ID
		productName string
		price       int64
		wantErr     error
	}{
		{name: "valid", id: "p-1", productName: "Cuaderno", price: 125},
		{name: "trim values", id: " p-2 ", productName: " Lápiz ", price: 0},
		{name: "missing id", productName: "Cuaderno", wantErr: ErrInvalidProduct},
		{name: "missing name", id: "p-1", wantErr: ErrInvalidProduct},
		{name: "negative price", id: "p-1", productName: "Cuaderno", price: -1, wantErr: ErrInvalidPrice},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := NewProduct(test.id, test.productName, "papel", test.price)
			if !errors.Is(err, test.wantErr) {
				t.Fatalf("New() error = %v, want %v", err, test.wantErr)
			}
			if err == nil && got.ID() == "" {
				t.Fatal("New() returned a product without an ID")
			}
		})
	}
}

func TestProductChangesPreserveInvariants(t *testing.T) {
	item, err := NewProduct("p-1", "Cuaderno", "", 250)
	if err != nil {
		t.Fatal(err)
	}
	if err := item.ChangeDetails(" ", "desc"); !errors.Is(err, ErrInvalidProduct) {
		t.Fatalf("ChangeDetails() error = %v, want ErrInvalidProduct", err)
	}
	if item.Name() != "Cuaderno" {
		t.Fatal("invalid change modified the product")
	}
	if err := item.ChangePrice(-1); !errors.Is(err, ErrInvalidPrice) {
		t.Fatalf("ChangePrice() error = %v, want ErrInvalidPrice", err)
	}
	if item.PriceCents() != 250 {
		t.Fatal("invalid price modified the product")
	}
	if err := item.Deactivate(); err != nil {
		t.Fatal(err)
	}
	if err := item.EnsureAvailable(); !errors.Is(err, ErrProductUnavailable) {
		t.Fatalf("EnsureAvailable() error = %v, want ErrProductUnavailable", err)
	}
	if err := item.Activate(); err != nil {
		t.Fatal(err)
	}
	if err := item.EnsureAvailable(); err != nil {
		t.Fatalf("EnsureAvailable() error = %v", err)
	}
}

func TestZeroValueProductCannotBeMutatedIntoPartialEntity(t *testing.T) {
	var item Product
	if err := item.ChangePrice(100); !errors.Is(err, ErrInvalidProduct) {
		t.Fatalf("ChangePrice() error = %v, want ErrInvalidProduct", err)
	}
	if err := item.Activate(); !errors.Is(err, ErrInvalidProduct) {
		t.Fatalf("Activate() error = %v, want ErrInvalidProduct", err)
	}
	if err := item.EnsureAvailable(); !errors.Is(err, ErrInvalidProduct) {
		t.Fatalf("EnsureAvailable() error = %v, want ErrInvalidProduct", err)
	}
}
