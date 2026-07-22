package queries

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"subscription-service/internal/common/cache"
	planDomain "subscription-service/internal/plan/domain"
	"subscription-service/internal/subscription/application"
	"time"

	"subscription-service/internal/subscription/domain"
	"subscription-service/pkg/logger"
)

// GetSubscriptionStatusHandler handles the user's request to view their subscription status.
type GetSubscriptionStatusHandler struct {
	subRepo    domain.Repository
	planReader application.PlanReader
	cache      cache.Cache
	logger     *slog.Logger
}

func NewGetSubscriptionStatusHandler(
	subRepo domain.Repository,
	planReader application.PlanReader,
	cache cache.Cache,
	logger *slog.Logger,
) *GetSubscriptionStatusHandler {
	return &GetSubscriptionStatusHandler{
		subRepo:    subRepo,
		planReader: planReader,
		cache:      cache,
		logger:     logger,
	}
}

func (h *GetSubscriptionStatusHandler) Handle(ctx context.Context, query GetUserSubscriptionStatusQuery) (*application.SubscriptionStatusResponse, error) {
	log := logger.FromContext(ctx, h.logger)
	log = logger.WithComponent(log, "application")
	log = logger.WithHandler(log, "GetSubscriptionStatus")
	log = logger.WithFields(log, map[string]interface{}{
		"user_id": query.UserID,
	})

	log.Info("fetching subscription status")

	// Try cache
	key := cache.BuildUserStatusKey(query.UserID)
	cached, err := h.cache.Get(ctx, key)
	if err == nil && cached != "" {
		var resp application.SubscriptionStatusResponse
		if cErr := json.Unmarshal([]byte(cached), &resp); cErr == nil {
			return &resp, nil
		}
	}

	// Get the most recent subscription (active or not)
	sub, err := h.subRepo.GetLatestByUserID(ctx, query.UserID)
	if err != nil {
		log.Error("failed to get subscription", slog.String("error", err.Error()))
		return nil, err
	}

	// No subscription found – return a view indicating no subscription
	if sub == nil {
		log.Info("no subscription found for user")
		return &application.SubscriptionStatusResponse{
			HasSubscription: false,
			Message:         "No active subscription",
		}, nil
	}

	// Build the view
	view := &application.SubscriptionStatusResponse{
		HasSubscription:  true,
		ID:               sub.ID,
		PlanID:           sub.PlanID,
		Status:           sub.Status.String(),
		StartDate:        sub.StartDate.Format(time.RFC3339),
		EndDate:          sub.EndDate.Format(time.RFC3339),
		AutoRenewEnabled: sub.AutoRenewEnabled,
		RenewalCount:     sub.RenewalCount,
		LastRenewalDate:  sub.LastRenewalDate.Format(time.RFC3339),
		PaymentAmount:    sub.PaymentAmount,
		DiscountApplied:  sub.DiscountApplied,
	}

	// Compute days remaining
	now := time.Now()
	if sub.Status == domain.StatusActive && !now.After(sub.EndDate) {
		diff := sub.EndDate.Sub(now)
		view.DaysRemaining = int(diff.Hours() / 24)
		view.IsActive = true
		view.IsExpired = false
		view.IsCancelled = false
	} else {
		view.DaysRemaining = 0
		view.IsActive = false
		switch sub.Status {
		case domain.StatusExpired:
			view.IsExpired = true
			view.IsCancelled = false
			view.Message = "اشتراک شما منقضی شده است. لطفاً برای استفاده مجدد از امکانات ویژه، اشتراک خود را تمدید کنید."
		case domain.StatusCancelled:
			view.IsExpired = false
			view.IsCancelled = true
			view.Message = "اشتراک شما لغو شده است."
		default:
			view.IsExpired = false
			view.IsCancelled = false
			view.Message = "وضعیت اشتراک نامشخص است."
		}
	}

	// Get plan title
	if sub.PlanID != 0 {
		plan, pErr := h.planReader.GetByID(ctx, sub.PlanID)
		if pErr != nil && !errors.Is(pErr, planDomain.ErrPlanNotFound) {
			log.Warn("failed to get plan title", slog.String("error", pErr.Error()))
			view.PlanTitle = ""
		} else if plan != nil {
			view.PlanTitle = plan.Title
		} else {
			view.PlanTitle = ""
		}
	} else {
		view.PlanTitle = ""
	}

	// Cache (TTL 5 min = 300s)
	_ = h.cache.Set(ctx, key, view, cache.TTLStatus)

	log.Info("subscription status fetched",
		slog.String("status", sub.Status.String()),
		slog.Bool("active", view.IsActive),
		slog.Int("days_remaining", view.DaysRemaining),
	)

	return view, nil
}
