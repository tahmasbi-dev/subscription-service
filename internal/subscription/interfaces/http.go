package interfaces

import (
	"log/slog"
	"strconv"
	subCommands "subscription-service/internal/subscription/application/commands"
	subQueries "subscription-service/internal/subscription/application/queries"
	appError "subscription-service/pkg/errors"

	"github.com/gofiber/fiber/v3"

	"subscription-service/internal/subscription/domain"
	"subscription-service/pkg/httpx"
	"subscription-service/pkg/logger"
)

// HTTPHandler handles HTTP requests for Subscription operations.
type HTTPHandler struct {
	// User-facing handlers
	listPlansHandler       *subQueries.ListPlansHandler
	purchaseHandler        *subCommands.PurchaseSubscriptionHandler
	getStatusHandler       *subQueries.GetSubscriptionStatusHandler
	cancelAutoRenewHandler *subCommands.CancelAutoRenewHandler
	enableAutoRenewHandler *subCommands.EnableAutoRenewHandler
	renewHandler           *subCommands.RenewSubscriptionHandler
	// Admin handlers
	adminCreateHandler *subCommands.AdminCreateSubscriptionHandler
	adminGetHandler    *subQueries.AdminGetSubscriptionHandler
	adminListHandler   *subQueries.AdminListSubscriptionsHandler
	adminUpdateHandler *subCommands.AdminUpdateSubscriptionHandler
	adminCancelHandler *subCommands.AdminCancelSubscriptionHandler
	adminExtendHandler *subCommands.AdminExtendSubscriptionHandler
}

// NewHTTPHandler creates a new Subscription HTTP handler.
func NewHTTPHandler(
	listPlansHandler *subQueries.ListPlansHandler,
	purchaseHandler *subCommands.PurchaseSubscriptionHandler,
	getStatusHandler *subQueries.GetSubscriptionStatusHandler,
	cancelAutoRenewHandler *subCommands.CancelAutoRenewHandler,
	enableAutoRenewHandler *subCommands.EnableAutoRenewHandler,
	renewHandler *subCommands.RenewSubscriptionHandler,
	adminCreateHandler *subCommands.AdminCreateSubscriptionHandler,
	adminGetHandler *subQueries.AdminGetSubscriptionHandler,
	adminListHandler *subQueries.AdminListSubscriptionsHandler,
	adminUpdateHandler *subCommands.AdminUpdateSubscriptionHandler,
	adminCancelHandler *subCommands.AdminCancelSubscriptionHandler,
	adminExtendHandler *subCommands.AdminExtendSubscriptionHandler,
) *HTTPHandler {
	return &HTTPHandler{
		listPlansHandler:       listPlansHandler,
		purchaseHandler:        purchaseHandler,
		getStatusHandler:       getStatusHandler,
		cancelAutoRenewHandler: cancelAutoRenewHandler,
		enableAutoRenewHandler: enableAutoRenewHandler,
		renewHandler:           renewHandler,
		adminCreateHandler:     adminCreateHandler,
		adminGetHandler:        adminGetHandler,
		adminListHandler:       adminListHandler,
		adminUpdateHandler:     adminUpdateHandler,
		adminCancelHandler:     adminCancelHandler,
		adminExtendHandler:     adminExtendHandler,
	}
}

