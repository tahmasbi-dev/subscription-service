package commands

import (
	"time"
)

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

type CancelAutoRenewCommand struct {
	UserID string
}

type EnableAutoRenewCommand struct {
	UserID string
}
