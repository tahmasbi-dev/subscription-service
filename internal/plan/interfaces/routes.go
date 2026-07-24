package interfaces

import (
	"context"
	"net/http"
	"subscription-service/internal/common/middleware"

	"github.com/danielgtaylor/huma/v2"

	"subscription-service/internal/plan/application"
	planCommands "subscription-service/internal/plan/application/commands"
	planQueries "subscription-service/internal/plan/application/queries"
)

func RegisterPlanRoutes(api huma.API, h *HTTPHandler) {
	adminGroup := huma.NewGroup(api, "/api/v1/admin")

	adminGroup.UseMiddleware(
		middleware.AuthMiddleware(api),
	)

	adminGroup.UseMiddleware(
		middleware.RequireRole(api, "admin"),
	)

	// 1. Create Plan
	huma.Register(adminGroup, huma.Operation{
		OperationID: "create-plan",
		Method:      http.MethodPost,
		Path:        "/plans",
		Summary:     "Create a new membership plan",
		Tags:        []string{"Plan Management"},
	}, func(ctx context.Context, input *CreatePlanInput) (*CreatePlanOutput, error) {
		adminID := getAdminID(ctx)
		if adminID == "" {
			return nil, huma.Error401Unauthorized("شناسه کاربری یافت نشد")
		}

		cmd := planCommands.CreatePlanCommand{
			Title:            input.Body.Title,
			Type:             input.Body.Type,
			PriceAmount:      input.Body.PriceAmount,
			AllowedRoles:     input.Body.AllowedRoles,
			RenewalDiscount:  input.Body.RenewalDiscount,
			AutoRenewDefault: input.Body.AutoRenewDefault,
			Description:      input.Body.Description,
			CreatedBy:        adminID,
		}
		plan, err := h.createHandler.Handle(ctx, cmd)
		if err != nil {
			return nil, toHumaError(err)
		}
		return &CreatePlanOutput{
			Body: struct {
				Status string                   `json:"status" example:"success"`
				Data   application.PlanResponse `json:"data"`
			}{
				Status: "success",
				Data:   *plan,
			},
		}, nil
	})

	// 2. List Plans
	huma.Register(adminGroup, huma.Operation{
		OperationID: "list-plans",
		Method:      http.MethodGet,
		Path:        "/plans",
		Summary:     "List plans (admin)",
		Tags:        []string{"Plan Management"},
	}, func(ctx context.Context, input *ListPlansInput) (*ListPlansOutput, error) {
		var query planQueries.ListPlansQuery
		if input.Role != "" {
			query.Role = []string{input.Role}
		}
		plans, err := h.listHandler.Handle(ctx, query)
		if err != nil {
			return nil, toHumaError(err)
		}
		return &ListPlansOutput{
			Body: struct {
				Status string                      `json:"status" example:"success"`
				Data   []*application.PlanResponse `json:"data"`
			}{
				Status: "success",
				Data:   plans,
			},
		}, nil
	})

	// 3. Get Plan by ID
	huma.Register(adminGroup, huma.Operation{
		OperationID: "get-plan",
		Method:      http.MethodGet,
		Path:        "/plans/{id}",
		Summary:     "Get a plan by ID",
		Tags:        []string{"Plan Management"},
	}, func(ctx context.Context, input *GetPlanInput) (*GetPlanOutput, error) {
		plan, err := h.getHandler.Handle(ctx, planQueries.GetPlanQuery{ID: input.ID})
		if err != nil {
			return nil, toHumaError(err)
		}
		return &GetPlanOutput{
			Body: struct {
				Status string                   `json:"status" example:"success"`
				Data   application.PlanResponse `json:"data"`
			}{
				Status: "success",
				Data:   *plan,
			},
		}, nil
	})

	// 4. Get Plan by Title
	huma.Register(adminGroup, huma.Operation{
		OperationID: "get-plan-by-title",
		Method:      http.MethodGet,
		Path:        "/plans/by-title",
		Summary:     "Get a plan by title",
		Tags:        []string{"Plan Management"},
	}, func(ctx context.Context, input *GetPlanByTitleInput) (*GetPlanByTitleOutput, error) {
		plan, err := h.getByTitleHandler.Handle(ctx, planQueries.GetPlanByTitleQuery{Title: input.Title})
		if err != nil {
			return nil, toHumaError(err)
		}
		return &GetPlanByTitleOutput{
			Body: struct {
				Status string                   `json:"status" example:"success"`
				Data   application.PlanResponse `json:"data"`
			}{
				Status: "success",
				Data:   *plan,
			},
		}, nil
	})

	// 5. Update Plan
	huma.Register(adminGroup, huma.Operation{
		OperationID: "update-plan",
		Method:      http.MethodPut,
		Path:        "/plans/{id}",
		Summary:     "Update an existing plan",
		Tags:        []string{"Plan Management"},
	}, func(ctx context.Context, input *UpdatePlanInput) (*UpdatePlanOutput, error) {
		adminID := getAdminID(ctx)
		if adminID == "" {
			return nil, huma.Error401Unauthorized("missing user ID")
		}

		cmd := planCommands.UpdatePlanCommand{
			ID:               input.ID,
			Title:            input.Body.Title,
			Type:             input.Body.Type,
			PriceAmount:      input.Body.PriceAmount,
			PriceCurrency:    "IRR",
			AllowedRoles:     input.Body.AllowedRoles,
			RenewalDiscount:  input.Body.RenewalDiscount,
			AutoRenewDefault: input.Body.AutoRenewDefault,
			Description:      input.Body.Description,
			UpdatedBy:        adminID,
		}
		plan, err := h.updateHandler.Handle(ctx, cmd)
		if err != nil {
			return nil, toHumaError(err)
		}
		return &UpdatePlanOutput{
			Body: struct {
				Status string                   `json:"status" example:"success"`
				Data   application.PlanResponse `json:"data"`
			}{
				Status: "success",
				Data:   *plan,
			},
		}, nil
	})

	// 6. Deactivate Plan
	huma.Register(adminGroup, huma.Operation{
		OperationID: "deactivate-plan",
		Method:      http.MethodPatch,
		Path:        "/plans/{id}/deactivate",
		Summary:     "Deactivate a plan (soft delete)",
		Tags:        []string{"Plan Management"},
	}, func(ctx context.Context, input *DeactivatePlanInput) (*DeactivatePlanOutput, error) {
		adminID := getAdminID(ctx)
		if adminID == "" {
			return nil, huma.Error401Unauthorized("missing user ID")
		}

		cmd := planCommands.DeactivatePlanCommand{
			ID:        input.ID,
			Reason:    input.Body.Reason,
			UpdatedBy: adminID,
		}
		plan, err := h.deactivateHandler.Handle(ctx, cmd)
		if err != nil {
			return nil, toHumaError(err)
		}
		return &DeactivatePlanOutput{
			Body: struct {
				Status string                   `json:"status" example:"success"`
				Data   application.PlanResponse `json:"data"`
			}{
				Status: "success",
				Data:   *plan,
			},
		}, nil
	})

	// 7. Restore Plan
	huma.Register(adminGroup, huma.Operation{
		OperationID: "restore-plan",
		Method:      http.MethodPatch,
		Path:        "/plans/{id}/restore",
		Summary:     "Restore a deactivated plan",
		Tags:        []string{"Plan Management"},
	}, func(ctx context.Context, input *RestorePlanInput) (*RestorePlanOutput, error) {
		adminID := getAdminID(ctx)
		if adminID == "" {
			return nil, huma.Error401Unauthorized("missing user ID")
		}

		cmd := planCommands.RestorePlanCommand{
			ID:        input.ID,
			UpdatedBy: adminID,
		}
		plan, err := h.restoreHandler.Handle(ctx, cmd)
		if err != nil {
			return nil, toHumaError(err)
		}
		return &RestorePlanOutput{
			Body: struct {
				Status string                   `json:"status" example:"success"`
				Data   application.PlanResponse `json:"data"`
			}{
				Status: "success",
				Data:   *plan,
			},
		}, nil
	})
}
