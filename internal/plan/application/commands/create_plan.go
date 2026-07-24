package commands

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"subscription-service/internal/common/cache"
	"subscription-service/internal/plan/application"
	"subscription-service/pkg/logger"
	"time"

	"subscription-service/internal/plan/domain"

	"github.com/jackc/pgx/v5"
)

type CreatePlanHandler struct {
	repo      domain.Repository
	eventPub  application.EventPublisher
	txStarter application.TransactionStarter
	cache     cache.Cache
	logger    *slog.Logger
}

// NewCreatePlanHandler creates a new handler.
func NewCreatePlanHandler(
	repo domain.Repository,
	eventPub application.EventPublisher,
	txStarter application.TransactionStarter,
	cache cache.Cache,
	logger *slog.Logger,
) *CreatePlanHandler {
	return &CreatePlanHandler{
		repo:      repo,
		eventPub:  eventPub,
		txStarter: txStarter,
		cache:     cache,
		logger:    logger,
	}
}

func (h *CreatePlanHandler) Handle(ctx context.Context, cmd CreatePlanCommand) (*application.PlanResponse, error) {
	start := time.Now()

	// get enriched logger from context
	log := logger.FromContext(ctx, h.logger)
	if log == nil {
		log = h.logger
	}

	log.Info("starting create plan use case")

	log = logger.WithComponent(log, "application")
	log = logger.WithHandler(log, "CreatePlan")

	// add use‑case specific fields
	log = logger.WithFields(log, map[string]interface{}{
		"use_case": "CreatePlan",
		"title":    cmd.Title,
	})

	cmd.Title = strings.TrimSpace(cmd.Title)

	// Check duplicate title
	exists, err := h.repo.ExistsByTitle(ctx, cmd.Title)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, domain.ErrDuplicatePlanTitle
	}

	// validate and build aggregate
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
	plan, err := domain.NewPlan(
		cmd.Title, planType, price, cmd.AllowedRoles,
		discount, cmd.AutoRenewDefault, cmd.Description, cmd.CreatedBy,
	)
	if err != nil {
		log.Warn("failed to create plan aggregate", slog.String("error", err.Error()))
		return nil, err
	}

	// start transaction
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

	// save plan
	plan, err = h.repo.Save(ctx, tx, plan)
	if err != nil {
		log.Error("failed to save plan", slog.String("error", err.Error()))
		return nil, err
	}
	log.Debug("plan saved to database", slog.Int64("plan_id", plan.ID))

	// add created event and publish
	plan.AddEvent(domain.NewPlanCreatedEvent(plan.ID, plan.Title, plan.Type))
	events := plan.PullEvents()
	if len(events) > 0 {
		if err = h.eventPub.PublishPlanEvents(ctx, tx, events...); err != nil {
			log.Error("failed to publish events", slog.String("error", err.Error()))
			return nil, err
		}
		log.Info("events published", slog.Int("count", len(events)))
	}

	if err = tx.Commit(ctx); err != nil {
		log.Error("commit failed", slog.String("error", err.Error()))
		return nil, fmt.Errorf("failed to commit tx: %w", err)
	}
	log.Info("transaction committed")

	application.InvalidatePlanCache(ctx, h.cache)

	log.Info("plan created successfully",
		slog.Int64("plan_id", plan.ID),
		slog.Duration("duration", time.Since(start)),
	)
	resp := application.ToPlanResponse(plan)
	return resp, nil
}
