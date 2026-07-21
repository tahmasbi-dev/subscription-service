package queries

import (
	"context"
	"log/slog"
	"subscription-service/internal/plan/application"
	"subscription-service/internal/plan/domain"
	"subscription-service/pkg/logger"
)

// GetPlanHandler handles retrieving a single plan by ID.
type GetPlanHandler struct {
	repo   domain.Repository
	logger *slog.Logger
}

// NewGetPlanHandler creates a new get plan handler.
func NewGetPlanHandler(repo domain.Repository, logger *slog.Logger) *GetPlanHandler {
	return &GetPlanHandler{repo: repo, logger: logger}
}

// Handle executes the get plan use case.
func (h *GetPlanHandler) Handle(ctx context.Context, query GetPlanQuery) (*application.PlanResponse, error) {
	// Get enriched logger from context, fallback to base logger
	log := logger.FromContext(ctx, h.logger) // assumes FromContext accepts a fallback
	log = logger.WithComponent(log, "application")
	log = logger.WithHandler(log, "GetPlan")
	log = logger.WithFields(log, map[string]interface{}{
		"use_case": "GetPlan",
		"plan_id":  query.ID,
	})

	log.Info("starting get plan use case")

	plan, err := h.repo.GetByID(ctx, query.ID)
	if err != nil {
		log.Error("failed to get plan from repository",
			slog.Int64("plan_id", query.ID),
			slog.String("error", err.Error()),
		)
		return nil, err
	}
	if plan == nil {
		log.Warn("plan not found", slog.Int64("plan_id", query.ID))
		return nil, domain.ErrPlanNotFound
	}

	log.Info("plan retrieved successfully",
		slog.Int64("plan_id", plan.ID),
		slog.String("title", plan.Title),
	)

	resp := application.ToPlanResponse(plan)

	return resp, nil
}
