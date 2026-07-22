package commands

import (
	"context"
	"log/slog"
	"subscription-service/internal/common/cache"
	"subscription-service/internal/subscription/application"
	"time"

	"subscription-service/internal/subscription/domain"
	"subscription-service/pkg/logger"

	"github.com/jackc/pgx/v5"
)

type ExpirationNotificationHandler struct {
	subRepo    domain.Repository
	planReader application.PlanReader
	eventPub   application.EventPublisher
	txStarter  application.TransactionStarter
	cache      cache.Cache
	logger     *slog.Logger
}

func NewExpirationNotificationHandler(
	subRepo domain.Repository,
	planReader application.PlanReader,
	eventPub application.EventPublisher,
	txStarter application.TransactionStarter,
	cache cache.Cache,
	logger *slog.Logger,
) *ExpirationNotificationHandler {
	return &ExpirationNotificationHandler{
		subRepo:    subRepo,
		planReader: planReader,
		eventPub:   eventPub,
		txStarter:  txStarter,
		cache:      cache,
		logger:     logger,
	}
}

// Run executes the expiration notification job.
// It lists subscriptions expiring in 7, 3, 1, and 0 days,
// and publishes appropriate events for each.
func (h *ExpirationNotificationHandler) Run(ctx context.Context) error {
	log := logger.FromContext(ctx, h.logger)
	log = logger.WithComponent(log, "application")
	log = logger.WithHandler(log, "ExpirationNotification")
	log.Info("starting expiration notification job")

	now := time.Now()
	days := []int{7, 3, 1, 0}

	for _, d := range days {
		subs, err := h.subRepo.ListExpiringInDays(ctx, d)
		if err != nil {
			log.Error("failed to list expiring subscriptions",
				slog.Int("days", d),
				slog.String("error", err.Error()))
			continue
		}
		if len(subs) == 0 {
			continue
		}

		log.Info("processing expiring subscriptions", slog.Int("days", d), slog.Int("count", len(subs)))

		for _, sub := range subs {
			// Skip if auto-renew is enabled (reminders are not sent)
			if sub.AutoRenewEnabled {
				log.Debug("auto-renew enabled, skipping reminders", slog.String("sub_id", sub.ID))
				continue
			}

			// Load plan details for the event
			plan, gErr := h.planReader.GetByID(ctx, sub.PlanID)
			if gErr != nil || plan == nil {
				log.Warn("plan not found for subscription", slog.String("sub_id", sub.ID), slog.Int64("plan_id", sub.PlanID))
				continue
			}

			if d > 0 {
				// For 7, 3, 1 days: add reminder event
				discount := 0
				if sub.IsEligibleForRenewalDiscount(now) && plan.RenewalDiscount > 0 {
					discount = plan.RenewalDiscount
				}
				sub.AddReminderEvent(d, plan.Title, discount)
				// We need to save the subscription to persist the event in outbox
				if sErr := h.saveSubscriptionWithEvents(ctx, sub); sErr != nil {
					log.Error("failed to save subscription with reminder event", slog.String("sub_id", sub.ID), slog.String("error", sErr.Error()))
				}
			} else {
				// d == 0: expire the subscription
				if mErr := sub.MarkExpired(); mErr != nil {
					log.Error("failed to mark subscription expired", slog.String("sub_id", sub.ID), slog.String("error", mErr.Error()))
					continue
				}
				if saveErr := h.saveSubscriptionWithEvents(ctx, sub); saveErr != nil {
					log.Error("failed to save expired subscription", slog.String("sub_id", sub.ID), slog.String("error", saveErr.Error()))
				}
			}
		}
	}

	log.Info("expiration notification job completed")
	return nil
}

// saveSubscriptionWithEvents saves the subscription and publishes its events.
func (h *ExpirationNotificationHandler) saveSubscriptionWithEvents(ctx context.Context, sub *domain.Subscription) error {
	tx, err := h.txStarter.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	saved, err := h.subRepo.Save(ctx, tx, sub)
	if err != nil {
		return err
	}

	events := saved.PullEvents()
	if len(events) > 0 {
		if err := h.eventPub.PublishSubscriptionEvents(ctx, tx, events...); err != nil {
			return err
		}
	}
	
	application.InvalidateSubscriptionCache(ctx, h.cache, sub.UserID, sub.ID)

	return tx.Commit(ctx)
}
