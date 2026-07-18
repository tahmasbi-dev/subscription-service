package interfaces

import (
	"subscription-service/internal/plan/domain"
	"time"
)

type CreatePlanRequest struct {
	Title            string   `json:"title" validate:"required,min=3,max=100"`
	Type             string   `json:"type" validate:"required,oneof=monthly yearly"`
	PriceAmount      int64    `json:"price_amount" validate:"required,gt=0"`
	AllowedRoles     []string `json:"allowed_roles" validate:"required,min=1"`
	RenewalDiscount  int      `json:"renewal_discount" validate:"min=0,max=100"`
	AutoRenewDefault bool     `json:"auto_renew_default"`
	Description      string   `json:"description"`
}

type UpdatePlanRequest struct {
	Title            string   `json:"title" validate:"required,min=3,max=100"`
	Type             string   `json:"type" validate:"required,oneof=monthly yearly"`
	PriceAmount      int64    `json:"price_amount" validate:"required,gt=0"`
	AllowedRoles     []string `json:"allowed_roles" validate:"required,min=1"`
	RenewalDiscount  int      `json:"renewal_discount" validate:"min=0,max=100"`
	AutoRenewDefault bool     `json:"auto_renew_default"`
	Description      string   `json:"description"`
}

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

type ErrorResponse struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// DTO Mapper
// toPlanResponse converts a domain Plan to the API response DTO.
func (h *HTTPHandler) toPlanResponse(p *domain.Plan) PlanResponse {
	return PlanResponse{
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