// ListPlans godoc
// @Summary      List available plans for user
// @Description  Returns plans that match the user's roles.
// @Tags         Subscription (User)
// @Accept       json
// @Produce      json
// @Success      200 {object} httpx.StandardResponse{data=[]application.PlanListItemResponse}
// @Failure      401 {object} httpx.ErrorResponse
// @Router       /subscriptions/plans [get]
func (h *HTTPHandler) ListPlans(c fiber.Ctx) error {
	reqLogger := logger.GetCtxLogger(c)

	if userID, ok := c.Locals("user_id").(string); ok && userID != "" {
		reqLogger = logger.WithUserID(reqLogger, userID)
	}

	reqLogger = logger.WithComponent(reqLogger, "http-handler")
	reqLogger = logger.WithHandler(reqLogger, "Subscriptions-ListPlans")

	ctx := logger.WithContext(c.Context(), reqLogger)

	roles, ok := c.Locals("user_roles").([]string)
	if !ok || len(roles) == 0 {
		reqLogger.Warn("listing plans failed: missing or invalid user_roles")
		return h.handleError(c, domain.ErrUnthorized)
	}
	reqLogger.Info("listing plans",
		slog.Any("roles", roles),
	)

	cmd := subQueries.ListPlansQuery{Role: roles}

	plans, err := h.listPlansHandler.Handle(ctx, cmd)
	if err != nil {
		reqLogger.Warn("subscriptions - list plans failed",
			slog.String("error", err.Error()),
			slog.Any("roles", roles),
		)
		return h.handleError(c, err)
	}

	reqLogger.Info("subscriptions - plans listed successfully",
		slog.Int("count", len(plans)),
		slog.Any("roles", roles),
	)

	return httpx.Success(c, fiber.StatusOK, plans)
}

// Purchase godoc
// @Summary      Purchase a subscription
// @Description  Initiates a payment for a new subscription.
// @Tags         Subscription (User)
// @Accept       json
// @Produce      json
// @Param        request body PurchaseRequest true "Purchase details"
// @Success      201 {object} httpx.StandardResponse{data=application.PurchaseResponse}
// @Failure      400 {object} httpx.ErrorResponse
// @Failure      409 {object} httpx.ErrorResponse
// @Router       /subscriptions/purchase [post]
func (h *HTTPHandler) Purchase(c fiber.Ctx) error {
	userID, ok := c.Locals("user_id").(string)
	if !ok || userID == "" {
		return h.handleError(c, domain.ErrUnthorized)
	}

	var req PurchaseRequest
	if err := c.Bind().JSON(&req); err != nil {
		return httpx.Error(c, fiber.StatusBadRequest, "INVALID_REQUEST_BODY", "ساختار بدنه نامعتبر است.")
	}

	cmd := subCommands.PurchaseSubscriptionCommand{
		UserID:    userID,
		PlanID:    req.PlanID,
		AutoRenew: req.AutoRenew,
	}

	resp, err := h.purchaseHandler.Handle(c.Context(), cmd)
	if err != nil {
		return h.handleError(c, err)
	}

	return httpx.Success(c, fiber.StatusCreated, resp)
}

// GetStatus godoc
// @Summary      Get current subscription status
// @Description  Returns the user's current subscription details, including expiry and auto‑renew status.
// @Tags         Subscription (User)
// @Accept       json
// @Produce      json
// @Success      200 {object} httpx.StandardResponse{data=application.SubscriptionStatusResponse}
// @Failure      401 {object} httpx.ErrorResponse
// @Router       /subscriptions/status [get]
func (h *HTTPHandler) GetStatus(c fiber.Ctx) error {
	reqLogger := logger.GetCtxLogger(c)
	reqLogger = logger.WithComponent(reqLogger, "http-handler")
	reqLogger = logger.WithHandler(reqLogger, "GetSubscriptionStatus")

	userID, ok := c.Locals("user_id").(string)
	if !ok || userID == "" {
		reqLogger.Warn("missing user_id")
		return h.handleError(c, domain.ErrUnthorized)
	}
	reqLogger = logger.WithUserID(reqLogger, userID)

	ctx := logger.WithContext(c.Context(), reqLogger)

	cmd := subQueries.GetUserSubscriptionStatusQuery{
		UserID: userID,
	}

	view, err := h.getStatusHandler.Handle(ctx, cmd)
	if err != nil {
		reqLogger.Error("failed to get status", slog.String("error", err.Error()))
		return h.handleError(c, err)
	}

	return httpx.Success(c, fiber.StatusOK, view)
}

