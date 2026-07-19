package interfaces

import (
	"log/slog"
	"strconv"
	appError "subscription-service/pkg/errors"

	"github.com/gofiber/fiber/v3"

	"subscription-service/internal/subscription/application"
	"subscription-service/internal/subscription/domain"
	"subscription-service/pkg/httpx"
	"subscription-service/pkg/logger"
)

// HTTPHandler handles HTTP requests for Subscription operations.
type HTTPHandler struct {
	// User-facing handlers
	listPlansHandler *application.ListPlansHandler

	// Admin handlers
	adminCreateHandler *application.AdminCreateSubscriptionHandler
	adminGetHandler    *application.AdminGetSubscriptionHandler
	adminListHandler   *application.AdminListSubscriptionsHandler
	adminUpdateHandler *application.AdminUpdateSubscriptionHandler
	adminCancelHandler *application.AdminCancelSubscriptionHandler
	adminExtendHandler *application.AdminExtendSubscriptionHandler
}

// NewHTTPHandler creates a new Subscription HTTP handler.
func NewHTTPHandler(
	listPlansHandler *application.ListPlansHandler,
	adminCreateHandler *application.AdminCreateSubscriptionHandler,
	adminGetHandler *application.AdminGetSubscriptionHandler,
	adminListHandler *application.AdminListSubscriptionsHandler,
	adminUpdateHandler *application.AdminUpdateSubscriptionHandler,
	adminCancelHandler *application.AdminCancelSubscriptionHandler,
	adminExtendHandler *application.AdminExtendSubscriptionHandler,
) *HTTPHandler {
	return &HTTPHandler{
		listPlansHandler:   listPlansHandler,
		adminCreateHandler: adminCreateHandler,
		adminGetHandler:    adminGetHandler,
		adminListHandler:   adminListHandler,
		adminUpdateHandler: adminUpdateHandler,
		adminCancelHandler: adminCancelHandler,
		adminExtendHandler: adminExtendHandler,
	}
}

// User‑facing endpoints

// ListPlans handles GET /api/v1/subscriptions/plans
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

	cmd := application.ListPlansCommand{Role: roles}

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

	resp := make([]PlanListItemResponse, len(plans))
	for i, p := range plans {
		resp[i] = h.toPlanResponse(p)
	}

	return httpx.Success(c, fiber.StatusOK, resp)
}

// CreateSubscription handles POST /api/v1/admin/subscriptions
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

	cmd := application.AdminCreateSubscriptionCommand{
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

	resp := AdminCreateSubscriptionResponse{
		ID:               sub.ID,
		UserID:           sub.UserID,
		PlanID:           sub.PlanID,
		Status:           sub.Status.String(),
		StartDate:        sub.StartDate,
		EndDate:          sub.EndDate,
		AutoRenewEnabled: sub.AutoRenewEnabled,
		PaymentAmount:    sub.PaymentAmount,
		DiscountApplied:  sub.DiscountApplied,
		CreatedAt:        sub.CreatedAt,
		UpdatedAt:        sub.UpdatedAt,
	}

	return httpx.Success(c, fiber.StatusCreated, resp)
}

// GetSubscription handles GET /api/v1/admin/subscriptions/:id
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

	cmd := application.AdminGetSubscriptionCommand{
		SubscriptionID: subID,
	}

	sub, plan, err := h.adminGetHandler.Handle(ctx, cmd)
	if err != nil {
		reqLogger.Warn("admin get subscription failed", slog.String("error", err.Error()))
		return h.handleError(c, err)
	}

	resp := h.toAdminSubscriptionResponse(sub)
	resp.PlanTitle = plan.Title
	return httpx.Success(c, fiber.StatusOK, resp)
}

// ListSubscriptions handles GET /api/v1/admin/subscriptions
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

	cmd := application.AdminListSubscriptionsCommand{
		UserID: userID,
		Status: status,
		PlanID: planID,
		Page:   page,
		Limit:  limit,
	}

	subs, total, err := h.adminListHandler.Handle(ctx, cmd)
	if err != nil {
		reqLogger.Warn("admin list subscriptions failed", slog.String("error", err.Error()))
		return h.handleError(c, err)
	}

	items := make([]AdminSubscriptionResponse, len(subs))
	for i, sub := range subs {
		items[i] = h.toAdminSubscriptionResponse(sub)
	}

	resp := AdminListSubscriptionsResponse{
		Items:      items,
		TotalCount: int(total),
		Page:       page,
		PageSize:   limit,
	}

	return httpx.Success(c, fiber.StatusOK, resp)
}

// UpdateSubscription handles PUT /api/v1/admin/subscriptions/:id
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
	cmd := application.AdminUpdateSubscriptionCommand{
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

	sub, plan, err := h.adminUpdateHandler.Handle(ctx, cmd)
	if err != nil {
		reqLogger.Warn("admin update subscription failed", slog.String("error", err.Error()))
		return h.handleError(c, err)
	}

	resp := h.toAdminSubscriptionResponse(sub)
	resp.PlanTitle = plan.Title
	return httpx.Success(c, fiber.StatusOK, resp)
}

// CancelSubscription handles PATCH /api/v1/admin/subscriptions/:id/cancel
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

	cmd := application.AdminCancelSubscriptionCommand{
		AdminID:        adminID,
		SubscriptionID: subID,
	}

	sub, err := h.adminCancelHandler.Handle(ctx, cmd)
	if err != nil {
		reqLogger.Warn("admin cancel subscription failed", slog.String("error", err.Error()))
		return h.handleError(c, err)
	}

	resp := h.toAdminSubscriptionResponse(sub)
	return httpx.Success(c, fiber.StatusOK, resp)
}

// ExtendSubscription handles PATCH /api/v1/admin/subscriptions/:id/extend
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

	cmd := application.AdminExtendSubscriptionCommand{
		AdminID:        adminID,
		SubscriptionID: subID,
		Days:           req.Days,
	}

	sub, err := h.adminExtendHandler.Handle(ctx, cmd)
	if err != nil {
		reqLogger.Warn("admin extend subscription failed", slog.String("error", err.Error()))
		return h.handleError(c, err)
	}

	resp := h.toAdminSubscriptionResponse(sub)
	return httpx.Success(c, fiber.StatusOK, resp)
}
