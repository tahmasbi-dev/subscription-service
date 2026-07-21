package queries

import (
	"context"
	"log/slog"
	"strings"
	"subscription-service/internal/plan/application"
	"subscription-service/internal/plan/domain"
	"subscription-service/pkg/logger"
)

// GetPlanByTitleHandler handles retrieving a plan by its title.
type GetPlanByTitleHandler struct {
	repo   domain.Repository
	logger *slog.Logger
}

// NewGetPlanByTitleHandler creates a new handler.
func NewGetPlanByTitleHandler(repo domain.Repository, logger *slog.Logger) *GetPlanByTitleHandler {
	return &GetPlanByTitleHandler{repo: repo, logger: logger}
}

// Handle executes the use case.
func (h *GetPlanByTitleHandler) Handle(ctx context.Context, query GetPlanByTitleQuery) (*application.PlanResponse, error) {
	// Get enriched logger from context, fallback to base logger
	log := logger.FromContext(ctx, h.logger)
	log = logger.WithComponent(log, "application")
	log = logger.WithHandler(log, "GetPlanByTitle")
	log = logger.WithFields(log, map[string]interface{}{
		"use_case": "GetPlanByTitle",
		"title":    query.Title,
	})

	log.Info("getting plan by title")

	query.Title = strings.TrimSpace(query.Title)
	query.Title = strings.ToLower(query.Title)

	plan, err := h.repo.GetByTitle(ctx, query.Title)
	if err != nil {
		log.Error("failed to get plan by title", slog.String("error", err.Error()))
		return nil, err
	}
	if plan == nil {
		log.Warn("plan not found by title")
		return nil, domain.ErrPlanNotFound
	}

	log.Info("plan retrieved by title", slog.Int64("plan_id", plan.ID))

	resp := application.ToPlanResponse(plan)

	return resp, nil
}
