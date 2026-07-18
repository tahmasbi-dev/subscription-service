package interfaces

import (
	"log/slog"
	"strconv"
	appError "subscription-service/pkg/errors"
	"subscription-service/pkg/httpx"
	"subscription-service/pkg/logger"

	"github.com/gofiber/fiber/v3"

	"subscription-service/internal/plan/application"
	"subscription-service/internal/plan/domain"
)

// HTTPHandler handles HTTP requests for Plan operations using Fiber.
type HTTPHandler struct {
	createHandler     *application.CreatePlanHandler
	updateHandler     *application.UpdatePlanHandler
	deactivateHandler *application.DeactivatePlanHandler
	getHandler        *application.GetPlanHandler
	listHandler       *application.ListPlansHandler
	getByTitleHandler *application.GetPlanByTitleHandler
	restoreHandler    *application.RestorePlanHandler
	logger            *slog.Logger
}

// NewHTTPHandler creates a new Plan HTTP handler.
func NewHTTPHandler(
	createHandler *application.CreatePlanHandler,
	deactivateHandler *application.DeactivatePlanHandler,
	getHandler *application.GetPlanHandler,
	listHandler *application.ListPlansHandler,
	getByTitleHandler *application.GetPlanByTitleHandler,
	updateHandler *application.UpdatePlanHandler,
	restoreHandler *application.RestorePlanHandler,
	logger *slog.Logger,
) *HTTPHandler {
	return &HTTPHandler{
		createHandler:     createHandler,
		updateHandler:     updateHandler,
		deactivateHandler: deactivateHandler,
		listHandler:       listHandler,
		getHandler:        getHandler,
		getByTitleHandler: getByTitleHandler,
		restoreHandler:    restoreHandler,
		logger:            logger,
	}
}

// CreatePlan handles POST /api/v1/admin/plans
func (h *HTTPHandler) CreatePlan(c fiber.Ctx) error {
	// Get base request logger (already has request_id, maybe user_id later)
	reqLogger := logger.GetCtxLogger(c)

	// Add component and handler fields
	reqLogger = logger.WithComponent(reqLogger, "http-handler")
	reqLogger = logger.WithHandler(reqLogger, "CreatePlan")

	adminID, ok := c.Locals("user_id").(string)
	if !ok || adminID == "" {
		reqLogger.Warn("create plan failed: missing or invalid user_id")
		return h.handleError(c, domain.ErrInvalidUserID)
	}
	reqLogger = logger.WithUserID(reqLogger, adminID)

	ctx := logger.WithContext(c.Context(), reqLogger)

	var req CreatePlanRequest
	if err := c.Bind().JSON(&req); err != nil {
		reqLogger.Warn("invalid request body", slog.String("error", err.Error()))
		return httpx.Error(c, fiber.StatusBadRequest, appError.ErrInvalidRequestBody, "ساختار بدنه درخواست اشتباه است")
	}

	reqLogger.Info("creating plan",
		slog.String("title", req.Title),
		slog.String("type", req.Type),
		slog.Int64("price", req.PriceAmount),
	)

	cmd := application.CreatePlanCommand{
		Title:            req.Title,
		Type:             req.Type,
		PriceAmount:      req.PriceAmount,
		AllowedRoles:     req.AllowedRoles,
		RenewalDiscount:  req.RenewalDiscount,
		AutoRenewDefault: req.AutoRenewDefault,
		Description:      req.Description,
		CreatedBy:        adminID,
	}

	plan, err := h.createHandler.Handle(ctx, cmd)
	if err != nil {
		reqLogger.Warn("create plan use case failed", slog.String("error", err.Error()))
		return h.handleError(c, err)
	}

	reqLogger.Info("plan created successfully",
		slog.Int64("plan_id", plan.ID),
		slog.String("title", plan.Title),
	)

	resp := h.toPlanResponse(plan)
	return httpx.Success(c, fiber.StatusOK, resp)
}

