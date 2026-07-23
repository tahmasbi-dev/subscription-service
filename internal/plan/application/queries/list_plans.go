package queries

import (
	"context"
	"encoding/json"
	"log/slog"
	"subscription-service/internal/common/cache"
	"subscription-service/internal/plan/application"
	"subscription-service/internal/plan/domain"
	"subscription-service/pkg/logger"
)

// ListPlansHandler handles listing plans with optional role filter.
type ListPlansHandler struct {
	repo   domain.Repository
	cache  cache.Cache
	logger *slog.Logger
}

// NewListPlansHandler creates a new list plans handler.
func NewListPlansHandler(repo domain.Repository, cache cache.Cache, logger *slog.Logger) *ListPlansHandler {
	return &ListPlansHandler{repo: repo, cache: cache, logger: logger}
}

// Handle executes the list plans use case.
func (h *ListPlansHandler) Handle(ctx context.Context, query ListPlansQuery) ([]*application.PlanResponse, error) {
	// Get enriched logger from context, fallback to base logger
	log := logger.FromContext(ctx, h.logger)
	log = logger.WithComponent(log, "application")
	log = logger.WithHandler(log, "ListPlans")
	log = logger.WithFields(log, map[string]interface{}{
		"use_case": "ListPlans",
		"roles":    query.Role,
	})

	log.Info("starting list plans use case")

	// try cache
	key := cache.BuildPlanListKey(query.Role)
	cached, err := h.cache.Get(ctx, key)
	if err == nil && cached != "" {
		var plans []*application.PlanResponse
		if cErr := json.Unmarshal([]byte(cached), &plans); cErr == nil {
			return plans, nil
		}
	}

	var plans []*domain.Plan

	if len(query.Role) > 0 {
		log.Debug("filtering plans by role", slog.String("role", query.Role[0]))
		plans, err = h.repo.ListByRoles(ctx, query.Role)
	} else {
		log.Debug("listing all plans")
		plans, err = h.repo.ListAll(ctx)
	}

	if err != nil {
		log.Error("failed to list plans", slog.String("error", err.Error()))
		return nil, err
	}

	log.Info("plans listed successfully",
		slog.Int("count", len(plans)),
		slog.Any("roles", query.Role),
	)

	resp := make([]*application.PlanResponse, len(plans))
	for i, p := range plans {
		resp[i] = application.ToPlanResponse(p)
	}

	_ = h.cache.Set(ctx, key, resp, cache.TTLPlanList)

	return resp, nil
}
