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

type AdminListSubscriptionsHandler struct {
	repo   domain.Repository
	cache  cache.Cache
	logger *slog.Logger
}

func NewAdminListSubscriptionsHandler(repo domain.Repository, cache cache.Cache, logger *slog.Logger) *AdminListSubscriptionsHandler {
	return &AdminListSubscriptionsHandler{repo: repo, cache: cache, logger: logger}
}

func (h *AdminListSubscriptionsHandler) Handle(ctx context.Context, query AdminListSubscriptionsQuery) (*application.AdminListSubscriptionsResponse, error) {
	log := logger.FromContext(ctx, h.logger)
	log = logger.WithComponent(log, "application")
	log = logger.WithHandler(log, "AdminListSubscriptions")
	log = logger.WithFields(log, map[string]interface{}{
		"use_case": "AdminListSubscriptions",
		"user_id":  query.UserID,
		"status":   query.Status,
		"page":     query.Page,
		"limit":    query.Limit,
	})

	filters := domain.ListFilters{
		UserID: query.UserID,
		PlanID: query.PlanID,
		Offset: (query.Page - 1) * query.Limit,
		Limit:  query.Limit,
	}
	if query.Status != "" {
		status, dErr := domain.ParseSubscriptionStatus(query.Status)
		if dErr != nil {
			log.Warn("invalid status filter", slog.String("status", query.Status))
			return nil, dErr
		}
		filters.Status = status
	}

	log.Info("listing subscriptions with filters")

	// build cache key (we'll cache all variants)
	key := cache.BuildAdminListKey(query.UserID, query.Status, query.PlanID, query.Page, query.Limit)

	// try cache
	cached, err := h.cache.Get(ctx, key)
	if err == nil && cached != "" {
		var resp application.AdminListSubscriptionsResponse
		if cErr := json.Unmarshal([]byte(cached), &resp); cErr == nil {
			return &resp, nil
		}
	}

	subs, total, err := h.repo.ListSubscriptions(ctx, filters)
	if err != nil {
		log.Error("failed to list subscriptions", slog.String("error", err.Error()))
		return nil, err
	}
	log.Info("subscriptions listed", slog.Int("count", len(subs)), slog.Int64("total", total))

	items := make([]*application.AdminSubscriptionResponse, len(subs))
	for i, sub := range subs {
		items[i] = application.ToAdminSubscriptionResponse(sub)
	}

	resp := &application.AdminListSubscriptionsResponse{
		Items:      items,
		TotalCount: int(total),
		Page:       query.Page,
		PageSize:   query.Limit,
	}

	// cache
	_ = h.cache.Set(ctx, key, resp, cache.TTLAdminList)

	return resp, nil
}
