package commands

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"subscription-service/internal/common/cache"
	"subscription-service/internal/subscription/application"
	"time"

	planDomain "subscription-service/internal/plan/domain"
	subDomain "subscription-service/internal/subscription/domain"
	"subscription-service/pkg/logger"

	"github.com/jackc/pgx/v5"
)

type RenewSubscriptionHandler struct {
	planReader application.PlanReader
	subRepo    subDomain.Repository
	txStarter  application.TransactionStarter
	payment    application.PaymentGateway
	eventPub   application.EventPublisher
	cache      cache.Cache
	logger     *slog.Logger
}

func NewRenewSubscriptionHandler(
	planReader application.PlanReader,
	subRepo subDomain.Repository,
	txStarter application.TransactionStarter,
	payment application.PaymentGateway,
	eventPub application.EventPublisher,
	cache cache.Cache,
	logger *slog.Logger,
) *RenewSubscriptionHandler {
	return &RenewSubscriptionHandler{
		planReader: planReader,
		subRepo:    subRepo,
		txStarter:  txStarter,
		payment:    payment,
		eventPub:   eventPub,
		cache:      cache,
		logger:     logger,
	}
}

type RenewSubscriptionCommand struct {
	UserID string
	PlanID int64 // optional; if 0, use current plan
}

type RenewSubscriptionResult struct {
	TransactionID string `json:"transaction_id"`
	RedirectURL   string `json:"redirect_url"`
}

func (h *RenewSubscriptionHandler) Handle(ctx context.Context, cmd RenewSubscriptionCommand) (*application.PurchaseResponse, error) {
	log := logger.FromContext(ctx, h.logger)
	log = logger.WithComponent(log, "application")
	log = logger.WithHandler(log, "RenewSubscription")
	log = logger.WithFields(log, map[string]interface{}{
		"user_id": cmd.UserID,
		"plan_id": cmd.PlanID,
	})

	log.Info("starting manual renewal")

	// Get the active subscription for the user.
	sub, err := h.subRepo.GetActiveByUserID(ctx, cmd.UserID)
	if err != nil {
		log.Error("failed to get active subscription", slog.String("error", err.Error()))
		return nil, subDomain.ErrNoActiveSubscription
	}
	if sub == nil {
		log.Warn("no active subscription found")
		return nil, subDomain.ErrNoActiveSubscription
	}
	if sub.Status != subDomain.StatusActive {
		log.Warn("subscription is not active", slog.String("status", sub.Status.String()))
		return nil, subDomain.ErrSubscriptionNotActive
	}
	// Ensure it's not already expired
	if time.Now().After(sub.EndDate) {
		log.Warn("subscription already expired")
		return nil, subDomain.ErrCannotRenewExpired
	}

	// Determine which plan to use: either provided or current.
	planID := cmd.PlanID
	if planID == 0 {
		planID = sub.PlanID
	}

	// Fetch plan details.
	plan, err := h.planReader.GetByID(ctx, planID)
	if err != nil {
		if errors.Is(err, planDomain.ErrPlanNotFound) {
			return nil, subDomain.ErrPlanNotFound
		}
		log.Error("failed to get plan", "error", err)
		return nil, err
	}
	if !plan.IsActive {
		return nil, subDomain.ErrPlanInactive
	}

	// Calculate amount with discount if eligible.
	now := time.Now()
	amount := plan.PriceAmount
	discountPercent := 0
	if sub.IsEligibleForRenewalDiscount(now) && plan.RenewalDiscount > 0 {
		discountPercent = plan.RenewalDiscount
		amount = amount * int64(100-discountPercent) / 100
		log.Info("renewal discount applied", "discount", discountPercent, "amount", amount)
	} else {
		log.Info("no discount applied", "eligible", sub.IsEligibleForRenewalDiscount(now), "plan_discount", plan.RenewalDiscount)
	}

	// Create a pending renewal payment.
	description := fmt.Sprintf("Renewal of %s", plan.Title)
	metadata := map[string]string{
		"subscription_id": sub.ID,
		"user_id":         cmd.UserID,
		"plan_id":         fmt.Sprintf("%d", planID),
		"renewal":         "true",
	}
	txID, redirectURL, err := h.payment.CreatePayment(ctx, cmd.UserID, amount, description, metadata)
	if err != nil {
		log.Error("payment gateway error", "error", err)
		// We don't mark subscription as failed here; it remains active. The user can retry.
		return nil, fmt.Errorf("payment initiation failed: %w", err)
	}

	// Update the subscription with the new transaction ID and optionally store the discount info.
	// We need to save this in a transaction so that both the subscription update and outbox events (if any) are consistent.
	tx, err := h.txStarter.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		log.Error("failed to begin tx", "error", err)
		return nil, err
	}
	defer tx.Rollback(ctx)

	// Update subscription with the transaction ID
	sub.SetPaymentTransactionID(txID)
	// Optionally store the discount that will be applied upon confirmation.
	// We don't apply the renewal yet because it happens after confirmation.
	// We could store the expected discount in the subscription for later use,
	// but the ConfirmPaymentHandler will re-evaluate the discount based on the window.
	// For safety, we could also store the discount in the metadata, but we already have it.

	saved, err := h.subRepo.Save(ctx, tx, sub)
	if err != nil {
		log.Error("failed to save subscription", "error", err)
		return nil, err
	}

	if err = tx.Commit(ctx); err != nil {
		log.Error("commit failed", "error", err)
		return nil, err
	}

	application.InvalidateSubscriptionCache(ctx, h.cache, sub.UserID, sub.ID)
	
	log.Info("renewal initiated successfully", "subscription_id", saved.ID, "tx_id", txID)
	resp := &application.PurchaseResponse{
		TransactionID: txID,
		RedirectURL:   redirectURL,
	}
	return resp, nil
}