// CancelAutoRenew godoc
// @Summary      Cancel auto-renewal
// @Description  Disables automatic renewal for the user's active subscription.
// @Tags         Subscription (User)
// @Accept       json
// @Produce      json
// @Param        request body CancelAutoRenewRequest false "Empty body (optional)"
// @Success      200 {object} httpx.StandardResponse{data=application.AdminSubscriptionResponse}
// @Failure      400 {object} httpx.ErrorResponse
// @Failure      404 {object} httpx.ErrorResponse
// @Router       /subscriptions/auto-renew/cancel [post]
func (h *HTTPHandler) CancelAutoRenew(c fiber.Ctx) error {
	reqLogger := logger.GetCtxLogger(c)
	reqLogger = logger.WithComponent(reqLogger, "http-handler")
	reqLogger = logger.WithHandler(reqLogger, "CancelAutoRenew")

	userID, ok := c.Locals("user_id").(string)
	if !ok || userID == "" {
		reqLogger.Warn("missing user_id")
		return h.handleError(c, domain.ErrUnthorized)
	}
	reqLogger = logger.WithUserID(reqLogger, userID)

	ctx := logger.WithContext(c.Context(), reqLogger)

	// Optionally parse body if needed, but we'll just use empty
	var req CancelAutoRenewRequest
	if err := c.Bind().JSON(&req); err != nil && err != fiber.ErrUnprocessableEntity {
		// If body present but invalid, we can ignore or handle; but we don't require body.
		// We'll just ignore if there's an error (since no required fields).
	}

	cmd := subCommands.CancelAutoRenewCommand{
		UserID: userID,
	}

	sub, err := h.cancelAutoRenewHandler.Handle(ctx, cmd)
	if err != nil {
		reqLogger.Warn("cancel auto-renew failed", slog.String("error", err.Error()))
		return h.handleError(c, err)
	}

	return httpx.Success(c, fiber.StatusOK, sub)
}

// EnableAutoRenew godoc
// @Summary      Enable auto-renewal
// @Description  Activates automatic renewal for the user's active subscription.
// @Tags         Subscription (User)
// @Accept       json
// @Produce      json
// @Param        request body EnableAutoRenewRequest true "Enable request"
// @Success      200 {object} httpx.StandardResponse{data=application.AdminSubscriptionResponse}
// @Failure      400 {object} httpx.ErrorResponse
// @Failure      404 {object} httpx.ErrorResponse
// @Router       /subscriptions/auto-renew/enable [post]
func (h *HTTPHandler) EnableAutoRenew(c fiber.Ctx) error {
	reqLogger := logger.GetCtxLogger(c)
	reqLogger = logger.WithComponent(reqLogger, "http-handler")
	reqLogger = logger.WithHandler(reqLogger, "EnableAutoRenew")

	userID, ok := c.Locals("user_id").(string)
	if !ok || userID == "" {
		reqLogger.Warn("missing user_id")
		return h.handleError(c, domain.ErrUnthorized)
	}
	reqLogger = logger.WithUserID(reqLogger, userID)

	ctx := logger.WithContext(c.Context(), reqLogger)

	var req EnableAutoRenewRequest
	if err := c.Bind().JSON(&req); err != nil {
		reqLogger.Warn("invalid request body", slog.String("error", err.Error()))
		return httpx.Error(c, fiber.StatusBadRequest, appError.ErrInvalidRequestBody, "ساختار درخواست نامعتبر است.")
	}

	// Note: The request contains 'Enabled' field, but the handler always enables.
	// We could ignore it, or we could use it to decide enable/disable, but we have separate endpoints.
	// We'll just pass the command.

	cmd := subCommands.EnableAutoRenewCommand{
		UserID: userID,
	}

	sub, err := h.enableAutoRenewHandler.Handle(ctx, cmd)
	if err != nil {
		reqLogger.Warn("enable auto-renew failed", slog.String("error", err.Error()))
		return h.handleError(c, err)
	}

	return httpx.Success(c, fiber.StatusOK, sub)
}

