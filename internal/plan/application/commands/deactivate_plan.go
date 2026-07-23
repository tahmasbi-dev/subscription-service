package commands

import (
	"context"
	"fmt"
	"log/slog"
	"subscription-service/internal/common/cache"
	"subscription-service/internal/plan/application"
	"subscription-service/pkg/logger"

	"subscription-service/internal/plan/domain"

	"github.com/jackc/pgx/v5"
)

// DeactivatePlanHandler handles deactivating a plan.
type DeactivatePlanHandler struct {
	repo      domain.Repository
	eventPub  application.EventPublisher
	txStarter application.TransactionStarter
	cache     cache.Cache
	logger    *slog.Logger
}

// NewDeactivatePlanHandler creates a new deactivate plan handler.
func NewDeactivatePlanHandler(
	repo domain.Repository,
	eventPub application.EventPublisher,
	txStarter application.TransactionStarter,
	cache cache.Cache,
	logger *slog.Logger,
) *DeactivatePlanHandler {
	return &DeactivatePlanHandler{
		repo:      repo,
		eventPub:  eventPub,
		txStarter: txStarter,
		cache:     cache,
		logger:    logger,
	}
}

// Handle executes the deactivate plan use case.
func (h *DeactivatePlanHandler) Handle(ctx context.Context, cmd DeactivatePlanCommand) (*application.PlanResponse, error) {
	// Get enriched logger from context, fallback to base logger
	log := logger.FromContext(ctx, h.logger)
	log = logger.WithComponent(log, "application")
	log = logger.WithHandler(log, "DeactivatePlan")
	log = logger.WithFields(log, map[string]interface{}{
		"use_case": "DeactivatePlan",
		"plan_id":  cmd.ID,
		"reason":   cmd.Reason,
	})

	log.Info("starting deactivate plan use case")

	// 1. Start transaction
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

	// 2. Retrieve existing plan
	plan, err := h.repo.GetByID(ctx, cmd.ID)
	if err != nil {
		log.Error("failed to get plan", slog.Int64("plan_id", cmd.ID), slog.String("error", err.Error()))
		return nil, err
	}
	if plan == nil {
		log.Warn("plan not found for deactivation", slog.Int64("plan_id", cmd.ID))
		return nil, domain.ErrPlanNotFound
	}

	// 3. Apply domain deactivation
	if err = plan.Deactivate(cmd.Reason, cmd.UpdatedBy); err != nil {
		log.Warn("domain deactivation failed", slog.String("error", err.Error()))
		return nil, err
	}
	log.Debug("domain deactivation applied")

	// 4. Save the updated plan
	updated, err := h.repo.Save(ctx, tx, plan)
	if err != nil {
		log.Error("failed to save deactivated plan", slog.String("error", err.Error()))
		return nil, err
	}
	log.Debug("plan saved to database", slog.Int64("plan_id", updated.ID))

	// 5. Publish events (PlanDeactivated is already added in Deactivate method)
	events := updated.PullEvents()
	if len(events) > 0 {
		if err = h.eventPub.PublishPlanEvents(ctx, tx, events...); err != nil {
			log.Error("failed to publish events", slog.String("error", err.Error()))
			return nil, err
		}
		log.Info("events published", slog.Int("count", len(events)))
	}

	// 6. Commit transaction
	if err = tx.Commit(ctx); err != nil {
		log.Error("commit failed", slog.String("error", err.Error()))
		return nil, fmt.Errorf("failed to commit tx: %w", err)
	}

	application.InvalidatePlanCache(ctx, h.cache)

	log.Info("plan deactivated successfully", slog.Int64("plan_id", updated.ID))

	resp := application.ToPlanResponse(plan)

	return resp, nil
}
