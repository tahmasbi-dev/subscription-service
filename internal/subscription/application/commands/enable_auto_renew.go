package commands

import (
	"context"
	"fmt"
	"log/slog"
	"subscription-service/internal/common/cache"
	"subscription-service/internal/subscription/application"

	"github.com/jackc/pgx/v5"

	"subscription-service/internal/subscription/domain"
	"subscription-service/pkg/logger"
)

type EnableAutoRenewHandler struct {
	repo      domain.Repository
	eventPub  application.EventPublisher
	txStarter application.TransactionStarter
	cache     cache.Cache
	logger    *slog.Logger
}

func NewEnableAutoRenewHandler(
	repo domain.Repository,
	eventPub application.EventPublisher,
	txStarter application.TransactionStarter,
	cache cache.Cache,
	logger *slog.Logger,
) *EnableAutoRenewHandler {
	return &EnableAutoRenewHandler{
		repo:      repo,
		eventPub:  eventPub,
		txStarter: txStarter,
		cache:     cache,
		logger:    logger,
	}
}

func (h *EnableAutoRenewHandler) Handle(ctx context.Context, cmd EnableAutoRenewCommand) (*application.AdminSubscriptionResponse, error) {
	log := logger.FromContext(ctx, h.logger)
	log = logger.WithComponent(log, "application")
	log = logger.WithHandler(log, "EnableAutoRenew")
	log = logger.WithFields(log, map[string]interface{}{
		"use_case": "EnableAutoRenew",
		"user_id":  cmd.UserID,
	})

	log.Info("starting enable auto-renew")

	// Retrieve active subscription.
	sub, err := h.repo.GetActiveByUserID(ctx, cmd.UserID)
	if err != nil {
		log.Error("failed to get active subscription", slog.String("error", err.Error()))
		return nil, err
	}
	if sub == nil {
		log.Warn("no active subscription found")
		return nil, domain.ErrNoActiveSubscription
	}

	// Apply domain logic.
	if err := sub.EnableAutoRenew(); err != nil {
		log.Warn("domain enable auto-renew failed", slog.String("error", err.Error()))
		return nil, err
	}
	log.Debug("domain auto-renew enabled")

	// Start transaction.
	tx, err := h.txStarter.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		log.Error("failed to begin transaction", slog.String("error", err.Error()))
		return nil, fmt.Errorf("failed to begin tx: %w", err)
	}
	defer func() {
		if rbErr := tx.Rollback(ctx); rbErr != nil && rbErr != pgx.ErrTxClosed {
			log.Error("rollback failed", slog.String("error", rbErr.Error()))
		}
	}()

	// Save the updated subscription.
	saved, err := h.repo.Save(ctx, tx, sub)
	if err != nil {
		log.Error("failed to save subscription", slog.String("error", err.Error()))
		return nil, err
	}
	log.Debug("subscription saved", slog.String("sub_id", saved.ID))

	// Note: EnableAutoRenew does NOT emit an event, so events slice will be empty.
	// We still handle it for consistency.
	events := saved.PullEvents()
	if len(events) > 0 {
		if err := h.eventPub.PublishSubscriptionEvents(ctx, tx, events...); err != nil {
			log.Error("failed to publish events", slog.String("error", err.Error()))
			return nil, err
		}
		log.Info("events published", slog.Int("count", len(events)))
	}

	// Commit transaction.
	if err := tx.Commit(ctx); err != nil {
		log.Error("commit failed", slog.String("error", err.Error()))
		return nil, fmt.Errorf("failed to commit tx: %w", err)
	}

	application.InvalidateSubscriptionCache(ctx, h.cache, sub.UserID, sub.ID)
	
	log.Info("auto-renew enabled successfully", slog.String("sub_id", saved.ID))

	return application.ToAdminSubscriptionResponse(saved), nil
}
