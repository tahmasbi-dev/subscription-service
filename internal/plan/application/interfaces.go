package application

import (
	"context"
	"subscription-service/internal/plan/domain"

	"github.com/jackc/pgx/v5"
)

// EventPublisher is the port for publishing Plan domain events.
type EventPublisher interface {
	PublishPlanEvents(ctx context.Context, tx pgx.Tx, events ...domain.DomainEvent) error
}

// TransactionStarter abstracts the start of a database transaction.
// This interface is used to allow mocking in tests.
type TransactionStarter interface {
	BeginTx(ctx context.Context, opts pgx.TxOptions) (pgx.Tx, error)
}
