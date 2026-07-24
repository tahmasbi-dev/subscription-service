package interfaces

import (
	"context"
	"net/http"
	"strings"
	"subscription-service/internal/common/middleware"

	"github.com/danielgtaylor/huma/v2"

	"subscription-service/internal/subscription/application"
	subCommands "subscription-service/internal/subscription/application/commands"
	subQueries "subscription-service/internal/subscription/application/queries"
	appError "subscription-service/pkg/errors"
	"subscription-service/pkg/httpx"
)

func RegisterSubscriptionRoutes(api huma.API, h *HTTPHandler) {
	userGroup := huma.NewGroup(api, "/api/v1/subscriptions")

	userGroup.UseMiddleware(
		middleware.AuthMiddleware(api),
	)

	adminGroup := huma.NewGroup(api, "/api/v1/admin")

	adminGroup.UseMiddleware(
		middleware.AuthMiddleware(api),
		middleware.RequireRole(api, "admin"),
	)

	// List Plans (user)
	huma.Register(userGroup, huma.Operation{
		OperationID: "list-subscription-plans",
		Method:      http.MethodGet,
		Path:        "/plans",
		Summary:     "List available plans for user",
		Tags:        []string{"Subscription (User)"},
	}, func(ctx context.Context, input *ListPlansInput) (*ListPlansOutput, error) {
		var roles []string

		if input.Roles != "" {
			parts := strings.Split(input.Roles, ",")
			for _, p := range parts {
				trimmed := strings.TrimSpace(p)
				if trimmed != "" {
					roles = append(roles, trimmed)
				}
			}
		}

		if len(roles) == 0 {
			// Fallback to user roles from context (injected by Huma middleware)
			if r, ok := ctx.Value("user_roles").([]string); ok {
				roles = r
			}
		}

		if len(roles) == 0 {
			return nil, httpx.NewErrorResponse(http.StatusBadRequest, appError.ErrMissingRolesParameter, "هیچ نقشی تعیین نشده است")
		}

		query := subQueries.ListPlansQuery{Role: roles}
		plans, err := h.listPlansHandler.Handle(ctx, query)
		if err != nil {
			return nil, toHumaError(err)
		}
		return &ListPlansOutput{
			Body: struct {
				Status string                              `json:"status" example:"success"`
				Data   []*application.PlanListItemResponse `json:"data"`
			}{
				Status: "success",
				Data:   plans,
			},
		}, nil
	})

	// 2. Purchase
	huma.Register(userGroup, huma.Operation{
		OperationID: "purchase-subscription",
		Method:      http.MethodPost,
		Path:        "/purchase",
		Summary:     "Purchase a subscription",
		Tags:        []string{"Subscription (User)"},
	}, func(ctx context.Context, input *PurchaseInput) (*PurchaseOutput, error) {
		userID := getUserID(ctx)
		if userID == "" {
			return nil, httpx.NewErrorResponse(http.StatusUnauthorized, appError.ErrUnauthorized, "missing user ID")
		}
		cmd := subCommands.PurchaseSubscriptionCommand{
			UserID:    userID,
			PlanID:    input.Body.PlanID,
			AutoRenew: input.Body.AutoRenew,
		}
		resp, err := h.purchaseHandler.Handle(ctx, cmd)
		if err != nil {
			return nil, toHumaError(err)
		}
		return &PurchaseOutput{
			Body: struct {
				Status string                       `json:"status" example:"success"`
				Data   application.PurchaseResponse `json:"data"`
			}{
				Status: "success",
				Data:   *resp,
			},
		}, nil
	})

	// 3. Get Status
	huma.Register(userGroup, huma.Operation{
		OperationID: "get-subscription-status",
		Method:      http.MethodGet,
		Path:        "/status",
		Summary:     "Get current subscription status",
		Tags:        []string{"Subscription (User)"},
	}, func(ctx context.Context, input *GetStatusInput) (*GetStatusOutput, error) {
		userID := getUserID(ctx)
		if userID == "" {
			return nil, httpx.NewErrorResponse(http.StatusUnauthorized, appError.ErrUnauthorized, "missing user ID")
		}
		query := subQueries.GetUserSubscriptionStatusQuery{UserID: userID}
		view, err := h.getStatusHandler.Handle(ctx, query)
		if err != nil {
			return nil, toHumaError(err)
		}
		return &GetStatusOutput{
			Body: struct {
				Status string                                 `json:"status" example:"success"`
				Data   application.SubscriptionStatusResponse `json:"data"`
			}{
				Status: "success",
				Data:   *view,
			},
		}, nil
	})

	// 4. Cancel Auto-Renew
	huma.Register(userGroup, huma.Operation{
		OperationID: "cancel-auto-renew",
		Method:      http.MethodPost,
		Path:        "/auto-renew/cancel",
		Summary:     "Cancel auto-renewal",
		Tags:        []string{"Subscription (User)"},
	}, func(ctx context.Context, input *CancelAutoRenewInput) (*CancelAutoRenewOutput, error) {
		userID := getUserID(ctx)
		if userID == "" {
			return nil, httpx.NewErrorResponse(http.StatusUnauthorized, appError.ErrUnauthorized, "missing user ID")
		}
		cmd := subCommands.CancelAutoRenewCommand{UserID: userID}
		resp, err := h.cancelAutoRenewHandler.Handle(ctx, cmd)
		if err != nil {
			return nil, toHumaError(err)
		}
		return &CancelAutoRenewOutput{
			Body: struct {
				Status string                                 `json:"status" example:"success"`
				Data   *application.AdminSubscriptionResponse `json:"data"`
			}{
				Status: "success",
				Data:   resp,
			},
		}, nil
	})

	// 5. Enable Auto-Renew
	huma.Register(userGroup, huma.Operation{
		OperationID: "enable-auto-renew",
		Method:      http.MethodPost,
		Path:        "/auto-renew/enable",
		Summary:     "Enable auto-renewal",
		Tags:        []string{"Subscription (User)"},
	}, func(ctx context.Context, input *EnableAutoRenewInput) (*EnableAutoRenewOutput, error) {
		userID := getUserID(ctx)
		if userID == "" {
			return nil, httpx.NewErrorResponse(http.StatusUnauthorized, appError.ErrUnauthorized, "missing user ID")
		}
		cmd := subCommands.EnableAutoRenewCommand{UserID: userID}
		resp, err := h.enableAutoRenewHandler.Handle(ctx, cmd)
		if err != nil {
			return nil, toHumaError(err)
		}
		return &EnableAutoRenewOutput{
			Body: struct {
				Status string                                 `json:"status" example:"success"`
				Data   *application.AdminSubscriptionResponse `json:"data"`
			}{
				Status: "success",
				Data:   resp,
			},
		}, nil
	})

	// 6. Manual Renew
	huma.Register(userGroup, huma.Operation{
		OperationID: "renew-subscription",
		Method:      http.MethodPost,
		Path:        "/renew",
		Summary:     "Manually renew a subscription",
		Tags:        []string{"Subscription (User)"},
	}, func(ctx context.Context, input *RenewInput) (*RenewOutput, error) {
		userID := getUserID(ctx)
		if userID == "" {
			return nil, httpx.NewErrorResponse(http.StatusUnauthorized, appError.ErrUnauthorized, "missing user ID")
		}
		cmd := subCommands.RenewSubscriptionCommand{
			UserID: userID,
			PlanID: input.Body.PlanID,
		}
		resp, err := h.renewHandler.Handle(ctx, cmd)
		if err != nil {
			return nil, toHumaError(err)
		}
		return &RenewOutput{
			Body: struct {
				Status string                       `json:"status" example:"success"`
				Data   application.PurchaseResponse `json:"data"`
			}{
				Status: "success",
				Data:   *resp,
			},
		}, nil
	})

	// Admin endpoints

	// 7. Admin Create Subscription
	huma.Register(adminGroup, huma.Operation{
		OperationID: "admin-create-subscription",
		Method:      http.MethodPost,
		Path:        "/subscriptions",
		Summary:     "Create subscription for a user (admin)",
		Tags:        []string{"Subscription Admin"},
	}, func(ctx context.Context, input *AdminCreateSubscriptionInput) (*AdminCreateSubscriptionOutput, error) {
		adminID := getAdminID(ctx)
		if adminID == "" {
			return nil, httpx.NewErrorResponse(http.StatusUnauthorized, appError.ErrUnauthorized, "missing admin ID")
		}
		cmd := subCommands.AdminCreateSubscriptionCommand{
			AdminID:         adminID,
			UserID:          input.Body.UserID,
			PlanID:          input.Body.PlanID,
			AutoRenew:       input.Body.AutoRenew,
			PaymentAmount:   input.Body.PaymentAmount,
			DiscountApplied: input.Body.DiscountApplied,
		}
		if input.Body.StartDate != nil {
			cmd.StartDate = *input.Body.StartDate
		}
		if input.Body.EndDate != nil {
			cmd.EndDate = *input.Body.EndDate
		}
		resp, err := h.adminCreateHandler.Handle(ctx, cmd)
		if err != nil {
			return nil, toHumaError(err)
		}
		return &AdminCreateSubscriptionOutput{
			Body: struct {
				Status string                                      `json:"status" example:"success"`
				Data   application.AdminCreateSubscriptionResponse `json:"data"`
			}{
				Status: "success",
				Data:   *resp,
			},
		}, nil
	})

	// 8. Admin Get Subscription
	huma.Register(adminGroup, huma.Operation{
		OperationID: "admin-get-subscription",
		Method:      http.MethodGet,
		Path:        "/subscriptions/{id}",
		Summary:     "Get subscription by ID (admin)",
		Tags:        []string{"Subscription Admin"},
	}, func(ctx context.Context, input *AdminGetSubscriptionInput) (*AdminGetSubscriptionOutput, error) {
		adminID := getAdminID(ctx)
		if adminID == "" {
			return nil, httpx.NewErrorResponse(http.StatusUnauthorized, appError.ErrUnauthorized, "missing admin ID")
		}
		query := subQueries.GetSubscriptionByIDQuery{SubscriptionID: input.ID}
		resp, err := h.adminGetHandler.Handle(ctx, query)
		if err != nil {
			return nil, toHumaError(err)
		}
		return &AdminGetSubscriptionOutput{
			Body: struct {
				Status string                                 `json:"status" example:"success"`
				Data   *application.AdminSubscriptionResponse `json:"data"`
			}{
				Status: "success",
				Data:   resp,
			},
		}, nil
	})

	// 9. Admin List Subscriptions
	huma.Register(adminGroup, huma.Operation{
		OperationID: "admin-list-subscriptions",
		Method:      http.MethodGet,
		Path:        "/subscriptions",
		Summary:     "List subscriptions with filters (admin)",
		Tags:        []string{"Subscription Admin"},
	}, func(ctx context.Context, input *AdminListSubscriptionsInput) (*AdminListSubscriptionsOutput, error) {
		adminID := getAdminID(ctx)
		if adminID == "" {
			return nil, httpx.NewErrorResponse(http.StatusUnauthorized, appError.ErrUnauthorized, "missing admin ID")
		}
		query := subQueries.AdminListSubscriptionsQuery{
			UserID: input.UserID,
			Status: input.Status,
			PlanID: input.PlanID,
			Page:   input.Page,
			Limit:  input.Limit,
		}
		resp, err := h.adminListHandler.Handle(ctx, query)
		if err != nil {
			return nil, toHumaError(err)
		}
		return &AdminListSubscriptionsOutput{
			Body: struct {
				Status string                                     `json:"status" example:"success"`
				Data   application.AdminListSubscriptionsResponse `json:"data"`
			}{
				Status: "success",
				Data:   *resp,
			},
		}, nil
	})

	// 10. Admin Update Subscription
	huma.Register(adminGroup, huma.Operation{
		OperationID: "admin-update-subscription",
		Method:      http.MethodPut,
		Path:        "/subscriptions/{id}",
		Summary:     "Update subscription (admin)",
		Tags:        []string{"Subscription Admin"},
	}, func(ctx context.Context, input *AdminUpdateSubscriptionInput) (*AdminUpdateSubscriptionOutput, error) {
		adminID := getAdminID(ctx)
		if adminID == "" {
			return nil, httpx.NewErrorResponse(http.StatusUnauthorized, appError.ErrUnauthorized, "missing admin ID")
		}
		cmd := subCommands.AdminUpdateSubscriptionCommand{
			AdminID:         adminID,
			SubscriptionID:  input.ID,
			PlanID:          input.Body.PlanID,
			StartDate:       input.Body.StartDate,
			EndDate:         input.Body.EndDate,
			PaymentAmount:   input.Body.PaymentAmount,
			DiscountApplied: input.Body.DiscountApplied,
			AutoRenew:       input.Body.AutoRenew,
		}
		resp, err := h.adminUpdateHandler.Handle(ctx, cmd)
		if err != nil {
			return nil, toHumaError(err)
		}
		return &AdminUpdateSubscriptionOutput{
			Body: struct {
				Status string                                 `json:"status" example:"success"`
				Data   *application.AdminSubscriptionResponse `json:"data"`
			}{
				Status: "success",
				Data:   resp,
			},
		}, nil
	})

	// 11. Admin Cancel Subscription
	huma.Register(adminGroup, huma.Operation{
		OperationID: "admin-cancel-subscription",
		Method:      http.MethodPatch,
		Path:        "/subscriptions/{id}/cancel",
		Summary:     "Cancel subscription (admin)",
		Tags:        []string{"Subscription Admin"},
	}, func(ctx context.Context, input *AdminCancelSubscriptionInput) (*AdminCancelSubscriptionOutput, error) {
		adminID := getAdminID(ctx)
		if adminID == "" {
			return nil, httpx.NewErrorResponse(http.StatusUnauthorized, appError.ErrUnauthorized, "missing admin ID")
		}
		cmd := subCommands.AdminCancelSubscriptionCommand{
			AdminID:        adminID,
			SubscriptionID: input.ID,
		}
		resp, err := h.adminCancelHandler.Handle(ctx, cmd)
		if err != nil {
			return nil, toHumaError(err)
		}
		return &AdminCancelSubscriptionOutput{
			Body: struct {
				Status string                                 `json:"status" example:"success"`
				Data   *application.AdminSubscriptionResponse `json:"data"`
			}{
				Status: "success",
				Data:   resp,
			},
		}, nil
	})

	// 12. Admin Extend Subscription
	huma.Register(adminGroup, huma.Operation{
		OperationID: "admin-extend-subscription",
		Method:      http.MethodPatch,
		Path:        "/subscriptions/{id}/extend",
		Summary:     "Extend subscription by days (admin)",
		Tags:        []string{"Subscription Admin"},
	}, func(ctx context.Context, input *AdminExtendSubscriptionInput) (*AdminExtendSubscriptionOutput, error) {
		adminID := getAdminID(ctx)
		if adminID == "" {
			return nil, httpx.NewErrorResponse(http.StatusUnauthorized, appError.ErrUnauthorized, "missing admin ID")
		}
		cmd := subCommands.AdminExtendSubscriptionCommand{
			AdminID:        adminID,
			SubscriptionID: input.ID,
			Days:           input.Body.Days,
		}
		resp, err := h.adminExtendHandler.Handle(ctx, cmd)
		if err != nil {
			return nil, toHumaError(err)
		}
		return &AdminExtendSubscriptionOutput{
			Body: struct {
				Status string                                 `json:"status" example:"success"`
				Data   *application.AdminSubscriptionResponse `json:"data"`
			}{
				Status: "success",
				Data:   resp,
			},
		}, nil
	})
}
