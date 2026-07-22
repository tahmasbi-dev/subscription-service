package commands

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"subscription-service/internal/common/cache"
	"subscription-service/internal/subscription/application"

	planDomain "subscription-service/internal/plan/domain"
	subDomain "subscription-service/internal/subscription/domain"
	"subscription-service/pkg/logger"

	"github.com/jackc/pgx/v5"
)

type PurchaseSubscriptionCommand struct {
	UserID    string
	PlanID    int64
	AutoRenew bool
}

type PurchaseSubscriptionResult struct {
	RedirectURL   string
	TransactionID string
}

type PurchaseSubscriptionHandler struct {
	planReader application.PlanReader
	subRepo    subDomain.Repository
	txStarter  application.TransactionStarter
	payment    application.PaymentGateway
	eventPub   application.EventPublisher
	cache      cache.Cache
	logger     *slog.Logger
}

func NewPurchaseSubscriptionHandler(
	planReader application.PlanReader,
	subRepo subDomain.Repository,
	txStarter application.TransactionStarter,
	payment application.PaymentGateway,
	eventPub application.EventPublisher,
	cache cache.Cache,
	logger *slog.Logger,
) *PurchaseSubscriptionHandler {
	return &PurchaseSubscriptionHandler{
		planReader: planReader,
		subRepo:    subRepo,
		txStarter:  txStarter,
		payment:    payment,
		eventPub:   eventPub,
		cache:      cache,
		logger:     logger,
	}
}

func (h *PurchaseSubscriptionHandler) Handle(ctx context.Context, cmd PurchaseSubscriptionCommand) (*application.PurchaseResponse, error) {
	log := logger.FromContext(ctx, h.logger)
	log = logger.WithComponent(log, "application")
	log = logger.WithHandler(log, "PurchaseSubscription")
	log = logger.WithFields(log, map[string]interface{}{
		"user_id": cmd.UserID,
		"plan_id": cmd.PlanID,
	})

	log.Info("starting purchase")

	// Check if user already has an active subscription.
	existing, err := h.subRepo.GetActiveByUserID(ctx, cmd.UserID)
	if err != nil && !errors.Is(err, subDomain.ErrSubscriptionNotFound) {
		log.Error("failed to check active subscription", "error", err)
		return nil, err
	}
	if existing != nil {
		log.Warn("user already has active subscription", "subscription_id", existing.ID)
		return nil, subDomain.ErrSubscriptionAlreadyActive
	}

	// Get plan details.
	plan, err := h.planReader.GetByID(ctx, cmd.PlanID)
	if err != nil {
		if errors.Is(err, planDomain.ErrPlanNotFound) {
			return nil, subDomain.ErrPlanNotFound
		}
		log.Error("failed to get plan", "error", err)
		return nil, err
	}

	if plan == nil {
		return nil, subDomain.ErrPlanNotFound
	}
	if !plan.IsActive {
		return nil, subDomain.ErrPlanInactive
	}

	// Create pending subscription.
	sub, err := subDomain.NewSubscription(cmd.UserID, cmd.PlanID, cmd.AutoRenew)
	if err != nil {
		log.Error("failed to create subscription domain", "error", err)
		return nil, err
	}

	//  Save subscription (first transaction).
	tx, err := h.txStarter.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		log.Error("failed to begin tx", "error", err)
		return nil, err
	}
	defer tx.Rollback(ctx)

	saved, err := h.subRepo.Save(ctx, tx, sub)
	if err != nil {
		log.Error("failed to save pending subscription", "error", err)
		return nil, err
	}
	// no events to publish yet, but we can publish a "SubscriptionPending" if desired.

	if err = tx.Commit(ctx); err != nil {
		log.Error("commit failed", "error", err)
		return nil, err
	}

	// Call payment gateway (outside transaction).
	description := fmt.Sprintf("Subscription plan: %s", plan.Title)
	metadata := map[string]string{
		"subscription_id": saved.ID,
		"user_id":         cmd.UserID,
		"plan_id":         fmt.Sprintf("%d", cmd.PlanID),
	}
	txID, redirectURL, err := h.payment.CreatePayment(ctx, cmd.UserID, plan.PriceAmount, description, metadata)
	if err != nil {
		log.Error("payment gateway error", "error", err)
		// Mark subscription as failed.
		if markErr := h.markSubscriptionFailed(ctx, saved.ID, "payment initiation failed"); markErr != nil {
			log.Error("failed to mark subscription failed", "error", markErr)
		}
		return nil, fmt.Errorf("payment initiation failed: %w", err)
	}

	// Update subscription with transaction ID.
	if err = h.updateTransactionID(ctx, saved.ID, txID); err != nil {
		log.Error("failed to update transaction ID", "error", err)
		// Continue; we have the transaction ID, we can still proceed.
		// The subscription will be activated when payment confirmation arrives.
	}

	log.Info("purchase initiated successfully", "subscription_id", saved.ID, "tx_id", txID)
	resp := &application.PurchaseResponse{
		TransactionID: txID,
		RedirectURL:   redirectURL,
	}

	// invalidate cache for this user
	application.InvalidateSubscriptionCache(ctx, h.cache, cmd.UserID, saved.ID)

	return resp, nil
}

func (h *PurchaseSubscriptionHandler) markSubscriptionFailed(ctx context.Context, subID, reason string) error {
	tx, err := h.txStarter.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	sub, err := h.subRepo.GetByID(ctx, subID)
	if err != nil {
		return err
	}
	if sub == nil {
		return subDomain.ErrSubscriptionNotFound
	}
	if err = sub.MarkAsFailed(reason); err != nil {
		return err
	}
	_, err = h.subRepo.Save(ctx, tx, sub)
	if err != nil {
		return err
	}
	events := sub.PullEvents()
	if len(events) > 0 {
		if err := h.eventPub.PublishSubscriptionEvents(ctx, tx, events...); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (h *PurchaseSubscriptionHandler) updateTransactionID(ctx context.Context, subID, txID string) error {
	tx, err := h.txStarter.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	sub, err := h.subRepo.GetByID(ctx, subID)
	if err != nil {
		return err
	}
	if sub == nil {
		return subDomain.ErrSubscriptionNotFound
	}
	sub.SetPaymentTransactionID(txID)
	_, err = h.subRepo.Save(ctx, tx, sub)
	if err != nil {
		return err
	}
	// No event for transaction ID update.
	return tx.Commit(ctx)
}
