package outbox

import (
	"context"
	"fmt"
	"subscription-service/internal/infrastructure/postgres"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// OutboxRepository implements outbox.Repository for PostgreSQL.
type OutboxRepository struct {
	queries *postgres.Queries
}

func (o *OutboxRepository) Save(ctx context.Context, tx pgx.Tx, msg *OutboxMessage) error {
	qtx := o.queries.WithTx(tx)

	var eventID pgtype.UUID
	if err := eventID.Scan(msg.EventID); err != nil {
		return fmt.Errorf("invalid event ID: %w", err)
	}

	createdAt := postgres.ToPgTimestamptz(&msg.CreatedAt)
	updatedAt := postgres.ToPgTimestamptz(&msg.CreatedAt)

	params := postgres.CreateOutboxMessageParams{
		EventID:     eventID,
		AggregateID: msg.AggregateID,
		EventType:   msg.EventType,
		Topic:       msg.Topic,
		Payload:     []byte(msg.Payload),
		CreatedAt:   createdAt,
		UpdatedAt:   updatedAt,
	}

	_, err := qtx.CreateOutboxMessage(ctx, params)
	if err != nil {
		return fmt.Errorf("failed to save outbox message: %w", err)
	}

	return nil
}

func (o *OutboxRepository) ListPending(ctx context.Context, limit int) ([]*OutboxMessage, error) {
	//TODO implement me
	panic("implement me")
}

func (o *OutboxRepository) LockMessages(ctx context.Context, workerID string, limit int) ([]*OutboxMessage, error) {
	//TODO implement me
	panic("implement me")
}

func (o *OutboxRepository) MarkPublished(ctx context.Context, tx pgx.Tx, msgID int64) error {
	//TODO implement me
	panic("implement me")
}

func (o *OutboxRepository) DeletePublished(ctx context.Context, olderThan time.Time) error {
	//TODO implement me
	panic("implement me")
}

func (o *OutboxRepository) UnlockStaleMessages(ctx context.Context, olderThan time.Time) error {
	//TODO implement me
	panic("implement me")
}

// NewOutboxRepository creates a new instance.
func NewOutboxRepository(queries *postgres.Queries) *OutboxRepository {
	return &OutboxRepository{queries: queries}
}