// Renew godoc
// @Summary      Manually renew a subscription
// @Description  Initiates a renewal payment. Discount applied if within 7‑day window.
// @Tags         Subscription (User)
// @Accept       json
// @Produce      json
// @Param        request body RenewRequest true "Renewal details (plan_id optional)"
// @Success      200 {object} httpx.StandardResponse{data=application.PurchaseResponse}
// @Failure      400 {object} httpx.ErrorResponse
// @Failure      404 {object} httpx.ErrorResponse
// @Router       /subscriptions/renew [post]
func (h *HTTPHandler) Renew(c fiber.Ctx) error {
	reqLogger := logger.GetCtxLogger(c)
	reqLogger = logger.WithComponent(reqLogger, "http-handler")
	reqLogger = logger.WithHandler(reqLogger, "RenewSubscription")

	userID, ok := c.Locals("user_id").(string)
	if !ok || userID == "" {
		reqLogger.Warn("missing user_id")
		return h.handleError(c, domain.ErrUnthorized)
	}
	reqLogger = logger.WithUserID(reqLogger, userID)

	ctx := logger.WithContext(c.Context(), reqLogger)

	var req RenewRequest
	if err := c.Bind().JSON(&req); err != nil {
		reqLogger.Warn("invalid request body", slog.String("error", err.Error()))
		return httpx.Error(c, fiber.StatusBadRequest, appError.ErrInvalidRequestBody, "ساختار درخواست نامعتبر است.")
	}

	cmd := subCommands.RenewSubscriptionCommand{
		UserID: userID,
		PlanID: req.PlanID,
	}

	resp, err := h.renewHandler.Handle(ctx, cmd)
	if err != nil {
		reqLogger.Warn("renew failed", slog.String("error", err.Error()))
		return h.handleError(c, err)
	}

	return httpx.Success(c, fiber.StatusOK, resp)
}

// CreateSubscription godoc
// @Summary      Create subscription for a user (admin)
// @Description  Admin creates a subscription with custom start/end dates, discount, and payment amount.
// @Tags         Subscription Admin
// @Accept       json
// @Produce      json
// @Param        request body AdminCreateSubscriptionRequest true "Subscription details"
// @Success      201 {object} httpx.StandardResponse{data=application.AdminCreateSubscriptionResponse}
// @Failure      400 {object} httpx.ErrorResponse
// @Failure      403 {object} httpx.ErrorResponse
// @Router       /admin/subscriptions [post]
func (h *HTTPHandler) CreateSubscription(c fiber.Ctx) error {
	reqLogger := logger.GetCtxLogger(c)

	reqLogger = logger.WithComponent(reqLogger, "http-handler")
	reqLogger = logger.WithHandler(reqLogger, "AdminCreateSubscription")

	adminID, ok := c.Locals("user_id").(string)
	if !ok || adminID == "" {
		reqLogger.Warn("create subscription failed: missing admin user_id")
		return h.handleError(c, domain.ErrInvalidUserID)
	}
	reqLogger = logger.WithUserID(reqLogger, adminID)

	ctx := logger.WithContext(c.Context(), reqLogger)

	var req AdminCreateSubscriptionRequest
	if err := c.Bind().JSON(&req); err != nil {
		reqLogger.Warn("invalid request body", slog.String("error", err.Error()))
		return httpx.Error(c, fiber.StatusBadRequest, appError.ErrInvalidRequestBody, "ساختار درخواست نامعتبر است.")
	}

	// Basic validation (domain will do more)
	if req.UserID == "" || req.PlanID <= 0 {
		return h.handleError(c, domain.ErrInvalidInput)
	}
	if req.DiscountApplied < 0 || req.DiscountApplied > 100 {
		return h.handleError(c, domain.ErrInvalidInput)
	}

	cmd := subCommands.AdminCreateSubscriptionCommand{
		AdminID:         adminID,
		UserID:          req.UserID,
		PlanID:          req.PlanID,
		AutoRenew:       req.AutoRenew,
		PaymentAmount:   req.PaymentAmount,
		DiscountApplied: req.DiscountApplied,
	}
	if req.StartDate != nil {
		cmd.StartDate = *req.StartDate
	}
	if req.EndDate != nil {
		cmd.EndDate = *req.EndDate
	}

	sub, err := h.adminCreateHandler.Handle(ctx, cmd)
	if err != nil {
		reqLogger.Warn("admin create failed", slog.String("error", err.Error()))
		return h.handleError(c, err)
	}

	return httpx.Success(c, fiber.StatusCreated, sub)
}

