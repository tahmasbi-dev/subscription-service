package commands

import (
	"context"
	"log/slog"
	"subscription-service/internal/common/cache"
	"subscription-service/internal/subscription/application"
	"time"

	"subscription-service/internal/subscription/domain"
	"subscription-service/pkg/logger"

	"github.com/jackc/pgx/v5"
)

type CancelPendingSubscriptionsHandler struct {
	repo      domain.Repository
	eventPub  application.EventPublisher
	txStarter application.TransactionStarter
	cache     cache.Cache
	logger    *slog.Logger
}

func NewCancelPendingSubscriptionsHandler(
	repo domain.Repository,
	eventPub application.EventPublisher,
	txStarter application.TransactionStarter,
	cache cache.Cache,
	logger *slog.Logger,
) *CancelPendingSubscriptionsHandler {
	return &CancelPendingSubscriptionsHandler{
		repo:      repo,
		eventPub:  eventPub,
		txStarter: txStarter,
		cache:     cache,
		logger:    logger,
	}
}

// Run cancels pending subscriptions that are older than 30 minutes.
func (h *CancelPendingSubscriptionsHandler) Run(ctx context.Context) error {
	log := logger.FromContext(ctx, h.logger)
	log = logger.WithComponent(log, "application")
	log = logger.WithHandler(log, "CancelPendingSubscriptions")

	cutoff := time.Now().Add(-30 * time.Minute)
	subs, err := h.repo.ListPendingOlderThan(ctx, cutoff)
	if err != nil {
		log.Error("failed to list pending subscriptions", "error", err)
		return err
	}
	if len(subs) == 0 {
		return nil
	}
	log.Info("cancelling pending subscriptions", "count", len(subs))

	for _, sub := range subs {
		if err := sub.MarkAsFailed("payment_timeout"); err != nil {
			log.Error("failed to mark pending as failed", "sub_id", sub.ID, "error", err)
			continue
		}
		if err := h.saveWithEvents(ctx, sub); err != nil {
			log.Error("failed to save cancelled pending", "sub_id", sub.ID, "error", err)
		}
	}

	return nil
}

func (h *CancelPendingSubscriptionsHandler) saveWithEvents(ctx context.Context, sub *domain.Subscription) error {
	tx, err := h.txStarter.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	saved, err := h.repo.Save(ctx, tx, sub)
	if err != nil {
		return err
	}
	events := saved.PullEvents()
	if len(events) > 0 {
		if err := h.eventPub.PublishSubscriptionEvents(ctx, tx, events...); err != nil {
			return err
		}
	}

	application.InvalidateSubscriptionCache(ctx, h.cache, sub.UserID, sub.ID)

	return tx.Commit(ctx)
}
