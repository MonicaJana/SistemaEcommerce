package repositories

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"sistemaecommerce/backend/internal/application/ports"
	"sistemaecommerce/backend/internal/domain/product"
	sqliteinfra "sistemaecommerce/backend/internal/infrastructure/sqlite"
)

type busyOnceError struct{}

func (busyOnceError) Error() string { return "sqlite busy" }
func (busyOnceError) Code() int     { return 5 }

func TestWithinTransactionRetriesWholeUnitWithStableAggregateID(t *testing.T) {
	db, err := sqliteinfra.Open(context.Background(), filepath.Join(t.TempDir(), "retry.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	value, err := product.NewProduct("00000000-0000-4000-8000-000000000051", "Prueba", "", 100)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	attempts := 0
	err = NewTransactor(db).WithinTransaction(ctx, func(repos ports.TransactionRepositories) error {
		attempts++
		if attempts == 2 {
			if _, err := repos.Products.FindByID(ctx, value.ID()); !errors.Is(err, ports.ErrNotFound) {
				return errors.New("first attempt was not rolled back")
			}
		}
		if err := repos.Products.Create(ctx, value); err != nil {
			return err
		}
		if attempts == 1 {
			return busyOnceError{}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if attempts != 2 {
		t.Fatalf("callback attempts = %d, want 2", attempts)
	}
	if _, err := NewRepositories(db).Products.FindByID(ctx, value.ID()); err != nil {
		t.Fatalf("product with stable ID not committed: %v", err)
	}
}
