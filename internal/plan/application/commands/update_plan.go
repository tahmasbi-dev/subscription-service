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

// UpdatePlanHandler handles updating an existing plan.
type UpdatePlanHandler struct {
	repo      domain.Repository
	eventPub  application.EventPublisher
	txStarter application.TransactionStarter
	cache     cache.Cache
	logger    *slog.Logger
}

// NewUpdatePlanHandler creates a new update plan handler.
func NewUpdatePlanHandler(
	repo domain.Repository,
	eventPub application.EventPublisher,
	txStarter application.TransactionStarter,
	cache cache.Cache,
	logger *slog.Logger,
) *UpdatePlanHandler {
	return &UpdatePlanHandler{
		repo:      repo,
		eventPub:  eventPub,
		txStarter: txStarter,
		cache:     cache,
		logger:    logger,
	}
}

// Handle executes the update plan use case.
func (h *UpdatePlanHandler) Handle(ctx context.Context, cmd UpdatePlanCommand) (*application.PlanResponse, error) {
	// Get enriched logger from context, fallback to base logger
	log := logger.FromContext(ctx, h.logger) // ensure FromContext accepts fallback
	log = logger.WithComponent(log, "application")
	log = logger.WithHandler(log, "UpdatePlan")
	log = logger.WithFields(log, map[string]interface{}{
		"use_case": "UpdatePlan",
		"plan_id":  cmd.ID,
		"title":    cmd.Title,
	})

	log.Info("starting update plan use case")

	// 1. Parse and validate command fields
	planType, err := domain.ParsePlanType(cmd.Type)
	if err != nil {
		log.Warn("invalid plan type", slog.String("type", cmd.Type), slog.String("error", err.Error()))
		return nil, err
	}
	price, err := domain.NewMoney(cmd.PriceAmount, "IRR")
	if err != nil {
		log.Warn("invalid price", slog.Int64("price", cmd.PriceAmount), slog.String("error", err.Error()))
		return nil, err
	}
	discount, err := domain.NewDiscountPercent(cmd.RenewalDiscount)
	if err != nil {
		log.Warn("invalid discount", slog.Int("discount", cmd.RenewalDiscount), slog.String("error", err.Error()))
		return nil, err
	}

	// 2. Start transaction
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

	// 3. Retrieve existing plan
	existing, err := h.repo.GetByID(ctx, cmd.ID)
	if err != nil {
		log.Error("failed to get existing plan", slog.Int64("plan_id", cmd.ID), slog.String("error", err.Error()))
		return nil, err
	}
	if existing == nil {
		log.Warn("plan not found for update", slog.Int64("plan_id", cmd.ID))
		return nil, domain.ErrPlanNotFound
	}

	if existing.Title != cmd.Title {
		exists, Eerr := h.repo.ExistsByTitle(ctx, cmd.Title)
		if Eerr != nil {
			return nil, Eerr
		}
		if exists {
			return nil, domain.ErrDuplicatePlanTitle
		}
	}

	// 4. Apply domain updates
	if err = existing.Update(
		cmd.Title,
		planType,
		price,
		cmd.AllowedRoles,
		discount,
		cmd.AutoRenewDefault,
		cmd.Description,
		cmd.UpdatedBy,
	); err != nil {
		log.Warn("domain update failed", slog.String("error", err.Error()))
		return nil, err
	}
	log.Debug("domain update applied")

	// 5. Save the updated plan
	updated, err := h.repo.Save(ctx, tx, existing)
	if err != nil {
		log.Error("failed to save updated plan", slog.String("error", err.Error()))
		return nil, err
	}
	log.Debug("plan saved to database", slog.Int64("plan_id", updated.ID))

	// 6. Publish events (PlanUpdated is already added in Update method)
	events := updated.PullEvents()
	if len(events) > 0 {
		if err = h.eventPub.PublishPlanEvents(ctx, tx, events...); err != nil {
			log.Error("failed to publish events", slog.String("error", err.Error()))
			return nil, err
		}
		log.Info("events published", slog.Int("count", len(events)))
	}

	// 7. Commit transaction
	if err = tx.Commit(ctx); err != nil {
		log.Error("commit failed", slog.String("error", err.Error()))
		return nil, fmt.Errorf("failed to commit tx: %w", err)
	}

	application.InvalidatePlanCache(ctx, h.cache)

	log.Info("plan updated successfully", slog.Int64("plan_id", updated.ID))

	resp := application.ToPlanResponse(updated)

	return resp, nil
}
