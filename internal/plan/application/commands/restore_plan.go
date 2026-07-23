package commands

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"subscription-service/internal/common/cache"
	"subscription-service/internal/plan/application"
	"subscription-service/pkg/logger"

	"subscription-service/internal/plan/domain"

	"github.com/jackc/pgx/v5"
)

// RestorePlanHandler handles restoring a soft‑deleted plan.
type RestorePlanHandler struct {
	repo      domain.Repository
	eventPub  application.EventPublisher
	txStarter application.TransactionStarter
	cache     cache.Cache
	logger    *slog.Logger
}

// NewRestorePlanHandler creates a new restore plan handler.
func NewRestorePlanHandler(
	repo domain.Repository,
	eventPub application.EventPublisher,
	txStarter application.TransactionStarter,
	cache cache.Cache,
	logger *slog.Logger,
) *RestorePlanHandler {
	return &RestorePlanHandler{
		repo:      repo,
		eventPub:  eventPub,
		txStarter: txStarter,
		cache:     cache,
		logger:    logger,
	}
}

// Handle executes the restore plan use case.
func (h *RestorePlanHandler) Handle(ctx context.Context, cmd RestorePlanCommand) (*application.PlanResponse, error) {
	// Get enriched logger from context, fallback to base logger
	log := logger.FromContext(ctx, h.logger)
	log = logger.WithComponent(log, "application")
	log = logger.WithHandler(log, "RestorePlan")
	log = logger.WithFields(log, map[string]interface{}{
		"use_case": "RestorePlan",
		"plan_id":  cmd.ID,
	})

	log.Info("starting restore plan use case")

	// 1. Start transaction
	tx, err := h.txStarter.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		log.Error("failed to begin transaction", slog.String("error", err.Error()))
		return nil, fmt.Errorf("failed to begin tx: %w", err)
	}
	defer func() {
		if rbErr := tx.Rollback(ctx); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
			log.Error("rollback failed", slog.String("error", rbErr.Error()))
		}
	}()

	// 2. Restore in the database (this sets deleted_at = NULL)
	if err = h.repo.Restore(ctx, cmd.ID); err != nil {
		log.Error("failed to restore in database", slog.Int64("plan_id", cmd.ID), slog.String("error", err.Error()))
		return nil, err
	}
	log.Debug("plan restored in database", slog.Int64("plan_id", cmd.ID))

	// 3. Fetch the restored plan (now active)
	plan, err := h.repo.GetByID(ctx, cmd.ID)
	if err != nil {
		log.Error("failed to fetch restored plan", slog.Int64("plan_id", cmd.ID), slog.String("error", err.Error()))
		return nil, err
	}
	if plan == nil {
		log.Warn("plan not found after restore", slog.Int64("plan_id", cmd.ID))
		return nil, domain.ErrPlanNotFound
	}

	// 4. Apply domain restore (sets IsActive = true, clears audit fields, adds event)
	if err = plan.Restore(cmd.UpdatedBy); err != nil {
		log.Warn("domain restore failed", slog.String("error", err.Error()))
		return nil, err
	}
	log.Debug("domain restore applied")

	// 5. Save the plan (so the event is persisted and the aggregate is fully updated)
	updated, err := h.repo.Save(ctx, tx, plan)
	if err != nil {
		log.Error("failed to save restored plan", slog.String("error", err.Error()))
		return nil, err
	}
	log.Debug("plan saved to database", slog.Int64("plan_id", updated.ID))

	// 6. Publish events
	events := updated.PullEvents()
	if len(events) > 0 {
		if err = h.eventPub.PublishPlanEvents(ctx, tx, events...); err != nil {
			log.Error("failed to publish events", slog.String("error", err.Error()))
			return nil, err
		}
		log.Info("events published", slog.Int("count", len(events)))
	}

	// 7. Commit
	if err = tx.Commit(ctx); err != nil {
		log.Error("commit failed", slog.String("error", err.Error()))
		return nil, fmt.Errorf("failed to commit tx: %w", err)
	}

	application.InvalidatePlanCache(ctx, h.cache)
	
	log.Info("plan restored successfully", slog.Int64("plan_id", updated.ID))

	resp := application.ToPlanResponse(plan)

	return resp, nil
}
