package interfaces

import (
	"log/slog"
	"strconv"
	planCommands "subscription-service/internal/plan/application/commands"
	planQueries "subscription-service/internal/plan/application/queries"
	appError "subscription-service/pkg/errors"
	"subscription-service/pkg/httpx"
	"subscription-service/pkg/logger"

	"github.com/gofiber/fiber/v3"

	"subscription-service/internal/plan/domain"
)

// HTTPHandler handles HTTP requests for Plan operations using Fiber.
type HTTPHandler struct {
	createHandler     *planCommands.CreatePlanHandler
	updateHandler     *planCommands.UpdatePlanHandler
	deactivateHandler *planCommands.DeactivatePlanHandler
	getHandler        *planQueries.GetPlanHandler
	listHandler       *planQueries.ListPlansHandler
	getByTitleHandler *planQueries.GetPlanByTitleHandler
	restoreHandler    *planCommands.RestorePlanHandler
	logger            *slog.Logger
}

// NewHTTPHandler creates a new Plan HTTP handler.
func NewHTTPHandler(
	createHandler *planCommands.CreatePlanHandler,
	deactivateHandler *planCommands.DeactivatePlanHandler,
	getHandler *planQueries.GetPlanHandler,
	listHandler *planQueries.ListPlansHandler,
	getByTitleHandler *planQueries.GetPlanByTitleHandler,
	updateHandler *planCommands.UpdatePlanHandler,
	restoreHandler *planCommands.RestorePlanHandler,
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

// CreatePlan godoc
// @Summary      Create a new membership plan
// @Description  Admin creates a new plan with price, roles, and renewal discount.
// @Tags         Plan Management
// @Accept       json
// @Produce      json
// @Param        request body CreatePlanRequest true "Plan details"
// @Success      200 {object} httpx.StandardResponse{data=application.PlanResponse}
// @Failure      400 {object} httpx.ErrorResponse
// @Failure      401 {object} httpx.ErrorResponse
// @Failure      403 {object} httpx.ErrorResponse
// @Router       /admin/plans [post]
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

	cmd := planCommands.CreatePlanCommand{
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

	return httpx.Success(c, fiber.StatusOK, plan)
}

// ListPlans godoc
// @Summary      List plans
// @Description  Retrieves all plans (admin) or filters by role (user).
// @Tags         Plan Management
// @Accept       json
// @Produce      json
// @Param        role query string false "Filter by role (customer, seller_real, seller_legal)"
// @Success      200 {object} httpx.StandardResponse{data=[]application.PlanResponse}
// @Failure      400 {object} httpx.ErrorResponse
// @Failure      401 {object} httpx.ErrorResponse
// @Router       /admin/plans [get]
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
	var cmd planQueries.ListPlansQuery
	if role != "" {
		cmd = planQueries.ListPlansQuery{Role: []string{role}}
	} else {
		cmd = planQueries.ListPlansQuery{Role: []string{}}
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

	return httpx.Success(c, fiber.StatusOK, plans)
}

// GetPlan godoc
// @Summary      Get a plan by ID
// @Tags         Plan Management
// @Accept       json
// @Produce      json
// @Param        id path int true "Plan ID"
// @Success      200 {object} httpx.StandardResponse{data=application.PlanResponse}
// @Failure      400 {object} httpx.ErrorResponse
// @Failure      404 {object} httpx.ErrorResponse
// @Router       /admin/plans/{id} [get]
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

	cmd := planQueries.GetPlanQuery{ID: planID}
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

	return httpx.Success(c, fiber.StatusOK, plan)
}

// GetPlanByTitle godoc
// @Summary      Get a plan by title
// @Tags         Plan Management
// @Accept       json
// @Produce      json
// @Param        title query string true "Plan title"
// @Success      200 {object} httpx.StandardResponse{data=application.PlanResponse}
// @Failure      400 {object} httpx.ErrorResponse
// @Failure      404 {object} httpx.ErrorResponse
// @Router       /admin/plans/by-title [get]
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

	cmd := planQueries.GetPlanByTitleQuery{Title: title}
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

	return httpx.Success(c, fiber.StatusOK, plan)
}

// UpdatePlan godoc
// @Summary      Update an existing plan
// @Tags         Plan Management
// @Accept       json
// @Produce      json
// @Param        id path int true "Plan ID"
// @Param        request body UpdatePlanRequest true "Updated plan data"
// @Success      200 {object} httpx.StandardResponse{data=application.PlanResponse}
// @Failure      400 {object} httpx.ErrorResponse
// @Failure      404 {object} httpx.ErrorResponse
// @Router       /admin/plans/{id} [put]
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

	cmd := planCommands.UpdatePlanCommand{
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

	return httpx.Success(c, fiber.StatusOK, plan)
}

// DeactivatePlan godoc
// @Summary      Deactivate a plan (soft delete)
// @Tags         Plan Management
// @Accept       json
// @Produce      json
// @Param        id path int true "Plan ID"
// @Param        request body object false "Deactivation reason" example({"reason":"no longer needed"})
// @Success      200 {object} httpx.StandardResponse{data=application.PlanResponse}
// @Failure      400 {object} httpx.ErrorResponse
// @Failure      404 {object} httpx.ErrorResponse
// @Router       /admin/plans/{id}/deactivate [patch]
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

	cmd := planCommands.DeactivatePlanCommand{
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

	return httpx.Success(c, fiber.StatusOK, plan)
}

// RestorePlan godoc
// @Summary      Restore a deactivated plan
// @Tags         Plan Management
// @Accept       json
// @Produce      json
// @Param        id path int true "Plan ID"
// @Success      200 {object} httpx.StandardResponse{data=application.PlanResponse}
// @Failure      400 {object} httpx.ErrorResponse
// @Failure      404 {object} httpx.ErrorResponse
// @Router       /admin/plans/{id}/restore [patch]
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

	cmd := planCommands.RestorePlanCommand{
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

	return httpx.Success(c, fiber.StatusOK, plan)
}
