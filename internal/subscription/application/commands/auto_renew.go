package commands

import (
	"context"
	"log/slog"
	"subscription-service/internal/common/cache"
	"subscription-service/internal/subscription/application"
	"time"

	"subscription-service/internal/subscription/domain"

	"github.com/jackc/pgx/v5"
)

type AutoRenewHandler struct {
	subRepo    domain.Repository
	planReader application.PlanReader
	payment    application.PaymentGateway
	eventPub   application.EventPublisher
	txStarter  application.TransactionStarter
	cache      cache.Cache
	logger     *slog.Logger
}

func NewAutoRenewHandler(
	subRepo domain.Repository,
	planReader application.PlanReader,
	payment application.PaymentGateway,
	eventPub application.EventPublisher,
	txStarter application.TransactionStarter,
	cache cache.Cache,
	logger *slog.Logger,
) *AutoRenewHandler {
	return &AutoRenewHandler{
		subRepo:    subRepo,
		planReader: planReader,
		payment:    payment,
		eventPub:   eventPub,
		txStarter:  txStarter,
		cache:      cache,
		logger:     logger,
	}
}

func (h *AutoRenewHandler) Run(ctx context.Context) error {
	subs, err := h.subRepo.ListAutoRenewDue(ctx)
	if err != nil {
		return err
	}
	if len(subs) == 0 {
		return nil
	}

	for _, sub := range subs {
		plan, gErr := h.planReader.GetByID(ctx, sub.PlanID)
		if gErr != nil || plan == nil {
			// Plan inactive or deleted – disable auto-renew
			_ = sub.DisableAutoRenew("plan inactive")
			tx, _ := h.txStarter.BeginTx(ctx, pgx.TxOptions{})
			_, _ = h.subRepo.Save(ctx, tx, sub)
			_ = tx.Commit(ctx)
			continue
		}

		amount := plan.PriceAmount
		discount := 0
		if sub.IsEligibleForRenewalDiscount(time.Now()) && plan.RenewalDiscount > 0 {
			discount = plan.RenewalDiscount
			amount = amount * int64(100-discount) / 100
		}

		// Create payment
		txID, _, pErr := h.payment.CreatePayment(ctx, sub.UserID, amount, "Auto-renewal", map[string]string{
			"subscription_id": sub.ID,
			"auto_renew":      "true",
		})
		if pErr != nil {
			h.logger.Error("auto-renew payment failed", "sub_id", sub.ID, "error", pErr)
			// Could increment failure count here – for now, just log.
			continue
		}

		// Store transaction ID on subscription
		sub.SetPaymentTransactionID(txID)

		// Save subscription with txID
		tx, err := h.txStarter.BeginTx(ctx, pgx.TxOptions{})
		if err != nil {
			h.logger.Error("failed to begin tx", "error", err)
			continue
		}
		if _, err = h.subRepo.Save(ctx, tx, sub); err != nil {
			_ = tx.Rollback(ctx)
			h.logger.Error("failed to save subscription", "error", err)
			continue
		}
		if err = tx.Commit(ctx); err != nil {
			h.logger.Error("failed to commit tx", "error", err)
			continue
		}

		application.InvalidateSubscriptionCache(ctx, h.cache, sub.UserID, sub.ID)

		h.logger.Info("auto-renew payment initiated", "sub_id", sub.ID, "tx_id", txID)
	}
	return nil
}
