package queries

import (
	"context"
	"log/slog"
	"subscription-service/internal/subscription/application"
	"subscription-service/pkg/logger"
)

type ListPlansHandler struct {
	planReader application.PlanReader
	logger     *slog.Logger
}

func NewListPlansHandler(planReader application.PlanReader, logger *slog.Logger) *ListPlansHandler {
	return &ListPlansHandler{planReader: planReader, logger: logger}
}

func (h *ListPlansHandler) Handle(ctx context.Context, query ListPlansQuery) ([]*application.PlanListItemResponse, error) {
	// Get enriched logger from context, fallback to base logger
	log := logger.FromContext(ctx, h.logger)
	log = logger.WithComponent(log, "application")
	log = logger.WithHandler(log, "ListPlans")
	log = logger.WithFields(log, map[string]interface{}{
		"use_case": "ListPlans",
		"roles":    query.Role,
	})

	log.Info("starting list plans use case")

	// No roles provided – return empty list
	if len(query.Role) == 0 {
		log.Info("no roles provided, returning empty list")
		return nil, nil
	}

	log.Debug("filtering plans by roles", slog.Any("roles", query.Role))

	plans, err := h.planReader.ListByRoles(ctx, query.Role)
	if err != nil {
		log.Error("failed to list plans by roles",
			slog.Any("roles", query.Role),
			slog.String("error", err.Error()),
		)
		return nil, err
	}

	log.Info("plans listed successfully",
		slog.Int("count", len(plans)),
		slog.Any("roles", query.Role),
	)

	resp := make([]*application.PlanListItemResponse, len(plans))
	for i, p := range plans {
		resp[i] = application.ToPlanResponse(p)
	}

	return resp, nil
}