// ListPlans handles GET /api/v1/admin/plans (and also GET /plans?role=...)
func (h *HTTPHandler) ListPlans(c fiber.Ctx) error {
	// Get request-scoped logger
	reqLogger := logger.GetCtxLogger(c)

	// Add component and handler fields
	reqLogger = logger.WithComponent(reqLogger, "http-handler")
	reqLogger = logger.WithHandler(reqLogger, "ListPlans")

	// Try to add user_id if available (non-admin users may not have it)
	if userID, ok := c.Locals("user_id").(string); ok && userID != "" {
		reqLogger = logger.WithUserID(reqLogger, userID)
	}

	// Put enriched logger into context for downstream layers
	ctx := logger.WithContext(c.Context(), reqLogger)

	role := c.Query("role")
	reqLogger.Info("listing plans",
		slog.String("role", role),
	)

	// Build command: only set Role if the query parameter is non-empty
	var cmd application.ListPlansCommand
	if role != "" {
		cmd = application.ListPlansCommand{Role: []string{role}}
	} else {
		cmd = application.ListPlansCommand{Role: []string{}}
	}

	plans, err := h.listHandler.Handle(ctx, cmd)
	if err != nil {
		reqLogger.Warn("list plans failed",
			slog.String("error", err.Error()),
			slog.String("role", role),
		)
		return h.handleError(c, err)
	}

	reqLogger.Info("plans listed successfully",
		slog.Int("count", len(plans)),
		slog.String("role", role),
	)

	resp := make([]PlanResponse, len(plans))
	for i, p := range plans {
		resp[i] = h.toPlanResponse(p)
	}
	return httpx.Success(c, fiber.StatusOK, resp)
}

// GetPlan handles GET /api/v1/admin/plans/:id
func (h *HTTPHandler) GetPlan(c fiber.Ctx) error {
	// Get request-scoped logger
	reqLogger := logger.GetCtxLogger(c)

	// Add component and handler fields
	reqLogger = logger.WithComponent(reqLogger, "http-handler")
	reqLogger = logger.WithHandler(reqLogger, "GetPlan")

	// Add user_id if available
	if userID, ok := c.Locals("user_id").(string); ok && userID != "" {
		reqLogger = logger.WithUserID(reqLogger, userID)
	}

	// Put enriched logger into context
	ctx := logger.WithContext(c.Context(), reqLogger)

	// Parse ID
	idStr := c.Params("id")
	id, err := strconv.Atoi(idStr)
	if err != nil || id <= 0 {
		attrs := []any{slog.String("id", idStr)}
		if err != nil {
			attrs = append(attrs, slog.String("error", err.Error()))
		} else {
			attrs = append(attrs, slog.String("error", "id must be positive"))
		}
		reqLogger.Warn("invalid plan ID", attrs...)
		return h.handleError(c, domain.ErrInvalidPlanID)
	}

	planID := int64(id)
	reqLogger.Info("getting plan", slog.Int64("plan_id", planID))

	cmd := application.GetPlanCommand{ID: planID}
	plan, err := h.getHandler.Handle(ctx, cmd)
	if err != nil {
		reqLogger.Warn("get plan failed",
			slog.Int64("plan_id", planID),
			slog.String("error", err.Error()),
		)
		return h.handleError(c, err)
	}

	reqLogger.Info("plan retrieved successfully",
		slog.Int64("plan_id", plan.ID),
		slog.String("title", plan.Title),
	)

	resp := h.toPlanResponse(plan)
	return httpx.Success(c, fiber.StatusOK, resp)
}

