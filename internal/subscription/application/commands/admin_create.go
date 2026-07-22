package commands

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"subscription-service/internal/common/cache"
	planDomain "subscription-service/internal/plan/domain"
	"subscription-service/internal/subscription/application"
	subDomain "subscription-service/internal/subscription/domain"
	"subscription-service/pkg/logger"
	"time"

	"github.com/jackc/pgx/v5"
)

type AdminCreateSubscriptionHandler struct {
	planRepo  application.PlanReader
	subRepo   subDomain.Repository
	eventPub  application.EventPublisher
	txStarter application.TransactionStarter
	cache     cache.Cache
	logger    *slog.Logger
}

func NewAdminCreateSubscriptionHandler(
	planRepo application.PlanReader,
	subRepo subDomain.Repository,
	eventPub application.EventPublisher,
	txStarter application.TransactionStarter,
	cache cache.Cache,
	logger *slog.Logger,
) *AdminCreateSubscriptionHandler {
	return &AdminCreateSubscriptionHandler{
		planRepo:  planRepo,
		subRepo:   subRepo,
		eventPub:  eventPub,
		txStarter: txStarter,
		cache:     cache,
		logger:    logger,
	}
}

func (h *AdminCreateSubscriptionHandler) Handle(ctx context.Context, cmd AdminCreateSubscriptionCommand) (*application.AdminCreateSubscriptionResponse, error) {
	log := logger.FromContext(ctx, h.logger)
	log = logger.WithComponent(log, "application")
	log = logger.WithHandler(log, "AdminCreateSubscription")
	log = logger.WithFields(log, map[string]interface{}{
		"use_case": "AdminCreateSubscription",
		"user_id":  cmd.UserID,
		"plan_id":  cmd.PlanID,
	})

	log.Info("starting admin create subscription")

	// Get plan to determine duration and price.
	plan, err := h.planRepo.GetByID(ctx, cmd.PlanID)
	if err != nil {
		if errors.Is(err, planDomain.ErrPlanNotFound) {
			return nil, subDomain.ErrPlanNotFound
		}
		log.Error("failed to get plan", slog.Int64("plan_id", cmd.PlanID), slog.String("error", err.Error()))
		return nil, err
	}
	if plan == nil {
		return nil, subDomain.ErrPlanNotFound
	}
	if !plan.IsActive {
		return nil, subDomain.ErrPlanNotActivated
	}

	// Calculate duration.
	duration := plan.GetDurationForPlan()

	// Determine payment amount and discount.
	paymentAmount := cmd.PaymentAmount
	if paymentAmount == 0 {
		paymentAmount = plan.PriceAmount
	}
	discountApplied := cmd.DiscountApplied
	if discountApplied < 0 || discountApplied > 100 {
		return nil, subDomain.ErrInvalidInput
	}

	// Create pending subscription.
	sub, err := subDomain.NewSubscription(cmd.UserID, cmd.PlanID, cmd.AutoRenew)
	if err != nil {
		log.Warn("failed to create subscription", slog.String("error", err.Error()))
		return nil, err
	}

	// Activate with admin dates.
	startDate := cmd.StartDate
	if startDate.IsZero() {
		startDate = time.Now()
	}
	endDate := cmd.EndDate
	if endDate.IsZero() {
		endDate = startDate.AddDate(0, 0, duration.Days)
	}
	if err = sub.AdminActivate(duration, startDate, endDate, paymentAmount, discountApplied); err != nil {
		log.Warn("domain activation failed", slog.String("error", err.Error()))
		return nil, err
	}

	// Save via transaction.
	tx, err := h.txStarter.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		log.Error("failed to begin tx", slog.String("error", err.Error()))
		return nil, fmt.Errorf("failed to begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	saved, err := h.subRepo.Save(ctx, tx, sub)
	if err != nil {
		log.Error("failed to save subscription", slog.String("error", err.Error()))
		return nil, err
	}

	// Publish events.
	events := saved.PullEvents()
	if len(events) > 0 {
		if err = h.eventPub.PublishSubscriptionEvents(ctx, tx, events...); err != nil {
			log.Error("failed to publish events", slog.String("error", err.Error()))
			return nil, err
		}
	}

	if err = tx.Commit(ctx); err != nil {
		log.Error("commit failed", slog.String("error", err.Error()))
		return nil, fmt.Errorf("commit failed: %w", err)
	}

	log.Info("subscription created successfully", slog.String("subscription_id", saved.ID))

	application.InvalidateSubscriptionCache(ctx, h.cache, cmd.UserID, saved.ID)

	resp := application.AdminCreateSubscriptionResponse{
		ID:               saved.ID,
		UserID:           saved.UserID,
		PlanID:           saved.PlanID,
		Status:           saved.Status.String(),
		StartDate:        saved.StartDate,
		EndDate:          saved.EndDate,
		AutoRenewEnabled: saved.AutoRenewEnabled,
		PaymentAmount:    saved.PaymentAmount,
		DiscountApplied:  saved.DiscountApplied,
		CreatedAt:        saved.CreatedAt,
		UpdatedAt:        saved.UpdatedAt,
	}
	return &resp, nil
}
