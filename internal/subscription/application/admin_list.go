package application

import (
	"context"
	"log/slog"
	"subscription-service/internal/subscription/domain"
	"subscription-service/pkg/logger"
)

type AdminListSubscriptionsHandler struct {
	repo   domain.Repository
	logger *slog.Logger
}

func NewAdminListSubscriptionsHandler(repo domain.Repository, logger *slog.Logger) *AdminListSubscriptionsHandler {
	return &AdminListSubscriptionsHandler{repo: repo, logger: logger}
}

func (h *AdminListSubscriptionsHandler) Handle(ctx context.Context, cmd AdminListSubscriptionsCommand) (*AdminListSubscriptionsResponse, error) {
	log := logger.FromContext(ctx, h.logger)
	log = logger.WithComponent(log, "application")
	log = logger.WithHandler(log, "AdminListSubscriptions")
	log = logger.WithFields(log, map[string]interface{}{
		"use_case": "AdminListSubscriptions",
		"user_id":  cmd.UserID,
		"status":   cmd.Status,
		"page":     cmd.Page,
		"limit":    cmd.Limit,
	})

	filters := domain.ListFilters{
		UserID: cmd.UserID,
		PlanID: cmd.PlanID,
		Offset: (cmd.Page - 1) * cmd.Limit,
		Limit:  cmd.Limit,
	}
	if cmd.Status != "" {
		status, err := domain.ParseSubscriptionStatus(cmd.Status)
		if err != nil {
			log.Warn("invalid status filter", slog.String("status", cmd.Status))
			return nil, err
		}
		filters.Status = status
	}

	log.Info("listing subscriptions with filters")
	subs, total, err := h.repo.ListSubscriptions(ctx, filters)
	if err != nil {
		log.Error("failed to list subscriptions", slog.String("error", err.Error()))
		return nil, err
	}
	log.Info("subscriptions listed", slog.Int("count", len(subs)), slog.Int64("total", total))

	items := make([]*AdminSubscriptionResponse, len(subs))
	for i, sub := range subs {
		items[i] = ToAdminSubscriptionResponse(sub)
	}

	resp := &AdminListSubscriptionsResponse{
		Items:      items,
		TotalCount: int(total),
		Page:       cmd.Page,
		PageSize:   cmd.Limit,
	}

	return resp, nil
}
