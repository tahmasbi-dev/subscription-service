package interfaces

import (
	"subscription-service/internal/subscription/infrastructure"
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

type SubscriptionStatusResponse struct {
	ID               int64  `json:"id"`
	PlanID           int64  `json:"plan_id"`
	PlanTitle        string `json:"plan_title"`
	Status           string `json:"status"`
	StartDate        string `json:"start_date"`
	EndDate          string `json:"end_date"`
	DaysRemaining    int    `json:"days_remaining"`
	AutoRenewEnabled bool   `json:"auto_renew_enabled"`
	RenewalCount     int    `json:"renewal_count"`
	LastRenewalDate  string `json:"last_renewal_date"`
	PaymentAmount    int64  `json:"payment_amount"`
	DiscountApplied  int    `json:"discount_applied"`
	IsExpired        bool   `json:"is_expired"`
	IsActive         bool   `json:"is_active"`
}

type PurchaseRequest struct {
	PlanID    int64 `json:"plan_id" validate:"required"`
	AutoRenew bool  `json:"auto_renew"`
}

type PurchaseResponse struct {
	TransactionID string `json:"transaction_id"`
	RedirectURL   string `json:"redirect_url"`
}

type RenewRequest struct {
	PlanID int64 `json:"plan_id"` // optional, if empty, use current plan
}

type EnableAutoRenewRequest struct {
	Enabled bool `json:"enabled"`
}

// DTO Mapper
// toPlanResponse converts a domain Plan to the API response DTO.
func (h *HTTPHandler) toPlanResponse(p *infrastructure.PlanView) PlanListItemResponse {
	return PlanListItemResponse{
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
