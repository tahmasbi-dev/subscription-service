package interfaces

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