// GetSubscription godoc
// @Summary      Get subscription by ID (admin)
// @Description  Retrieves a subscription by its UUID.
// @Tags         Subscription Admin
// @Accept       json
// @Produce      json
// @Param        id path string true "Subscription UUID"
// @Success      200 {object} httpx.StandardResponse{data=application.AdminSubscriptionResponse}
// @Failure      400 {object} httpx.ErrorResponse
// @Failure      404 {object} httpx.ErrorResponse
// @Router       /admin/subscriptions/{id} [get]
func (h *HTTPHandler) GetSubscription(c fiber.Ctx) error {
	reqLogger := logger.GetCtxLogger(c)
	reqLogger = logger.WithComponent(reqLogger, "http-handler")
	reqLogger = logger.WithHandler(reqLogger, "AdminGetSubscription")

	adminID, ok := c.Locals("user_id").(string)
	if !ok || adminID == "" {
		reqLogger.Warn("get subscription failed: missing admin user_id")
		return h.handleError(c, domain.ErrInvalidUserID)
	}
	reqLogger = logger.WithUserID(reqLogger, adminID)

	ctx := logger.WithContext(c.Context(), reqLogger)

	subID := c.Params("id")
	if subID == "" {
		return h.handleError(c, domain.ErrInvalidSubscriptionID)
	}

	cmd := subQueries.GetSubscriptionByIDQuery{
		SubscriptionID: subID,
	}

	sub, err := h.adminGetHandler.Handle(ctx, cmd)
	if err != nil {
		reqLogger.Warn("admin get subscription failed", slog.String("error", err.Error()))
		return h.handleError(c, err)
	}

	return httpx.Success(c, fiber.StatusOK, sub)
}

// ListSubscriptions godoc
// @Summary      List subscriptions with filters (admin)
// @Description  Returns a paginated list of subscriptions, optionally filtered by user, status, or plan.
// @Tags         Subscription Admin
// @Accept       json
// @Produce      json
// @Param        user_id query string false "Filter by user ID"
// @Param        status query string false "Filter by status" Enums(active, expired, cancelled, pending)
// @Param        plan_id query int false "Filter by plan ID"
// @Param        page query int false "Page number" default(1)
// @Param        limit query int false "Page size" default(20) max(100)
// @Success      200 {object} httpx.StandardResponse{data=application.AdminListSubscriptionsResponse}
// @Failure      400 {object} httpx.ErrorResponse
// @Failure      403 {object} httpx.ErrorResponse
// @Router       /admin/subscriptions [get]
func (h *HTTPHandler) ListSubscriptions(c fiber.Ctx) error {
	reqLogger := logger.GetCtxLogger(c)
	reqLogger = logger.WithComponent(reqLogger, "http-handler")
	reqLogger = logger.WithHandler(reqLogger, "AdminListSubscriptions")

	adminID, ok := c.Locals("user_id").(string)
	if !ok || adminID == "" {
		reqLogger.Warn("list subscriptions failed: missing admin user_id")
		return h.handleError(c, domain.ErrInvalidUserID)
	}
	reqLogger = logger.WithUserID(reqLogger, adminID)

	ctx := logger.WithContext(c.Context(), reqLogger)

	// Parse query parameters.
	userID := c.Query("user_id")
	status := c.Query("status")
	planIDStr := c.Query("plan_id")
	pageStr := c.Query("page", "1")
	limitStr := c.Query("limit", "20")

	page, err := strconv.Atoi(pageStr)
	if err != nil || page < 1 {
		page = 1
	}
	limit, err := strconv.Atoi(limitStr)
	if err != nil || limit < 1 || limit > 100 {
		limit = 20
	}

	var planID int64
	if planIDStr != "" {
		planID, err = strconv.ParseInt(planIDStr, 10, 64)
		if err != nil {
			planID = 0
		}
	}

	cmd := subQueries.AdminListSubscriptionsQuery{
		UserID: userID,
		Status: status,
		PlanID: planID,
		Page:   page,
		Limit:  limit,
	}

	subs, err := h.adminListHandler.Handle(ctx, cmd)
	if err != nil {
		reqLogger.Warn("admin list subscriptions failed", slog.String("error", err.Error()))
		return h.handleError(c, err)
	}

	return httpx.Success(c, fiber.StatusOK, subs)
}

