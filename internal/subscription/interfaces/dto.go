package interfaces

import (
	"subscription-service/internal/subscription/application"
	"time"
)

// ----- User endpoints -----

type ListPlansInput struct {
	Roles string `query:"roles" doc:"Single role or comma-separated roles (e.g., customer or admin,customer)"`
}

type ListPlansOutput struct {
	Body struct {
		Status string                              `json:"status" example:"success"`
		Data   []*application.PlanListItemResponse `json:"data"`
	}
}

type PurchaseInput struct {
	Body struct {
		PlanID    int64 `json:"plan_id" required:"true" minimum:"1" doc:"Plan ID"`
		AutoRenew bool  `json:"auto_renew" doc:"Enable auto-renewal"`
	}
}

type PurchaseOutput struct {
	Body struct {
		Status string                       `json:"status" example:"success"`
		Data   application.PurchaseResponse `json:"data"`
	}
}

type GetStatusInput struct{}

type GetStatusOutput struct {
	Body struct {
		Status string                                 `json:"status" example:"success"`
		Data   application.SubscriptionStatusResponse `json:"data"`
	}
}

type CancelAutoRenewInput struct{}

type CancelAutoRenewOutput struct {
	Body struct {
		Status string                                 `json:"status" example:"success"`
		Data   *application.AdminSubscriptionResponse `json:"data"`
	}
}

type EnableAutoRenewInput struct {
	Body struct {
		Enabled bool `json:"enabled" doc:"Enable auto-renewal"`
	}
}

type EnableAutoRenewOutput struct {
	Body struct {
		Status string                                 `json:"status" example:"success"`
		Data   *application.AdminSubscriptionResponse `json:"data"`
	}
}

type RenewInput struct {
	Body struct {
		PlanID int64 `json:"plan_id" doc:"Plan ID (optional, 0 = current plan)"`
	}
}

type RenewOutput struct {
	Body struct {
		Status string                       `json:"status" example:"success"`
		Data   application.PurchaseResponse `json:"data"`
	}
}

// ----- Admin endpoints -----

type AdminCreateSubscriptionInput struct {
	Body struct {
		UserID          string     `json:"user_id" required:"true" doc:"User ID"`
		PlanID          int64      `json:"plan_id" required:"true" minimum:"1" doc:"Plan ID"`
		AutoRenew       bool       `json:"auto_renew" doc:"Enable auto-renewal"`
		PaymentAmount   int64      `json:"payment_amount" minimum:"0" doc:"Payment amount (0 uses plan price)"`
		DiscountApplied int        `json:"discount_applied" minimum:"0" maximum:"100" doc:"Discount percentage"`
		StartDate       *time.Time `json:"start_date" doc:"Start date (defaults to now)"`
		EndDate         *time.Time `json:"end_date" doc:"End date (defaults to plan duration)"`
	}
}

type AdminCreateSubscriptionOutput struct {
	Body struct {
		Status string                                      `json:"status" example:"success"`
		Data   application.AdminCreateSubscriptionResponse `json:"data"`
	}
}

type AdminGetSubscriptionInput struct {
	ID string `path:"id" doc:"Subscription ID (UUID)"`
}

type AdminGetSubscriptionOutput struct {
	Body struct {
		Status string                                 `json:"status" example:"success"`
		Data   *application.AdminSubscriptionResponse `json:"data"`
	}
}

type AdminListSubscriptionsInput struct {
	UserID string `query:"user_id" doc:"Filter by user ID"`
	Status string `query:"status" enum:"active,expired,cancelled,pending" doc:"Filter by status"`
	PlanID int64  `query:"plan_id" minimum:"0" doc:"Filter by plan ID"`
	Page   int    `query:"page" default:"1" minimum:"1" doc:"Page number"`
	Limit  int    `query:"limit" default:"20" minimum:"1" maximum:"100" doc:"Items per page"`
}

type AdminListSubscriptionsOutput struct {
	Body struct {
		Status string                                     `json:"status" example:"success"`
		Data   application.AdminListSubscriptionsResponse `json:"data"`
	}
}

type AdminUpdateSubscriptionInput struct {
	ID   string `path:"id" doc:"Subscription ID (UUID)"`
	Body struct {
		PlanID          *int64     `json:"plan_id" doc:"Plan ID"`
		StartDate       *time.Time `json:"start_date" doc:"Start date"`
		EndDate         *time.Time `json:"end_date" doc:"End date"`
		PaymentAmount   *int64     `json:"payment_amount" doc:"Payment amount"`
		DiscountApplied *int       `json:"discount_applied" minimum:"0" maximum:"100" doc:"Discount percentage"`
		AutoRenew       *bool      `json:"auto_renew" doc:"Enable auto-renewal"`
	}
}

type AdminUpdateSubscriptionOutput struct {
	Body struct {
		Status string                                 `json:"status" example:"success"`
		Data   *application.AdminSubscriptionResponse `json:"data"`
	}
}

type AdminCancelSubscriptionInput struct {
	ID string `path:"id" doc:"Subscription ID (UUID)"`
}

type AdminCancelSubscriptionOutput struct {
	Body struct {
		Status string                                 `json:"status" example:"success"`
		Data   *application.AdminSubscriptionResponse `json:"data"`
	}
}

type AdminExtendSubscriptionInput struct {
	ID   string `path:"id" doc:"Subscription ID (UUID)"`
	Body struct {
		Days int `json:"days" required:"true" minimum:"1" doc:"Number of days to extend"`
	}
}

type AdminExtendSubscriptionOutput struct {
	Body struct {
		Status string                                 `json:"status" example:"success"`
		Data   *application.AdminSubscriptionResponse `json:"data"`
	}
}
