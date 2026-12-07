package repositories

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"sistemaecommerce/backend/internal/application/ports"
)

// transactor administra las transacciones de la base de datos SQLite.
type transactor struct{ db *sql.DB }

// NewTransactor crea el administrador de transacciones utilizado por los repositorios.
func NewTransactor(db *sql.DB) ports.Transactor { return &transactor{db: db} }

// WithinTransaction ejecuta una operación dentro de una transacción SQL.
// Si ocurre un error, revierte los cambios. Si SQLite está ocupado,
// intenta ejecutar nuevamente la operación hasta alcanzar el límite de intentos.
func (t *transactor) WithinTransaction(ctx context.Context, callback func(ports.TransactionRepositories) error) error {
	if callback == nil {
		return fmt.Errorf("transaction callback is nil")
	}
	const maxAttempts = 3
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("SQLite transaction context: %w", err)
		}
		err := t.withinOnce(ctx, callback)
		if err == nil || !isBusy(err) || attempt == maxAttempts {
			return err
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return fmt.Errorf("SQLite transaction context: %w", ctxErr)
		}
		timer := time.NewTimer(time.Duration(attempt*25) * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return fmt.Errorf("retry SQLite transaction: %w", ctx.Err())
		case <-timer.C:
			if err := ctx.Err(); err != nil {
				return fmt.Errorf("SQLite transaction context: %w", err)
			}
		}
	}
	return nil
}

// withinOnce ejecuta una operación en una única transacción.
// Confirma los cambios si todo termina correctamente y los revierte si ocurre un error.
func (t *transactor) withinOnce(ctx context.Context, callback func(ports.TransactionRepositories) error) error {
	tx, err := t.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin SQLite transaction: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()
	if err := callback(newRepositories(tx)); err != nil {
		return fmt.Errorf("transaction callback: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit SQLite transaction: %w", err)
	}
	committed = true
	return nil
}

// isBusy identifica errores de SQLite que indican que la base de datos
// está ocupada o bloqueada temporalmente.
func isBusy(err error) bool {
	var coded interface{ Code() int }
	return errors.As(err, &coded) && (coded.Code()&0xff == 5 || coded.Code()&0xff == 6)
}

// Comprueba en tiempo de compilación que transactor implemente ports.Transactor.
var _ ports.Transactor = (*transactor)(nil)