// UpdateSubscription godoc
// @Summary      Update subscription (admin)
// @Description  Updates one or more fields of a subscription.
// @Tags         Subscription Admin
// @Accept       json
// @Produce      json
// @Param        id path string true "Subscription UUID"
// @Param        request body AdminUpdateSubscriptionRequest true "Fields to update"
// @Success      200 {object} httpx.StandardResponse{data=application.AdminSubscriptionResponse}
// @Failure      400 {object} httpx.ErrorResponse
// @Failure      404 {object} httpx.ErrorResponse
// @Router       /admin/subscriptions/{id} [put]
func (h *HTTPHandler) UpdateSubscription(c fiber.Ctx) error {
	reqLogger := logger.GetCtxLogger(c)
	reqLogger = logger.WithComponent(reqLogger, "http-handler")
	reqLogger = logger.WithHandler(reqLogger, "AdminUpdateSubscription")

	adminID, ok := c.Locals("user_id").(string)
	if !ok || adminID == "" {
		reqLogger.Warn("update subscription failed: missing admin user_id")
		return h.handleError(c, domain.ErrInvalidUserID)
	}
	reqLogger = logger.WithUserID(reqLogger, adminID)

	ctx := logger.WithContext(c.Context(), reqLogger)

	subID := c.Params("id")
	if subID == "" {
		return h.handleError(c, domain.ErrInvalidSubscriptionID)
	}

	var req AdminUpdateSubscriptionRequest
	if err := c.Bind().JSON(&req); err != nil {
		reqLogger.Warn("invalid request body", slog.String("error", err.Error()))
		return httpx.Error(c, fiber.StatusBadRequest, "INVALID_REQUEST_BODY", "invalid request body")
	}

	// Build command with only fields that were sent.
	cmd := subCommands.AdminUpdateSubscriptionCommand{
		AdminID:        adminID,
		SubscriptionID: subID,
	}

	if req.PlanID != nil {
		cmd.PlanID = req.PlanID
	}
	if req.StartDate != nil {
		cmd.StartDate = req.StartDate
	}
	if req.EndDate != nil {
		cmd.EndDate = req.EndDate
	}
	if req.PaymentAmount != nil {
		cmd.PaymentAmount = req.PaymentAmount
	}
	if req.DiscountApplied != nil {
		cmd.DiscountApplied = req.DiscountApplied
	}
	if req.AutoRenew != nil {
		cmd.AutoRenew = req.AutoRenew
	}

	sub, err := h.adminUpdateHandler.Handle(ctx, cmd)
	if err != nil {
		reqLogger.Warn("admin update subscription failed", slog.String("error", err.Error()))
		return h.handleError(c, err)
	}

	return httpx.Success(c, fiber.StatusOK, sub)
}

