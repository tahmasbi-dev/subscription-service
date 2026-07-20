package application

import (
	"context"
	"log/slog"
	"subscription-service/pkg/logger"
)

type ListPlansHandler struct {
	planReader PlanReader
	logger     *slog.Logger
}

func NewListPlansHandler(planReader PlanReader, logger *slog.Logger) *ListPlansHandler {
	return &ListPlansHandler{planReader: planReader, logger: logger}
}

func (h *ListPlansHandler) Handle(ctx context.Context, cmd ListPlansCommand) ([]*PlanListItemResponse, error) {
	// Get enriched logger from context, fallback to base logger
	log := logger.FromContext(ctx, h.logger)
	log = logger.WithComponent(log, "application")
	log = logger.WithHandler(log, "ListPlans")
	log = logger.WithFields(log, map[string]interface{}{
		"use_case": "ListPlans",
		"roles":    cmd.Role,
	})

	log.Info("starting list plans use case")

	// No roles provided – return empty list
	if len(cmd.Role) == 0 {
		log.Info("no roles provided, returning empty list")
		return nil, nil
	}

	log.Debug("filtering plans by roles", slog.Any("roles", cmd.Role))

	plans, err := h.planReader.ListByRoles(ctx, cmd.Role)
	if err != nil {
		log.Error("failed to list plans by roles",
			slog.Any("roles", cmd.Role),
			slog.String("error", err.Error()),
		)
		return nil, err
	}

	log.Info("plans listed successfully",
		slog.Int("count", len(plans)),
		slog.Any("roles", cmd.Role),
	)

	resp := make([]*PlanListItemResponse, len(plans))
	for i, p := range plans {
		resp[i] = ToPlanResponse(p)
	}

	return resp, nil
}
