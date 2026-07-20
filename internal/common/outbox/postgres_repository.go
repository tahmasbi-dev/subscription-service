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

func NewOutboxRepository(queries *postgres.Queries) *OutboxRepository {
	return &OutboxRepository{queries: queries}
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

// ListPending retrieves messages that are not yet published and not locked.
func (o *OutboxRepository) ListPending(ctx context.Context, limit int) ([]*OutboxMessage, error) {
	dbMessages, err := o.queries.ListPendingOutboxMessages(ctx, int32(limit))
	if err != nil {
		return nil, fmt.Errorf("failed to list pending messages: %w", err)
	}
	messages := make([]*OutboxMessage, len(dbMessages))
	for i, db := range dbMessages {
		messages[i] = &OutboxMessage{
			ID:          db.ID,
			EventID:     db.EventID.String(),
			AggregateID: db.AggregateID,
			EventType:   db.EventType,
			Topic:       db.Topic,
			Payload:     db.Payload,
			CreatedAt:   db.CreatedAt.Time,
			PublishedAt: postgres.FromPgTimestamptz(db.PublishedAt),
			RetryCount:  int(db.RetryCount),
			LockedAt:    postgres.FromPgTimestamptz(db.LockedAt),
			LockedBy:    postgres.FromPgText(db.LockedBy),
		}
	}
	return messages, nil
}

// LockMessages attempts to lock pending messages for processing.
func (o *OutboxRepository) LockMessages(ctx context.Context, workerID string, limit int) ([]*OutboxMessage, error) {
	now := time.Now().UTC()
	staleCutoff := now.Add(-5 * time.Minute)

	locked, err := o.queries.LockOutboxMessages(ctx, postgres.LockOutboxMessagesParams{
		LockedAt:    pgtype.Timestamptz{Time: now, Valid: true},
		LockedBy:    postgres.ToPgText(&workerID),
		StaleCutoff: pgtype.Timestamptz{Time: staleCutoff, Valid: true},
		Limit:       int32(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to lock messages: %w", err)
	}

	messages := make([]*OutboxMessage, len(locked))
	for i, db := range locked {
		messages[i] = &OutboxMessage{
			ID:          db.ID,
			EventID:     db.EventID.String(),
			AggregateID: db.AggregateID,
			EventType:   db.EventType,
			Topic:       db.Topic,
			Payload:     db.Payload,
			CreatedAt:   db.CreatedAt.Time,
			PublishedAt: postgres.FromPgTimestamptz(db.PublishedAt),
			RetryCount:  int(db.RetryCount),
			LockedAt:    &now,
			LockedBy:    workerID,
		}
	}
	return messages, nil
}

// MarkPublished updates the message as published within a transaction.
func (o *OutboxRepository) MarkPublished(ctx context.Context, tx pgx.Tx, msgID int64) error {
	qtx := o.queries.WithTx(tx)
	now := pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true}
	return qtx.MarkOutboxMessagePublished(ctx, postgres.MarkOutboxMessagePublishedParams{
		PublishedAt: now,
		ID:          msgID,
	})
}

// DeletePublished removes messages published before the given time.
func (o *OutboxRepository) DeletePublished(ctx context.Context, olderThan time.Time) error {
	cutoff := pgtype.Timestamptz{Time: olderThan, Valid: true}
	return o.queries.DeletePublishedOutboxMessages(ctx, cutoff)
}

// UnlockStaleMessages releases locks older than the given cutoff.
func (o *OutboxRepository) UnlockStaleMessages(ctx context.Context, olderThan time.Time) error {
	cutoff := pgtype.Timestamptz{Time: olderThan, Valid: true}
	return o.queries.UnlockStaleOutboxMessages(ctx, cutoff)
}

// IncrementRetryCount increases retry count and releases the lock.
func (o *OutboxRepository) IncrementRetryCount(ctx context.Context, msgID int64) error {
	return o.queries.IncrementOutboxRetryCount(ctx, msgID)
}