// CancelSubscription godoc
// @Summary      Cancel subscription (admin)
// @Description  Manually cancels an active subscription.
// @Tags         Subscription Admin
// @Accept       json
// @Produce      json
// @Param        id path string true "Subscription UUID"
// @Success      200 {object} httpx.StandardResponse{data=application.AdminSubscriptionResponse}
// @Failure      400 {object} httpx.ErrorResponse
// @Failure      404 {object} httpx.ErrorResponse
// @Router       /admin/subscriptions/{id}/cancel [patch]
func (h *HTTPHandler) CancelSubscription(c fiber.Ctx) error {
	reqLogger := logger.GetCtxLogger(c)
	reqLogger = logger.WithComponent(reqLogger, "http-handler")
	reqLogger = logger.WithHandler(reqLogger, "AdminCancelSubscription")

	adminID, ok := c.Locals("user_id").(string)
	if !ok || adminID == "" {
		reqLogger.Warn("cancel subscription failed: missing admin user_id")
		return h.handleError(c, domain.ErrInvalidUserID)
	}
	reqLogger = logger.WithUserID(reqLogger, adminID)

	ctx := logger.WithContext(c.Context(), reqLogger)

	subID := c.Params("id")
	if subID == "" {
		return h.handleError(c, domain.ErrInvalidSubscriptionID)
	}

	cmd := subCommands.AdminCancelSubscriptionCommand{
		AdminID:        adminID,
		SubscriptionID: subID,
	}

	sub, err := h.adminCancelHandler.Handle(ctx, cmd)
	if err != nil {
		reqLogger.Warn("admin cancel subscription failed", slog.String("error", err.Error()))
		return h.handleError(c, err)
	}

	return httpx.Success(c, fiber.StatusOK, sub)
}

// ExtendSubscription godoc
// @Summary      Extend subscription by days (admin)
// @Description  Adds a number of days to the subscription's end date.
// @Tags         Subscription Admin
// @Accept       json
// @Produce      json
// @Param        id path string true "Subscription UUID"
// @Param        request body AdminExtendSubscriptionRequest true "Number of days to extend"
// @Success      200 {object} httpx.StandardResponse{data=application.AdminSubscriptionResponse}
// @Failure      400 {object} httpx.ErrorResponse
// @Failure      404 {object} httpx.ErrorResponse
// @Router       /admin/subscriptions/{id}/extend [patch]
func (h *HTTPHandler) ExtendSubscription(c fiber.Ctx) error {
	reqLogger := logger.GetCtxLogger(c)
	reqLogger = logger.WithComponent(reqLogger, "http-handler")
	reqLogger = logger.WithHandler(reqLogger, "AdminExtendSubscription")

	adminID, ok := c.Locals("user_id").(string)
	if !ok || adminID == "" {
		reqLogger.Warn("extend subscription failed: missing admin user_id")
		return h.handleError(c, domain.ErrInvalidUserID)
	}
	reqLogger = logger.WithUserID(reqLogger, adminID)

	ctx := logger.WithContext(c.Context(), reqLogger)

	subID := c.Params("id")
	if subID == "" {
		return h.handleError(c, domain.ErrInvalidSubscriptionID)
	}

	var req AdminExtendSubscriptionRequest
	if err := c.Bind().JSON(&req); err != nil {
		reqLogger.Warn("invalid request body", slog.String("error", err.Error()))
		return httpx.Error(c, fiber.StatusBadRequest, "INVALID_REQUEST_BODY", "invalid request body")
	}

	if req.Days <= 0 {
		return h.handleError(c, domain.ErrInvalidInput)
	}

	cmd := subCommands.AdminExtendSubscriptionCommand{
		AdminID:        adminID,
		SubscriptionID: subID,
		Days:           req.Days,
	}

	sub, err := h.adminExtendHandler.Handle(ctx, cmd)
	if err != nil {
		reqLogger.Warn("admin extend subscription failed", slog.String("error", err.Error()))
		return h.handleError(c, err)
	}

	return httpx.Success(c, fiber.StatusOK, sub)
}