// GetPlanByTitle handles GET /api/v1/admin/plans/by-title?title=...
func (h *HTTPHandler) GetPlanByTitle(c fiber.Ctx) error {
	// Get request-scoped logger
	reqLogger := logger.GetCtxLogger(c)

	// Add component and handler fields
	reqLogger = logger.WithComponent(reqLogger, "http-handler")
	reqLogger = logger.WithHandler(reqLogger, "GetPlanByTitle")

	// Add user_id if available
	if userID, ok := c.Locals("user_id").(string); ok && userID != "" {
		reqLogger = logger.WithUserID(reqLogger, userID)
	}

	// Put enriched logger into context for downstream layers
	ctx := logger.WithContext(c.Context(), reqLogger)

	title := c.Query("title")
	if title == "" {
		reqLogger.Warn("get plan by title failed: missing title query parameter")
		return httpx.Error(c, fiber.StatusBadRequest, appError.ErrMissingTitle, "نام پکیچ نمیتواند خالی باشد")
	}

	reqLogger.Info("getting plan by title", slog.String("title", title))

	cmd := application.GetPlanByTitleCommand{Title: title}
	plan, err := h.getByTitleHandler.Handle(ctx, cmd)
	if err != nil {
		reqLogger.Warn("get plan by title failed",
			slog.String("title", title),
			slog.String("error", err.Error()),
		)
		return h.handleError(c, err)
	}

	reqLogger.Info("plan retrieved by title successfully",
		slog.Int64("plan_id", plan.ID),
		slog.String("title", plan.Title),
	)

	resp := h.toPlanResponse(plan)
	return httpx.Success(c, fiber.StatusOK, resp)
}

// UpdatePlan handles PUT /api/v1/admin/plans/:id
func (h *HTTPHandler) UpdatePlan(c fiber.Ctx) error {
	// Get request-scoped logger
	reqLogger := logger.GetCtxLogger(c)

	// Add component and handler fields
	reqLogger = logger.WithComponent(reqLogger, "http-handler")
	reqLogger = logger.WithHandler(reqLogger, "UpdatePlan")

	adminID, ok := c.Locals("user_id").(string)
	if !ok || adminID == "" {
		reqLogger.Warn("update plan failed: missing or invalid user_id")
		return h.handleError(c, domain.ErrInvalidUserID)
	}
	reqLogger = logger.WithUserID(reqLogger, adminID)

	// Put enriched logger into context for downstream layers
	ctx := logger.WithContext(c.Context(), reqLogger)

	// Parse ID
	id, err := strconv.Atoi(c.Params("id"))
	if err != nil || id <= 0 {
		reqLogger.Warn("invalid plan ID", slog.String("id", c.Params("id")))
		return h.handleError(c, domain.ErrInvalidPlanID)
	}
	planID := int64(id)

	// Parse request body
	var req UpdatePlanRequest
	if err = c.Bind().JSON(&req); err != nil {
		reqLogger.Warn("invalid request body", slog.String("error", err.Error()))
		return httpx.Error(c, fiber.StatusBadRequest, appError.ErrInvalidRequestBody, "ساختار بدنه درخواست اشتباه است")
	}

	reqLogger.Info("updating plan",
		slog.Int64("plan_id", planID),
		slog.String("title", req.Title),
		slog.String("type", req.Type),
		slog.Int64("price", req.PriceAmount),
	)

	cmd := application.UpdatePlanCommand{
		ID:               planID,
		Title:            req.Title,
		Type:             req.Type,
		PriceAmount:      req.PriceAmount,
		PriceCurrency:    "IRR",
		AllowedRoles:     req.AllowedRoles,
		RenewalDiscount:  req.RenewalDiscount,
		AutoRenewDefault: req.AutoRenewDefault,
		Description:      req.Description,
		UpdatedBy:        adminID,
	}

	plan, err := h.updateHandler.Handle(ctx, cmd)
	if err != nil {
		reqLogger.Warn("update plan failed",
			slog.Int64("plan_id", planID),
			slog.String("error", err.Error()),
		)
		return h.handleError(c, err)
	}

	reqLogger.Info("plan updated successfully",
		slog.Int64("plan_id", plan.ID),
		slog.String("title", plan.Title),
	)

	resp := h.toPlanResponse(plan)
	return httpx.Success(c, fiber.StatusOK, resp)
}

