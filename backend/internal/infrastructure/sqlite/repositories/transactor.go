package repositories

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"sistemaecommerce/backend/internal/application/ports"
)

type transactor struct{ db *sql.DB }

// NewTransactor creates the shared transaction coordinator for SQLite repositories.
func NewTransactor(db *sql.DB) ports.Transactor { return &transactor{db: db} }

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

func isBusy(err error) bool {
	var coded interface{ Code() int }
	return errors.As(err, &coded) && (coded.Code()&0xff == 5 || coded.Code()&0xff == 6)
}

var _ ports.Transactor = (*transactor)(nil)
