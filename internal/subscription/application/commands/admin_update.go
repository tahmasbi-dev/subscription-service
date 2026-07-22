package commands

import (
	"context"
	"log/slog"
	"subscription-service/internal/common/cache"
	"subscription-service/internal/subscription/application"
	"subscription-service/internal/subscription/domain"
	"subscription-service/pkg/logger"

	"github.com/jackc/pgx/v5"
)

type AdminUpdateSubscriptionHandler struct {
	planReader application.PlanReader
	repo       domain.Repository
	logger     *slog.Logger
	txStarter  application.TransactionStarter
	eventPub   application.EventPublisher
	cache      cache.Cache
}

func NewAdminUpdateSubscriptionHandler(planReader application.PlanReader, repo domain.Repository, logger *slog.Logger, eventPub application.EventPublisher, txStarter application.TransactionStarter, cache cache.Cache) *AdminUpdateSubscriptionHandler {
	return &AdminUpdateSubscriptionHandler{planReader: planReader, repo: repo, logger: logger, eventPub: eventPub, txStarter: txStarter, cache: cache}
}

func (h *AdminUpdateSubscriptionHandler) Handle(ctx context.Context, cmd AdminUpdateSubscriptionCommand) (*application.AdminSubscriptionResponse, error) {
	log := logger.FromContext(ctx, h.logger)
	log = logger.WithComponent(log, "application")
	log = logger.WithHandler(log, "AdminUpdateSubscription")
	log = logger.WithFields(log, map[string]interface{}{
		"use_case": "AdminUpdateSubscription",
		"sub_id":   cmd.SubscriptionID,
	})

	// Retrieve subscription.
	sub, err := h.repo.GetByID(ctx, cmd.SubscriptionID)
	if err != nil {
		log.Error("failed to get subscription", slog.String("error", err.Error()))
		return nil, err
	}
	if sub == nil {
		return nil, domain.ErrSubscriptionNotFound
	}

	// Apply updates via domain methods.
	if cmd.PlanID != nil {
		if err = sub.AdminUpdatePlan(*cmd.PlanID, cmd.AdminID); err != nil {
			log.Warn("plan update failed", slog.String("error", err.Error()))
			return nil, err
		}
	}
	if cmd.StartDate != nil && cmd.EndDate != nil {
		if err = sub.AdminUpdateDates(*cmd.StartDate, *cmd.EndDate, cmd.AdminID); err != nil {
			log.Warn("date update failed", slog.String("error", err.Error()))
			return nil, err
		}
	}
	if cmd.PaymentAmount != nil {
		discount := 0
		if cmd.DiscountApplied != nil {
			discount = *cmd.DiscountApplied
		}
		if err = sub.AdminUpdatePayment(*cmd.PaymentAmount, discount, cmd.AdminID); err != nil {
			log.Warn("payment update failed", slog.String("error", err.Error()))
			return nil, err
		}
	}
	if cmd.AutoRenew != nil {
		if err = sub.AdminUpdateAutoRenew(*cmd.AutoRenew, cmd.AdminID); err != nil {
			log.Warn("auto-renew update failed", slog.String("error", err.Error()))
			return nil, err
		}
	}

	// save
	tx, err := h.txStarter.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		log.Error("failed to begin tx", slog.String("error", err.Error()))
		return nil, err
	}
	defer tx.Rollback(ctx)

	saved, err := h.repo.Save(ctx, tx, sub)
	if err != nil {
		log.Error("failed to save subscription", slog.String("error", err.Error()))
		return nil, err
	}
	events := saved.PullEvents()
	if len(events) > 0 {
		if err = h.eventPub.PublishSubscriptionEvents(ctx, tx, events...); err != nil {
			log.Error("failed to publish events", slog.String("error", err.Error()))
			return nil, err
		}
	}

	plan, err := h.planReader.GetByID(ctx, sub.PlanID)
	if err != nil {
		log.Error("failed to get plan", slog.String("error", err.Error()))
		return nil, err
	}

	if err = tx.Commit(ctx); err != nil {
		log.Error("commit failed", slog.String("error", err.Error()))
		return nil, err
	}

	application.InvalidateSubscriptionCache(ctx, h.cache, sub.UserID, sub.ID)

	log.Info("subscription updated successfully")

	resp := application.ToAdminSubscriptionResponse(saved)
	resp.PlanTitle = plan.Title

	return resp, nil
}
