// Package sqlite implementa la persistencia de datos utilizando database/sql y SQLite.
package sqlite

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite"
)

// migrationFiles contiene los archivos SQL de migración incluidos en la aplicación.
// Esto permite ejecutar las migraciones sin depender de archivos externos.
//
//go:embed migrations/*.sql
var migrationFiles embed.FS

// Open abre la conexión con la base de datos SQLite, configura sus opciones
// y ejecuta las migraciones pendientes antes de devolver la conexión.
func Open(ctx context.Context, path string) (*sql.DB, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("open SQLite: empty database path")
	}
	if path != ":memory:" {
		absolute, err := filepath.Abs(path)
		if err != nil {
			return nil, fmt.Errorf("resolve database path: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(absolute), 0o750); err != nil {
			return nil, fmt.Errorf("create database directory: %w", err)
		}
		path = absolute
	}
	dsn := sqliteDSN(path)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open SQLite: %w", err)
	}
	// Limita el pool a una conexión para mantener consistentes las configuraciones
	// de SQLite y evitar escrituras simultáneas desde esta instancia de la aplicación.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping SQLite: %w", err)
	}
	if err := applyMigrations(ctx, db); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

// sqliteDSN construye la cadena de conexión de SQLite.
// Incluye las opciones necesarias para esperar cuando la base de datos está ocupada
// y para activar la validación de claves foráneas.
func sqliteDSN(path string) string {
	if path == ":memory:" {
		return "file::memory:?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)"
	}
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(path)}
	if len(path) >= 2 && path[1] == ':' {
		u.Path = "/" + filepath.ToSlash(path)
	}
	query := url.Values{}
	query.Add("_pragma", "busy_timeout(5000)")
	query.Add("_pragma", "foreign_keys(1)")
	u.RawQuery = query.Encode()
	return u.String()
}

// applyMigrations configura Goose y ejecuta las migraciones SQL pendientes.
// Los archivos se obtienen del sistema de archivos integrado en la aplicación.
func applyMigrations(ctx context.Context, db *sql.DB) error {
	if err := goose.SetDialect("sqlite3"); err != nil {
		return fmt.Errorf("configure goose: %w", err)
	}
	goose.SetBaseFS(migrationFiles)
	if err := goose.UpContext(ctx, db, "migrations"); err != nil {
		return fmt.Errorf("apply SQLite migrations: %w", err)
	}
	return nil
}
