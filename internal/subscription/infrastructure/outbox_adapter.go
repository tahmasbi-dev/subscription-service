package infrastructure

import (
	"context"
	"subscription-service/internal/subscription/domain"

	"subscription-service/internal/common/outbox"

	"github.com/jackc/pgx/v5"
)

type OutboxAdapter struct {
	outboxRepo outbox.Repository
}

func NewOutboxAdapter(outboxRepo outbox.Repository) *OutboxAdapter {
	return &OutboxAdapter{outboxRepo: outboxRepo}
}

func (a *OutboxAdapter) PublishSubscriptionEvents(ctx context.Context, tx pgx.Tx, events ...domain.DomainEvent) error {
	for _, event := range events {
		msg, err := outbox.NewOutboxMessage("subscription-events", event)
		if err != nil {
			return err
		}
		if err = a.outboxRepo.Save(ctx, tx, msg); err != nil {
			return err
		}
	}
	return nil
}
