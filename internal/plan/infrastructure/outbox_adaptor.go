package infrastructure

import (
	"context"
	"subscription-service/internal/plan/domain"

	"subscription-service/internal/common/outbox"

	"github.com/jackc/pgx/v5"
)

type OutboxAdapter struct {
	outboxRepo outbox.Repository
}

func NewOutboxAdapter(outboxRepo outbox.Repository) *OutboxAdapter {
	return &OutboxAdapter{outboxRepo: outboxRepo}
}

// PublishPlanEvents implements application.EventPublisher.
// It stores events in the outbox with the "plan-events" topic.
func (a *OutboxAdapter) PublishPlanEvents(ctx context.Context, tx pgx.Tx, events ...domain.DomainEvent) error {
	for _, event := range events {
		msg, err := outbox.NewOutboxMessage("plan-events", event)
		if err != nil {
			return err
		}
		if err = a.outboxRepo.Save(ctx, tx, msg); err != nil {
			return err
		}
	}
	return nil
}
