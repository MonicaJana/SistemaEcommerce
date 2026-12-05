package main

import (
	"context"
	"fmt"
	"os"

	sqliteinfra "sistemaecommerce/backend/internal/infrastructure/sqlite"
)

func main() {
	path := os.Getenv("DB_PATH")
	if path == "" {
		path = "./data/ecommerce.db"
	}
	db, err := sqliteinfra.Open(context.Background(), path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "admin-init:", err)
		os.Exit(1)
	}
	if err := db.Close(); err != nil {
		fmt.Fprintln(os.Stderr, "admin-init:", err)
		os.Exit(1)
	}
	fmt.Fprintln(os.Stdout, "admin-init: base SQLite lista; la creación del administrador requiere el servicio de aplicación de la siguiente etapa")
}
