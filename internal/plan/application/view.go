package application

import (
	"subscription-service/internal/plan/domain"
	"time"
)

type PlanResponse struct {
	ID               int64    `json:"id" example:"1"`
	Title            string   `json:"title" example:"Premium Plan"`
	Type             string   `json:"type" example:"yearly"`
	PriceAmount      int64    `json:"price_amount" example:"120000"`
	Currency         string   `json:"currency" example:"IRR"`
	AllowedRoles     []string `json:"allowed_roles" example:"customer,seller_real"`
	RenewalDiscount  int      `json:"renewal_discount" example:"20"`
	AutoRenewDefault bool     `json:"auto_renew_default" example:"true"`
	Description      string   `json:"description" example:"Best plan with full access"`
	IsActive         bool     `json:"is_active" example:"true"`
	CreatedAt        string   `json:"created_at" example:"2024-01-01T00:00:00Z"`
	UpdatedAt        string   `json:"updated_at" example:"2024-01-01T00:00:00Z"`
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
