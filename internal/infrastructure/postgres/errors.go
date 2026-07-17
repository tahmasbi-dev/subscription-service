package postgres

import (
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	ErrDuplicate      = errors.New("duplicate entry")
	ErrForeignKey     = errors.New("foreign key violation")
	ErrNotNull        = errors.New("not-null violation")
	ErrCheck          = errors.New("check constraint violation")
	ErrDeadlock       = errors.New("deadlock detected")
	ErrTimeout        = errors.New("operation timed out")
	ErrConnectionLost = errors.New("database connection lost")
	ErrUnknown        = errors.New("unknown database error")
)

// Map converts any database error into a known infrastructure error.
// It wraps the error so that errors.Is() works correctly.
func Map(err error) error {
	if err == nil {
		return nil
	}

	// pgx.ErrNoRows is handled separately by the caller.
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}

	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		// Non‑PostgreSQL error – wrap with ErrUnknown and keep the original message.
		return fmt.Errorf("%w: %v", ErrUnknown, err)
	}

	switch pgErr.Code {
	case "23505": // unique_violation
		return fmt.Errorf("%s on table %s: %w", pgErr.ConstraintName, pgErr.TableName, ErrDuplicate)
	case "23503": // foreign_key_violation
		return fmt.Errorf("%s on table %s: %w", pgErr.ConstraintName, pgErr.TableName, ErrForeignKey)
	case "23502": // not_null_violation
		return fmt.Errorf("%s on table %s: %w", pgErr.ColumnName, pgErr.TableName, ErrNotNull)
	case "23514": // check_violation
		return fmt.Errorf("%s on table %s: %w", pgErr.ConstraintName, pgErr.TableName, ErrCheck)
	case "40P01": // deadlock_detected
		return fmt.Errorf("%w", ErrDeadlock)
	case "57014": // query_canceled
		return fmt.Errorf("%w", ErrTimeout)
	case "08000", "08003": // connection errors
		return fmt.Errorf("%w", ErrConnectionLost)
	default:
		// Unknown PostgreSQL error – wrap with ErrUnknown.
		return fmt.Errorf("[%s] %s: %w", pgErr.Code, pgErr.Message, ErrUnknown)
	}
}
