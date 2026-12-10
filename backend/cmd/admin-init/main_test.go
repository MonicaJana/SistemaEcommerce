package main

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"golang.org/x/crypto/bcrypt"
	"sistemaecommerce/backend/internal/application/ports"
	"sistemaecommerce/backend/internal/application/services"
	"sistemaecommerce/backend/internal/domain/admin"
	sqliteinfra "sistemaecommerce/backend/internal/infrastructure/sqlite"
	sqliterepos "sistemaecommerce/backend/internal/infrastructure/sqlite/repositories"
)

func TestInitializeCreatesBcryptAdminAndRejectsSecondRun(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "admin-init.db")
	if err := initialize(ctx, path, "owner", "temp-only-pass"); err != nil {
		t.Fatal(err)
	}
	db, err := sqliteinfra.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	stored, err := sqliterepos.NewRepositories(db).Admins.FindByUsername(ctx, "owner")
	if err != nil {
		t.Fatal(err)
	}
	if string(stored.PasswordHash()) == "temp-only-pass" || bcrypt.CompareHashAndPassword(stored.PasswordHash(), []byte("temp-only-pass")) != nil {
		t.Fatal("admin password was not persisted as a bcrypt hash")
	}
	if err := initialize(ctx, path, "second", "another-temp-pass"); !errors.Is(err, services.ErrAdminAlreadyExists) {
		t.Fatalf("second initialization error=%v", err)
	}
}

func TestInitializeRejectsInvalidCredentials(t *testing.T) {
	path := filepath.Join(t.TempDir(), "admin-init.db")
	if err := initialize(context.Background(), path, "owner", ""); !errors.Is(err, services.ErrInvalidInput) {
		t.Fatalf("empty password error=%v", err)
	}
	if err := initialize(context.Background(), path, "   ", "temp-only-pass"); !errors.Is(err, admin.ErrInvalidAdmin) {
		t.Fatalf("blank username error=%v", err)
	}
}

type failingAdminRepository struct{ err error }

func (f failingAdminRepository) FindByUsername(context.Context, string) (admin.Admin, error) {
	return admin.Admin{}, ports.ErrNotFound
}
func (f failingAdminRepository) CreateInitial(context.Context, admin.Admin) error { return f.err }

func TestAdminServicePreservesPersistenceFailure(t *testing.T) {
	failure := errors.New("storage unavailable")
	_, err := services.NewAdminService(failingAdminRepository{err: failure}).CreateInitial(context.Background(), services.CreateAdminInput{Username: "owner", Password: "temp-only-pass"})
	if !errors.Is(err, failure) {
		t.Fatalf("persistence error=%v", err)
	}
}
