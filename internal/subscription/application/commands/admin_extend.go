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

type AdminExtendSubscriptionHandler struct {
	repo      domain.Repository
	eventPub  application.EventPublisher
	txStarter application.TransactionStarter
	cache     cache.Cache
	logger    *slog.Logger
}

func NewAdminExtendSubscriptionHandler(
	repo domain.Repository,
	eventPub application.EventPublisher,
	txStarter application.TransactionStarter,
	cache cache.Cache,
	logger *slog.Logger,
) *AdminExtendSubscriptionHandler {
	return &AdminExtendSubscriptionHandler{
		repo:      repo,
		eventPub:  eventPub,
		txStarter: txStarter,
		cache:     cache,
		logger:    logger,
	}
}

func (h *AdminExtendSubscriptionHandler) Handle(ctx context.Context, cmd AdminExtendSubscriptionCommand) (*application.AdminSubscriptionResponse, error) {
	log := logger.FromContext(ctx, h.logger)
	log = logger.WithComponent(log, "application")
	log = logger.WithHandler(log, "AdminExtendSubscription")
	log = logger.WithFields(log, map[string]interface{}{
		"use_case": "AdminExtendSubscription",
		"sub_id":   cmd.SubscriptionID,
		"days":     cmd.Days,
		"admin_id": cmd.AdminID,
	})

	log.Info("admin extend subscription started")

	// Retrieve subscription.
	sub, err := h.repo.GetByID(ctx, cmd.SubscriptionID)
	if err != nil {
		log.Error("failed to get subscription", slog.String("error", err.Error()))
		return nil, err
	}
	if sub == nil {
		log.Warn("subscription not found")
		return nil, domain.ErrSubscriptionNotFound
	}
	if sub.Status != domain.StatusActive {
		log.Warn("subscription is not active", slog.String("status", sub.Status.String()))
		return nil, domain.ErrSubscriptionNotActive
	}

	// Apply domain extension.
	if err := sub.AdminExtend(cmd.Days, cmd.AdminID); err != nil {
		log.Warn("domain extend failed", slog.String("error", err.Error()))
		return nil, err
	}
	log.Debug("domain extend applied", slog.Int("days", cmd.Days), slog.Time("new_end_date", sub.EndDate))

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

	// Publish events.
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

	log.Info("subscription extended successfully", slog.String("sub_id", saved.ID), slog.Time("new_end_date", saved.EndDate))

	resp := application.ToAdminSubscriptionResponse(saved)

	return resp, nil
}
