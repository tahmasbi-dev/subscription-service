package queries

import (
	"context"
	"encoding/json"
	"log/slog"
	"subscription-service/internal/common/cache"
	"subscription-service/internal/subscription/application"
	"subscription-service/internal/subscription/domain"
	"subscription-service/pkg/logger"
)

type AdminGetSubscriptionHandler struct {
	planReader application.PlanReader
	repo       domain.Repository
	cache      cache.Cache
	logger     *slog.Logger
}

func NewAdminGetSubscriptionHandler(planReader application.PlanReader, cache cache.Cache, repo domain.Repository, logger *slog.Logger) *AdminGetSubscriptionHandler {
	return &AdminGetSubscriptionHandler{planReader: planReader, cache: cache, repo: repo, logger: logger}
}

func (h *AdminGetSubscriptionHandler) Handle(ctx context.Context, query GetSubscriptionByIDQuery) (*application.AdminSubscriptionResponse, error) {
	log := logger.FromContext(ctx, h.logger)
	log = logger.WithComponent(log, "application")
	log = logger.WithHandler(log, "AdminGetSubscription")
	log = logger.WithFields(log, map[string]interface{}{
		"use_case": "AdminGetSubscription",
		"sub_id":   query.SubscriptionID,
	})

	// try cache
	key := cache.BuildAdminGetKey(query.SubscriptionID)
	cached, err := h.cache.Get(ctx, key)
	if err == nil && cached != "" {
		var resp application.AdminSubscriptionResponse
		if cErr := json.Unmarshal([]byte(cached), &resp); cErr == nil {
			return &resp, nil
		}
	}

	log.Info("getting subscription by ID")
	sub, err := h.repo.GetByID(ctx, query.SubscriptionID)
	if err != nil {
		log.Error("failed to get subscription", slog.String("error", err.Error()))
		return nil, err
	}
	plan, err := h.planReader.GetByID(ctx, sub.PlanID)
	if err != nil {
		log.Error("failed to get plan", slog.String("error", err.Error()))
		return nil, err
	}

	log.Info("subscription retrieved", slog.String("status", sub.Status.String()))

	resp := application.ToAdminSubscriptionResponse(sub)
	resp.PlanTitle = plan.Title

	// cache
	_ = h.cache.Set(ctx, key, resp, cache.TTLAdminGet)

	return resp, nil
}
