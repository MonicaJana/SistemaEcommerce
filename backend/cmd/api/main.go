package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	appservices "sistemaecommerce/backend/internal/application/services"
	sqliterepos "sistemaecommerce/backend/internal/infrastructure/sqlite/repositories"
	"sistemaecommerce/backend/internal/transport/http/handlers"
	"sistemaecommerce/backend/internal/transport/http/routes"
)

func main() {
	if err := run(); err != nil {
		slog.Error("API finalizada", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := loadProcessConfig()
	if err != nil {
		return err
	}

	db, err := openDatabase(cfg.dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: logLevel(cfg.logLevel)}))
	slog.SetDefault(logger)
	repositories := sqliterepos.NewRepositories(db)
	transactor := sqliterepos.NewTransactor(db)
	catalog := appservices.NewCatalogService(repositories.Products, repositories.Inventory, transactor)
	inventoryService := appservices.NewInventoryService(repositories.Products, repositories.Inventory)
	orders := appservices.NewOrderService(repositories.Products, repositories.Inventory, repositories.Orders, transactor)
	completion := appservices.NewOrderCompletionService(repositories.Orders, repositories.Sales, transactor)
	sales := appservices.NewSalesService(repositories.Sales)
	adminService := appservices.NewAdminService(repositories.Admins)
	sessions := appservices.NewSessionService(repositories.Sessions)
	handler := routes.New(handlers.Services{Catalog: catalog, Inventory: inventoryService, Orders: orders, Completion: completion, Sales: sales, Admin: adminService, Sessions: sessions}, cfg.sessionCookieSecure, cfg.corsAllowedOrigins)
	logger.Info("API lista", "address", cfg.httpAddr, "environment", cfg.appEnv)

	server := &http.Server{
		Addr:              cfg.httpAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serverErrors := make(chan error, 1)
	go func() {
		serverErrors <- server.ListenAndServe()
	}()

	select {
	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return server.Shutdown(shutdownCtx)
	}
}

func logLevel(value string) slog.Level {
	switch value {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
