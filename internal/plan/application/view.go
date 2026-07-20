package application

import (
	"subscription-service/internal/plan/domain"
	"time"
)

type PlanResponse struct {
	ID               int64    `json:"id"`
	Title            string   `json:"title"`
	Type             string   `json:"type"`
	PriceAmount      int64    `json:"price_amount"`
	Currency         string   `json:"currency"`
	AllowedRoles     []string `json:"allowed_roles"`
	RenewalDiscount  int      `json:"renewal_discount"`
	AutoRenewDefault bool     `json:"auto_renew_default"`
	Description      string   `json:"description"`
	IsActive         bool     `json:"is_active"`
	CreatedAt        string   `json:"created_at"`
	UpdatedAt        string   `json:"updated_at"`
}

// ToPlanResponse converts a domain Plan to the API response DTO.
func ToPlanResponse(p *domain.Plan) *PlanResponse {
	return &PlanResponse{
		ID:               p.ID,
		Title:            p.Title,
		Type:             p.Type.String(),
		PriceAmount:      p.Price.Amount(),
		Currency:         p.Price.Currency(),
		AllowedRoles:     p.AllowedRoles,
		RenewalDiscount:  p.RenewalDiscount.Int(),
		AutoRenewDefault: p.AutoRenewDefault,
		Description:      p.Description,
		IsActive:         p.IsActive,
		CreatedAt:        p.CreatedAt.Format(time.RFC3339),
		UpdatedAt:        p.UpdatedAt.Format(time.RFC3339),
	}
}
