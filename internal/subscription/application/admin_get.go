package application

import (
	"context"
	"log/slog"
	"subscription-service/internal/subscription/domain"
	"subscription-service/internal/subscription/infrastructure"
	"subscription-service/pkg/logger"
)

type AdminGetSubscriptionHandler struct {
	planReader PlanReader
	repo       domain.Repository
	logger     *slog.Logger
}

func NewAdminGetSubscriptionHandler(planReader PlanReader, repo domain.Repository, logger *slog.Logger) *AdminGetSubscriptionHandler {
	return &AdminGetSubscriptionHandler{planReader: planReader, repo: repo, logger: logger}
}

func (h *AdminGetSubscriptionHandler) Handle(ctx context.Context, cmd AdminGetSubscriptionCommand) (*domain.Subscription, *infrastructure.PlanView, error) {
	log := logger.FromContext(ctx, h.logger)
	log = logger.WithComponent(log, "application")
	log = logger.WithHandler(log, "AdminGetSubscription")
	log = logger.WithFields(log, map[string]interface{}{
		"use_case": "AdminGetSubscription",
		"sub_id":   cmd.SubscriptionID,
	})

	log.Info("getting subscription by ID")
	sub, err := h.repo.GetByID(ctx, cmd.SubscriptionID)
	if err != nil {
		log.Error("failed to get subscription", slog.String("error", err.Error()))
		return nil, nil, err
	}
	plan, err := h.planReader.GetByID(ctx, sub.PlanID)
	if err != nil {
		log.Error("failed to get plan", slog.String("error", err.Error()))
		return nil, nil, err
	}

	log.Info("subscription retrieved", slog.String("status", sub.Status.String()))
	return sub, plan, nil
}