// DeactivatePlan handles PATCH /api/v1/admin/plans/:id/deactivate
func (h *HTTPHandler) DeactivatePlan(c fiber.Ctx) error {
	// Get request-scoped logger
	reqLogger := logger.GetCtxLogger(c)

	// Add component and handler fields
	reqLogger = logger.WithComponent(reqLogger, "http-handler")
	reqLogger = logger.WithHandler(reqLogger, "DeactivatePlan")

	adminID, ok := c.Locals("user_id").(string)
	if !ok || adminID == "" {
		reqLogger.Warn("deactivate plan failed: missing or invalid user_id")
		return h.handleError(c, domain.ErrInvalidUserID)
	}
	reqLogger = logger.WithUserID(reqLogger, adminID)

	// Put enriched logger into context for downstream layers
	ctx := logger.WithContext(c.Context(), reqLogger)

	// Parse plan ID
	id, err := strconv.Atoi(c.Params("id"))
	if err != nil || id <= 0 {
		reqLogger.Warn("invalid plan ID", slog.String("id", c.Params("id")))
		return h.handleError(c, domain.ErrInvalidPlanID)
	}
	planID := int64(id)

	// Parse optional reason
	type deactivateRequest struct {
		Reason string `json:"reason"`
	}
	var req deactivateRequest
	_ = c.Bind().JSON(&req) // reason is optional

	reqLogger.Info("deactivating plan",
		slog.Int64("plan_id", planID),
		slog.String("reason", req.Reason),
	)

	cmd := application.DeactivatePlanCommand{
		ID:        planID,
		Reason:    req.Reason,
		UpdatedBy: adminID,
	}

	plan, err := h.deactivateHandler.Handle(ctx, cmd)
	if err != nil {
		reqLogger.Warn("deactivate plan failed",
			slog.Int64("plan_id", planID),
			slog.String("error", err.Error()),
		)
		return h.handleError(c, err)
	}

	reqLogger.Info("plan deactivated successfully",
		slog.Int64("plan_id", plan.ID),
		slog.String("title", plan.Title),
	)

	resp := h.toPlanResponse(plan)
	return httpx.Success(c, fiber.StatusOK, resp)
}

// RestorePlan handles PATCH /api/v1/admin/plans/:id/restore
func (h *HTTPHandler) RestorePlan(c fiber.Ctx) error {
	// Get request-scoped logger
	reqLogger := logger.GetCtxLogger(c)

	// Add component and handler fields
	reqLogger = logger.WithComponent(reqLogger, "http-handler")
	reqLogger = logger.WithHandler(reqLogger, "RestorePlan")

	adminID, ok := c.Locals("user_id").(string)
	if !ok || adminID == "" {
		reqLogger.Warn("restore plan failed: missing or invalid user_id")
		return h.handleError(c, domain.ErrInvalidUserID)
	}
	reqLogger = logger.WithUserID(reqLogger, adminID)

	// Put enriched logger into context for downstream layers
	ctx := logger.WithContext(c.Context(), reqLogger)

	// Parse plan ID
	id, err := strconv.Atoi(c.Params("id"))
	if err != nil || id <= 0 {
		reqLogger.Warn("invalid plan ID", slog.String("id", c.Params("id")))
		return h.handleError(c, domain.ErrInvalidPlanID)
	}
	planID := int64(id)

	reqLogger.Info("restoring plan", slog.Int64("plan_id", planID))

	cmd := application.RestorePlanCommand{
		ID:        planID,
		UpdatedBy: adminID,
	}

	plan, err := h.restoreHandler.Handle(ctx, cmd)
	if err != nil {
		reqLogger.Warn("restore plan failed",
			slog.Int64("plan_id", planID),
			slog.String("error", err.Error()),
		)
		return h.handleError(c, err)
	}

	reqLogger.Info("plan restored successfully",
		slog.Int64("plan_id", plan.ID),
		slog.String("title", plan.Title),
	)

	resp := h.toPlanResponse(plan)
	return httpx.Success(c, fiber.StatusOK, resp)
}
