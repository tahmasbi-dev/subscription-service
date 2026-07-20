package application

import (
	"time"

	"github.com/google/uuid"
)

// ListPlansCommand contains filters for listing plans.
type ListPlansCommand struct {
	// Role filters plans that grant this role
	Role []string
}

type GetSubscriptionByIDCommand struct {
	SubscriptionID string
}

func (cmd *GetSubscriptionByIDCommand) Valid() bool {
	if _, err := uuid.Parse(cmd.SubscriptionID); err != nil {
		return false
	}
	return true
}

type AdminCreateSubscriptionCommand struct {
	AdminID         string
	UserID          string
	PlanID          int64
	AutoRenew       bool
	PaymentAmount   int64
	DiscountApplied int
	StartDate       time.Time
	EndDate         time.Time
}

type AdminGetSubscriptionCommand struct {
	SubscriptionID string
}

type AdminListSubscriptionsCommand struct {
	UserID string
	Status string
	PlanID int64
	Page   int
	Limit  int
}

type AdminUpdateSubscriptionCommand struct {
	AdminID         string
	SubscriptionID  string
	PlanID          *int64
	StartDate       *time.Time
	EndDate         *time.Time
	PaymentAmount   *int64
	DiscountApplied *int
	AutoRenew       *bool
}

type AdminCancelSubscriptionCommand struct {
	AdminID        string
	SubscriptionID string
}

type AdminExtendSubscriptionCommand struct {
	AdminID        string
	SubscriptionID string
	Days           int
}

type ConfirmPaymentCommand struct {
	SubscriptionID string
	TransactionID  string
	Amount         int64
}

type GetUserSubscriptionStatusCommand struct {
	UserID string
}

type CancelAutoRenewCommand struct {
	UserID string
}

type EnableAutoRenewCommand struct {
	UserID string
}
