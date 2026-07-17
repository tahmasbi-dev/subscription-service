package application

import (
	"context"
	"subscription-service/internal/plan/domain"
)

type ConfirmPurchaseHandler struct{}

func (h *ConfirmPurchaseHandler) Handle(ctx context.Context, paymentID string, userID string, planID int64, amount domain.Money) error {
	// 1. retrieve pending subscription by payment ID
	// 2. validate amount, plan matches
	// 3. activate subscription: change status to active, set start/end dates, emit SubscriptionPurchased
	// 4. repo.Save
	// 5. publish events
	return nil
}
