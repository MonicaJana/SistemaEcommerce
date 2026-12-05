package main

import (
	"context"
	"database/sql"

	sqliteinfra "sistemaecommerce/backend/internal/infrastructure/sqlite"
)

func openDatabase(path string) (*sql.DB, error) { return sqliteinfra.Open(context.Background(), path) }
