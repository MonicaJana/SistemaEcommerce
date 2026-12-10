package main

import (
	"bufio"
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"sistemaecommerce/backend/internal/application/services"
	sqliteinfra "sistemaecommerce/backend/internal/infrastructure/sqlite"
	sqliterepos "sistemaecommerce/backend/internal/infrastructure/sqlite/repositories"
)

func main() {
	if err := run(); err != nil {
		if errors.Is(err, services.ErrAdminAlreadyExists) {
			fmt.Fprintln(os.Stderr, "admin-init: ya existe un administrador inicial; no se creó otro")
		} else {
			fmt.Fprintln(os.Stderr, "admin-init: no se pudo inicializar el administrador:", err)
		}
		os.Exit(1)
	}
	fmt.Fprintln(os.Stdout, "admin-init: administrador inicial creado correctamente")
}

// run solicita las credenciales y delega su validación y almacenamiento al servicio de aplicación.
func run() error {
	path := strings.TrimSpace(os.Getenv("DB_PATH"))
	if path == "" {
		path = "./data/ecommerce.db"
	}

	reader := bufio.NewReader(os.Stdin)
	fmt.Fprint(os.Stdout, "Nombre de usuario: ")
	username, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("leer nombre de usuario: %w", err)
	}
	username = strings.TrimSpace(username)

	fmt.Fprint(os.Stdout, "Contraseña: ")
	password, err := readHiddenPassword(os.Stdin)
	fmt.Fprintln(os.Stdout)
	if err != nil {
		return fmt.Errorf("leer contraseña de forma segura: %w", err)
	}
	defer clear(password)
	fmt.Fprint(os.Stdout, "Confirme la contraseña: ")
	confirmation, err := readHiddenPassword(os.Stdin)
	fmt.Fprintln(os.Stdout)
	if err != nil {
		return fmt.Errorf("leer confirmación de forma segura: %w", err)
	}
	defer clear(confirmation)
	if subtle.ConstantTimeCompare(password, confirmation) != 1 {
		return errors.New("las contraseñas no coinciden")
	}

	return initialize(context.Background(), path, username, string(password))
}

// initialize comparte apertura y migraciones con la API; el servicio crea el hash bcrypt.
func initialize(ctx context.Context, path, username, password string) (result error) {
	db, err := sqliteinfra.Open(ctx, path)
	if err != nil {
		return fmt.Errorf("abrir base SQLite: %w", err)
	}
	defer func() {
		if err := db.Close(); err != nil && result == nil {
			result = fmt.Errorf("cerrar base SQLite: %w", err)
		}
	}()

	repositories := sqliterepos.NewRepositories(db)
	_, err = services.NewAdminService(repositories.Admins).CreateInitial(ctx, services.CreateAdminInput{Username: username, Password: password})
	if err != nil {
		return err
	}
	return nil
}
