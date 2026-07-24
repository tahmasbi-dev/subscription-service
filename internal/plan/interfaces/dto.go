package interfaces

import "subscription-service/internal/plan/application"

// CreatePlanInput for POST /admin/plans
type CreatePlanInput struct {
	Body struct {
		Title            string   `json:"title" required:"true" minLength:"3" maxLength:"100" doc:"Plan title"`
		Type             string   `json:"type" required:"true" enum:"monthly,yearly" doc:"Plan type"`
		Currency         string   `json:"currency" required:"false" doc:"Currency"`
		PriceAmount      int64    `json:"price_amount" required:"true" minimum:"1" doc:"Price in smallest currency unit"`
		AllowedRoles     []string `json:"allowed_roles" required:"true" minItems:"1" doc:"Roles that can purchase"`
		RenewalDiscount  int      `json:"renewal_discount" default:"0" minimum:"0" maximum:"100" doc:"Discount % for renewal"`
		AutoRenewDefault bool     `json:"auto_renew_default" doc:"Enable auto-renew by default"`
		Description      string   `json:"description" doc:"Plan description"`
	}
}

// CreatePlanOutput response
type CreatePlanOutput struct {
	Body struct {
		Status string                   `json:"status" example:"success"`
		Data   application.PlanResponse `json:"data"`
	}
}

// ListPlansInput for GET /admin/plans?role=...
type ListPlansInput struct {
	Role string `query:"role" doc:"Filter by role"`
}

// ListPlansOutput
type ListPlansOutput struct {
	Body struct {
		Status string                      `json:"status" example:"success"`
		Data   []*application.PlanResponse `json:"data"`
	}
}

// GetPlanInput for GET /admin/plans/{id}
type GetPlanInput struct {
	ID int64 `path:"id" minimum:"1" doc:"Plan ID"`
}

// GetPlanOutput
type GetPlanOutput struct {
	Body struct {
		Status string                   `json:"status" example:"success"`
		Data   application.PlanResponse `json:"data"`
	}
}

// GetPlanByTitleInput for GET /admin/plans/by-title?title=...
type GetPlanByTitleInput struct {
	Title string `query:"title" required:"true" doc:"Plan title"`
}

// GetPlanByTitleOutput
type GetPlanByTitleOutput struct {
	Body struct {
		Status string                   `json:"status" example:"success"`
		Data   application.PlanResponse `json:"data"`
	}
}

// UpdatePlanInput for PUT /admin/plans/{id}
type UpdatePlanInput struct {
	ID   int64 `path:"id" minimum:"1"`
	Body struct {
		Title            string   `json:"title" required:"true" minLength:"3" maxLength:"100"`
		Type             string   `json:"type" required:"true" enum:"monthly,yearly"`
		PriceAmount      int64    `json:"price_amount" required:"true" minimum:"1"`
		AllowedRoles     []string `json:"allowed_roles" required:"true" minItems:"1"`
		RenewalDiscount  int      `json:"renewal_discount" default:"0" minimum:"0" maximum:"100"`
		AutoRenewDefault bool     `json:"auto_renew_default"`
		Description      string   `json:"description"`
	}
}

// UpdatePlanOutput
type UpdatePlanOutput struct {
	Body struct {
		Status string                   `json:"status" example:"success"`
		Data   application.PlanResponse `json:"data"`
	}
}

// DeactivatePlanInput for PATCH /admin/plans/{id}/deactivate
type DeactivatePlanInput struct {
	ID   int64 `path:"id" minimum:"1"`
	Body struct {
		Reason string `json:"reason" doc:"Reason for deactivation"`
	}
}

// DeactivatePlanOutput
type DeactivatePlanOutput struct {
	Body struct {
		Status string                   `json:"status" example:"success"`
		Data   application.PlanResponse `json:"data"`
	}
}

// RestorePlanInput for PATCH /admin/plans/{id}/restore
type RestorePlanInput struct {
	ID int64 `path:"id" minimum:"1"`
}

// RestorePlanOutput
type RestorePlanOutput struct {
	Body struct {
		Status string                   `json:"status" example:"success"`
		Data   application.PlanResponse `json:"data"`
	}
}
