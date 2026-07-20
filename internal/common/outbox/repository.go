package outbox

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

//go:generate go run go.uber.org/mock/mockgen@latest -destination=../mocks/mock_repository.go -package=mocks . Repository

// Repository defines the persistence operations for outbox messages.
type Repository interface {
	// Save stores an outbox message within an existing transaction.
	// It expects a pgx.Tx to be passed in.
	Save(ctx context.Context, tx pgx.Tx, msg *OutboxMessage) error

	// ListPending retrieves messages that are not yet published and not locked.
	// Limits the number returned for batch processing.
	ListPending(ctx context.Context, limit int) ([]*OutboxMessage, error)

	// LockMessages attempts to acquire a lock on a batch of pending messages.
	// Returns the number of messages successfully locked.
	LockMessages(ctx context.Context, workerID string, limit int) ([]*OutboxMessage, error)

	// MarkPublished updates the message status to published within a transaction.
	MarkPublished(ctx context.Context, tx pgx.Tx, msgID int64) error

	// DeletePublished removes messages that have been successfully published.
	// Useful for cleaning up old records.
	DeletePublished(ctx context.Context, olderThan time.Time) error

	// UnlockStaleMessages releases locks that have been held for too long.
	// This prevents starvation when a worker dies.
	UnlockStaleMessages(ctx context.Context, olderThan time.Time) error

	IncrementRetryCount(ctx context.Context, msgID int64) error
}
