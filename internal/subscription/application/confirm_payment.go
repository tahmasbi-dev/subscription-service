package application

import (
	"context"
	"fmt"
	"log/slog"
	"subscription-service/internal/subscription/infrastructure"
	"time"

	planDomain "subscription-service/internal/plan/domain"
	"subscription-service/internal/subscription/domain"

	"github.com/jackc/pgx/v5"
)

type ConfirmPaymentHandler struct {
	subRepo    domain.Repository
	planReader PlanReader
	txStarter  TransactionStarter
	eventPub   EventPublisher
	logger     *slog.Logger
}

func NewConfirmPaymentHandler(
	subRepo domain.Repository,
	planReader PlanReader,
	txStarter TransactionStarter,
	eventPub EventPublisher,
	logger *slog.Logger,
) *ConfirmPaymentHandler {
	return &ConfirmPaymentHandler{
		subRepo:    subRepo,
		planReader: planReader,
		txStarter:  txStarter,
		eventPub:   eventPub,
		logger:     logger,
	}
}

func (h *ConfirmPaymentHandler) Handle(ctx context.Context, cmd ConfirmPaymentCommand) error {
	log := h.logger.With("subscription_id", cmd.SubscriptionID, "tx_id", cmd.TransactionID)

	sub, err := h.subRepo.GetByID(ctx, cmd.SubscriptionID)
	if err != nil {
		return err
	}
	if sub == nil {
		return domain.ErrSubscriptionNotFound
	}

	// Verify transaction ID matches
	if sub.PaymentTransactionID != "" && sub.PaymentTransactionID != cmd.TransactionID {
		log.Warn("transaction ID mismatch", "stored", sub.PaymentTransactionID)
		// We can still proceed if we decide to trust the event, but log warning.
		// For safety, we could return error to retry, but here we proceed.
	}

	var plan *infrastructure.PlanView
	var duration domain.Duration

	switch sub.Status {
	case domain.StatusPending:
		// New purchase – activate
		plan, err = h.planReader.GetByID(ctx, sub.PlanID)
		if err != nil || plan == nil {
			return domain.ErrPlanNotFound
		}
		duration = domain.NewDurationFromPlanType(planDomain.PlanType(plan.Type))
		if err = sub.Activate(duration, cmd.Amount); err != nil {
			return err
		}

	case domain.StatusActive:
		// Renewal – extend
		plan, err = h.planReader.GetByID(ctx, sub.PlanID)
		if err != nil || plan == nil {
			return domain.ErrPlanNotFound
		}
		discount := 0
		if sub.IsEligibleForRenewalDiscount(time.Now()) {
			discount = plan.RenewalDiscount
		}
		duration = domain.NewDurationFromPlanType(planDomain.PlanType(plan.Type))
		if err = sub.Renew(duration, cmd.Amount, discount); err != nil {
			return err
		}

	default:
		return fmt.Errorf("unexpected status: %s", sub.Status)
	}

	// Save subscription and publish events
	tx, err := h.txStarter.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err = h.subRepo.Save(ctx, tx, sub); err != nil {
		return err
	}

	events := sub.PullEvents()
	if len(events) > 0 {
		if err = h.eventPub.PublishSubscriptionEvents(ctx, tx, events...); err != nil {
			return err
		}
	}

	if err = tx.Commit(ctx); err != nil {
		return err
	}

	log.Info("payment confirmed", "status", sub.Status)
	return nil
}
