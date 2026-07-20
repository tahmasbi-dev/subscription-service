package interfaces

import (
	"time"
)

type PurchaseRequest struct {
	PlanID    int64 `json:"plan_id" validate:"required"`
	AutoRenew bool  `json:"auto_renew"`
}

type RenewRequest struct {
	PlanID int64 `json:"plan_id"` // optional, if empty, use current plan
}

type EnableAutoRenewRequest struct {
	Enabled bool `json:"enabled"`
}

type AdminCreateSubscriptionRequest struct {
	UserID          string     `json:"user_id" validate:"required"`
	PlanID          int64      `json:"plan_id" validate:"required,gt=0"`
	AutoRenew       bool       `json:"auto_renew"`
	PaymentAmount   int64      `json:"payment_amount"`                            // optional; if 0, use plan price
	DiscountApplied int        `json:"discount_applied" validate:"min=0,max=100"` // percentage
	StartDate       *time.Time `json:"start_date"`                                // optional; defaults to now
	EndDate         *time.Time `json:"end_date"`                                  // optional; defaults to plan duration
}

type AdminUpdateSubscriptionRequest struct {
	PlanID          *int64     `json:"plan_id"`
	StartDate       *time.Time `json:"start_date"`
	EndDate         *time.Time `json:"end_date"`
	PaymentAmount   *int64     `json:"payment_amount"`
	DiscountApplied *int       `json:"discount_applied"`
	AutoRenew       *bool      `json:"auto_renew"`
}

type AdminExtendSubscriptionRequest struct {
	Days int `json:"days" validate:"required,gt=0"`
}

// CancelAutoRenewRequest is used for canceling auto-renewal (empty body).
type CancelAutoRenewRequest struct {
	// No fields needed
}
