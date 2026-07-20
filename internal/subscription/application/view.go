package application

import (
	"subscription-service/internal/subscription/domain"
	"subscription-service/internal/subscription/infrastructure"
	"time"
)

type PlanListItemResponse struct {
	ID               int64    `json:"id"`
	Title            string   `json:"title"`
	Type             string   `json:"type"`
	PriceAmount      int64    `json:"price_amount"`
	Currency         string   `json:"currency"`
	RenewalDiscount  int      `json:"renewal_discount"`
	AutoRenewDefault bool     `json:"auto_renew_default"`
	Description      string   `json:"description"`
	AllowedRoles     []string `json:"allowed_roles"`
}

// ToPlanResponse converts a domain Plan to the API response DTO.
func ToPlanResponse(p *infrastructure.PlanView) *PlanListItemResponse {
	return &PlanListItemResponse{
		ID:               p.ID,
		Title:            p.Title,
		Type:             p.Type,
		PriceAmount:      p.PriceAmount,
		Currency:         p.Currency,
		RenewalDiscount:  p.RenewalDiscount,
		AutoRenewDefault: p.AutoRenewDefault,
		Description:      p.Description,
		AllowedRoles:     p.AllowedRoles,
	}
}

type PurchaseResponse struct {
	TransactionID string `json:"transaction_id"`
	RedirectURL   string `json:"redirect_url"`
}

type AdminSubscriptionResponse struct {
	ID               string     `json:"id"`
	UserID           string     `json:"user_id"`
	PlanID           int64      `json:"plan_id"`
	PlanTitle        string     `json:"plan_title"`
	Status           string     `json:"status"`
	StartDate        time.Time  `json:"start_date"`
	EndDate          time.Time  `json:"end_date"`
	AutoRenewEnabled bool       `json:"auto_renew_enabled"`
	RenewalCount     int        `json:"renewal_count"`
	LastRenewalDate  time.Time  `json:"last_renewal_date"`
	PaymentAmount    int64      `json:"payment_amount"`
	DiscountApplied  int        `json:"discount_applied"`
	CancelledAt      *time.Time `json:"cancelled_at,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

type AdminListSubscriptionsResponse struct {
	Items      []*AdminSubscriptionResponse `json:"items"`
	TotalCount int                          `json:"total_count"`
	Page       int                          `json:"page"`
	PageSize   int                          `json:"page_size"`
}

type AdminCreateSubscriptionResponse struct {
	ID               string    `json:"id"`
	UserID           string    `json:"user_id"`
	PlanID           int64     `json:"plan_id"`
	Status           string    `json:"status"`
	StartDate        time.Time `json:"start_date"`
	EndDate          time.Time `json:"end_date"`
	AutoRenewEnabled bool      `json:"auto_renew_enabled"`
	PaymentAmount    int64     `json:"payment_amount"`
	DiscountApplied  int       `json:"discount_applied"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// ToAdminSubscriptionResponse converts a domain Subscription to the admin response DTO.
func ToAdminSubscriptionResponse(sub *domain.Subscription) *AdminSubscriptionResponse {
	resp := &AdminSubscriptionResponse{
		ID:               sub.ID,
		UserID:           sub.UserID,
		PlanID:           sub.PlanID,
		Status:           sub.Status.String(),
		StartDate:        sub.StartDate,
		EndDate:          sub.EndDate,
		AutoRenewEnabled: sub.AutoRenewEnabled,
		RenewalCount:     sub.RenewalCount,
		LastRenewalDate:  sub.LastRenewalDate,
		PaymentAmount:    sub.PaymentAmount,
		DiscountApplied:  sub.DiscountApplied,
		CreatedAt:        sub.CreatedAt,
		UpdatedAt:        sub.UpdatedAt,
	}
	if sub.CancelledAt != nil {
		resp.CancelledAt = sub.CancelledAt
	}
	return resp
}

// SubscriptionStatusResponse is the DTO returned to the user.
type SubscriptionStatusResponse struct {
	HasSubscription  bool   `json:"has_subscription"`
	ID               string `json:"id,omitempty"`
	PlanID           int64  `json:"plan_id,omitempty"`
	PlanTitle        string `json:"plan_title"`
	Status           string `json:"status,omitempty"`
	StartDate        string `json:"start_date,omitempty"`
	EndDate          string `json:"end_date,omitempty"`
	DaysRemaining    int    `json:"days_remaining,omitempty"`
	AutoRenewEnabled bool   `json:"auto_renew_enabled"`
	RenewalCount     int    `json:"renewal_count,omitempty"`
	LastRenewalDate  string `json:"last_renewal_date,omitempty"`
	PaymentAmount    int64  `json:"payment_amount,omitempty"`
	DiscountApplied  int    `json:"discount_applied,omitempty"`
	IsActive         bool   `json:"is_active"`
	IsExpired        bool   `json:"is_expired"`
	IsCancelled      bool   `json:"is_cancelled"`
	Message          string `json:"message,omitempty"`
}
