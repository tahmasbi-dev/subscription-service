package interfaces

import (
	"subscription-service/internal/subscription/application"

	"github.com/gofiber/fiber/v3"
)

// HTTPHandler handles HTTP requests for Subscription operations.
type HTTPHandler struct {
	//listPlansHandler       *application.ListPlansHandler
	//getStatusHandler       *application.GetSubscriptionStatusHandler
	//purchaseHandler        *application.PurchaseSubscriptionHandler
	renewHandler           *application.RenewSubscriptionHandler
	cancelAutoRenewHandler *application.CancelAutoRenewHandler
	enableAutoRenewHandler *application.EnableAutoRenewHandler
}

// NewHTTPHandler creates a new Subscription HTTP handler.
func NewHTTPHandler(
// listPlansHandler *application.ListPlansHandler,
// getStatusHandler *application.GetSubscriptionStatusHandler,
// purchaseHandler *application.PurchaseSubscriptionHandler,
// renewHandler *application.RenewSubscriptionHandler,
// cancelAutoRenewHandler *application.CancelAutoRenewHandler,
// enableAutoRenewHandler *application.EnableAutoRenewHandler,
) *HTTPHandler {
	return &HTTPHandler{
		//listPlansHandler:       listPlansHandler,
		//getStatusHandler:       getStatusHandler,
		//purchaseHandler:        purchaseHandler,
		//renewHandler:           renewHandler,
		//cancelAutoRenewHandler: cancelAutoRenewHandler,
		//enableAutoRenewHandler: enableAutoRenewHandler,
	}
}

// ------------------------------------------------------------------------
// Request/Response DTOs
// ------------------------------------------------------------------------

type PlanListItemResponse struct {
	ID               int64  `json:"id"`
	Title            string `json:"title"`
	Type             string `json:"type"`
	PriceAmount      int64  `json:"price_amount"`
	Currency         string `json:"currency"`
	RenewalDiscount  int    `json:"renewal_discount"`
	AutoRenewDefault bool   `json:"auto_renew_default"`
	Description      string `json:"description"`
}

type SubscriptionStatusResponse struct {
	ID               int64  `json:"id"`
	PlanID           int64  `json:"plan_id"`
	PlanTitle        string `json:"plan_title"`
	Status           string `json:"status"`
	StartDate        string `json:"start_date"`
	EndDate          string `json:"end_date"`
	DaysRemaining    int    `json:"days_remaining"`
	AutoRenewEnabled bool   `json:"auto_renew_enabled"`
	RenewalCount     int    `json:"renewal_count"`
	LastRenewalDate  string `json:"last_renewal_date"`
	PaymentAmount    int64  `json:"payment_amount"`
	DiscountApplied  int    `json:"discount_applied"`
	IsExpired        bool   `json:"is_expired"`
	IsActive         bool   `json:"is_active"`
}

type PurchaseRequest struct {
	PlanID    int64 `json:"plan_id" validate:"required"`
	AutoRenew bool  `json:"auto_renew"`
}

type PurchaseResponse struct {
	TransactionID string `json:"transaction_id"`
	RedirectURL   string `json:"redirect_url"`
}

type RenewRequest struct {
	PlanID int64 `json:"plan_id"` // optional, if empty, use current plan
}

type EnableAutoRenewRequest struct {
	Enabled bool `json:"enabled"`
}

// ------------------------------------------------------------------------
// Handlers
// ------------------------------------------------------------------------
//
// // ListPlans handles GET /subscriptions/plans
func (h *HTTPHandler) ListPlans(c fiber.Ctx) error {
	//	// Extract user roles from context (set by JWT middleware via API Gateway)
	//	roles, ok := r.Context().Value("user_roles").([]string)
	//	if !ok || len(roles) == 0 {
	//		// If no roles, maybe return empty list or error
	//		httpx.SuccessResponse(w, http.StatusOK, []PlanListItemResponse{})
	//		return
	//	}
	//
	//	plans, err := h.listPlansHandler.Handle(r.Context(), roles)
	//	if err != nil {
	//		h.handleError(w, err)
	//		return
	//	}
	//
	//	resp := make([]PlanListItemResponse, len(plans))
	//	for i, p := range plans {
	//		resp[i] = PlanListItemResponse{
	//			ID:               p.ID,
	//			Title:            p.Title,
	//			Type:             p.Type.String(),
	//			PriceAmount:      p.Price.Amount(),
	//			Currency:         p.Price.Currency(),
	//			RenewalDiscount:  p.RenewalDiscount.Int(),
	//			AutoRenewDefault: p.AutoRenewDefault,
	//			Description:      p.Description,
	//		}
	//	}
	//	httpx.SuccessResponse(w, http.StatusOK, resp)
	return nil
}

// // GetStatus handles GET /subscriptions/status
func (h *HTTPHandler) GetStatus(c fiber.Ctx) error {
	//	userID, ok := r.Context().Value("user_id").(string)
	//	if !ok || userID == "" {
	//		httpx.ErrorResponse(w, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized")
	//		return
	//	}
	//
	//	status, err := h.getStatusHandler.Handle(r.Context(), userID)
	//	if err != nil {
	//		h.handleError(w, err)
	//		return
	//	}
	//
	//	// If no subscription exists, return a 200 with a flag.
	//	if status == nil {
	//		httpx.SuccessResponse(w, http.StatusOK, map[string]interface{}{
	//			"has_subscription": false,
	//			"message":          "شما هنوز هیچ اشتراکی خریداری نکرده‌اید.",
	//		})
	//		return
	//	}
	//
	//	now := time.Now()
	//	daysRemaining := int(status.EndDate.Sub(now).Hours() / 24)
	//	if daysRemaining < 0 {
	//		daysRemaining = 0
	//	}
	//
	//	resp := SubscriptionStatusResponse{
	//		ID:               status.ID,
	//		PlanID:           status.PlanID,
	//		PlanTitle:        status.PlanTitle,
	//		Status:           status.Status.String(),
	//		StartDate:        status.StartDate.Format(time.RFC3339),
	//		EndDate:          status.EndDate.Format(time.RFC3339),
	//		DaysRemaining:    daysRemaining,
	//		AutoRenewEnabled: status.AutoRenewEnabled,
	//		RenewalCount:     status.RenewalCount,
	//		LastRenewalDate:  status.LastRenewalDate.Format(time.RFC3339),
	//		PaymentAmount:    status.PaymentAmount,
	//		DiscountApplied:  status.DiscountApplied,
	//		IsExpired:        status.Status == domain.StatusExpired,
	//		IsActive:         status.Status == domain.StatusActive,
	//	}
	//	httpx.SuccessResponse(w, http.StatusOK, resp)
	return nil
}

// // Purchase handles POST /subscriptions/purchase
func (h *HTTPHandler) Purchase(c fiber.Ctx) error {
	//	userID, ok := r.Context().Value("user_id").(string)
	//	if !ok || userID == "" {
	//		httpx.ErrorResponse(w, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized")
	//		return
	//	}
	//
	//	var req PurchaseRequest
	//	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
	//		httpx.ErrorResponse(w, http.StatusBadRequest, "INVALID_REQUEST_BODY", "invalid request body")
	//		return
	//	}
	//
	//	// Build command
	//	cmd := application.PurchaseCommand{
	//		UserID:    userID,
	//		PlanID:    req.PlanID,
	//		AutoRenew: req.AutoRenew,
	//	}
	//
	//	result, err := h.purchaseHandler.Handle(r.Context(), cmd)
	//	if err != nil {
	//		h.handleError(w, err)
	//		return
	//	}
	//
	//	resp := PurchaseResponse{
	//		TransactionID: result.TransactionID,
	//		RedirectURL:   result.RedirectURL,
	//	}
	//	httpx.SuccessResponse(w, http.StatusCreated, resp)
	return nil
}

// // Renew handles POST /subscriptions/renew
func (h *HTTPHandler) Renew(c fiber.Ctx) error {
	//	userID, ok := r.Context().Value("user_id").(string)
	//	if !ok || userID == "" {
	//		httpx.ErrorResponse(w, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized")
	//		return
	//	}
	//
	//	var req RenewRequest
	//	// Allow empty body (renew current plan)
	//	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && err.Error() != "EOF" {
	//		httpx.ErrorResponse(w, http.StatusBadRequest, "INVALID_REQUEST_BODY", "invalid request body")
	//		return
	//	}
	//
	//	cmd := application.RenewCommand{
	//		UserID: userID,
	//		PlanID: req.PlanID, // 0 means use current plan
	//	}
	//
	//	result, err := h.renewHandler.Handle(r.Context(), cmd)
	//	if err != nil {
	//		h.handleError(w, err)
	//		return
	//	}
	//
	//	resp := PurchaseResponse{
	//		TransactionID: result.TransactionID,
	//		RedirectURL:   result.RedirectURL,
	//	}
	//	httpx.SuccessResponse(w, http.StatusOK, resp)

	return nil
}

// // CancelAutoRenew handles POST /subscriptions/auto-renew/cancel
func (h *HTTPHandler) CancelAutoRenew(c fiber.Ctx) error {
	//	userID, ok := r.Context().Value("user_id").(string)
	//	if !ok || userID == "" {
	//		httpx.ErrorResponse(w, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized")
	//		return
	//	}
	//
	//	err := h.cancelAutoRenewHandler.Handle(r.Context(), userID)
	//	if err != nil {
	//		h.handleError(w, err)
	//		return
	//	}
	//
	//	httpx.SuccessResponse(w, http.StatusOK, map[string]string{
	//		"status":  "auto_renew_cancelled",
	//		"message": "تمدید خودکار با موفقیت لغو شد",
	//	})

	return nil
}

// // EnableAutoRenew handles POST /subscriptions/auto-renew/enable
func (h *HTTPHandler) EnableAutoRenew(c fiber.Ctx) error {
	//	userID, ok := r.Context().Value("user_id").(string)
	//	if !ok || userID == "" {
	//		httpx.ErrorResponse(w, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized")
	//		return
	//	}
	//
	//	var req EnableAutoRenewRequest
	//	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
	//		httpx.ErrorResponse(w, http.StatusBadRequest, "INVALID_REQUEST_BODY", "invalid request body")
	//		return
	//	}
	//
	//	if req.Enabled {
	//		err := h.enableAutoRenewHandler.Handle(r.Context(), userID)
	//		if err != nil {
	//			h.handleError(w, err)
	//			return
	//		}
	//		httpx.SuccessResponse(w, http.StatusOK, map[string]string{
	//			"status":  "auto_renew_enabled",
	//			"message": "تمدید خودکار با موفقیت فعال شد",
	//		})
	//	} else {
	//		// Redirect to cancel endpoint logic or call same
	//		err := h.cancelAutoRenewHandler.Handle(r.Context(), userID)
	//		if err != nil {
	//			h.handleError(w, err)
	//			return
	//		}
	//		httpx.SuccessResponse(w, http.StatusOK, map[string]string{
	//			"status":  "auto_renew_disabled",
	//			"message": "تمدید خودکار با موفقیت غیرفعال شد",
	//		})
	//	}
	return nil
}

//
//// ------------------------------------------------------------------------
//// Helpers
//// ------------------------------------------------------------------------
//
//// handleError maps domain errors to HTTP status and JSON error response.
//// Returns an error that Fiber can handle (by returning it from the handler).
//func (h *HTTPHandler) handleError(c fiber.Ctx, err error) error {
//	// Default fallback
//	status := fiber.StatusInternalServerError
//	code := appError.ErrInternalServerError
//	message := "خطای سیستمی رخ داده است. لطفاً شکیبایی کنید"
//
//	switch {
//	// Plan domain errors
//	case errors.Is(err, domain.ErrPlanTitleEmpty):
//		status = fiber.StatusBadRequest
//		code = appError.ErrPlanTitleEmpty
//		message = "لطفاً عنوان پکیج را وارد کنید"
//	case errors.Is(err, domain.ErrPlanTitleTooShort):
//		status = fiber.StatusBadRequest
//		code = appError.ErrPlanTitleTooShort
//		message = "عنوان پکیج باید حداقل ۳ کاراکتر باشد"
//	case errors.Is(err, domain.ErrPlanTitleTooLong):
//		status = fiber.StatusBadRequest
//		code = appError.ErrPlanTitleTooLong
//		message = "عنوان پکیج نمی‌تواند بیشتر از ۱۰۰ کاراکتر باشد"
//	case errors.Is(err, domain.ErrDuplicatePlanTitle):
//		status = fiber.StatusConflict
//		code = appError.ErrDuplicatePlanTitle
//		message = "این عنوان قبلاً برای پکیج دیگری استفاده شده است"
//	case errors.Is(err, domain.ErrPlanTypeNotSelected):
//		status = fiber.StatusBadRequest
//		code = appError.ErrPlanTypeNotSelected
//		message = "لطفاً نوع پکیج را انتخاب کنید"
//	case errors.Is(err, domain.ErrInvalidPrice):
//		status = fiber.StatusBadRequest
//		code = appError.ErrInvalidPrice
//		message = "قیمت باید بیشتر از صفر باشد"
//	case errors.Is(err, domain.ErrNoRoleSelected):
//		status = fiber.StatusBadRequest
//		code = appError.ErrNoRoleSelected
//		message = "لطفاً حداقل یک نقش را انتخاب کنید"
//	case errors.Is(err, domain.ErrInvalidRole):
//		status = fiber.StatusBadRequest
//		code = appError.ErrInvalidRole
//		message = "نقش انتخاب شده معتبر نیست"
//	case errors.Is(err, domain.ErrInvalidDiscountPercent):
//		status = fiber.StatusBadRequest
//		code = appError.ErrInvalidDiscountPercent
//		message = "درصد تخفیف باید بین ۰ تا ۱۰۰ باشد"
//	case errors.Is(err, domain.ErrPlanNotFound):
//		status = fiber.StatusNotFound
//		code = appError.ErrPlanNotFound
//		message = "پکیج مورد نظر یافت نشد"
//	case errors.Is(err, domain.ErrPlanAlreadyDeactivated):
//		status = fiber.StatusConflict
//		code = appError.ErrPlanAlreadyDeactivated
//		message = "پکیج قبلاً غیرفعال شده است"
//	case errors.Is(err, domain.ErrPlanIsActive):
//		status = fiber.StatusConflict
//		code = appError.ErrPlanIsActive
//		message = "پکیج فعال است و قابل حذف نمی‌باشد"
//	case errors.Is(err, domain.ErrPlanNotActivated):
//		status = fiber.StatusBadRequest
//		code = appError.ErrPlanNotActivated
//		message = "پکیج غیرفعال است"
//	case errors.Is(err, domain.ErrInvalidPlanID):
//		status = fiber.StatusBadRequest
//		code = appError.ErrInvalidPlanID
//		message = "شناسه پکیج نا معتبر است"
//
//	// Subscription domain errors (might be used later)
//	//case errors.Is(err, domain.ErrSubscriptionNotFound):
//	//	status = fiber.StatusNotFound
//	//	code = "SUBSCRIPTION_NOT_FOUND"
//	//	message = "اشتراک یافت نشد"
//	//case errors.Is(err, domain.ErrSubscriptionAlreadyActive):
//	//	status = fiber.StatusConflict
//	//	code = "ACTIVE_SUBSCRIPTION_EXISTS"
//	//	message = "شما قبلاً یک اشتراک فعال دارید"
//	//case errors.Is(err, domain.ErrSubscriptionNotActive):
//	//	status = fiber.StatusBadRequest
//	//	code = "SUBSCRIPTION_NOT_ACTIVE"
//	//	message = "اشتراک فعال نیست"
//	//case errors.Is(err, domain.ErrCannotRenewExpired):
//	//	status = fiber.StatusBadRequest
//	//	code = "CANNOT_RENEW_EXPIRED"
//	//	message = "امکان تمدید اشتراک منقضی شده وجود ندارد"
//	//case errors.Is(err, domain.ErrNotInRenewalWindow):
//	//	status = fiber.StatusBadRequest
//	//	code = "NOT_IN_RENEWAL_WINDOW"
//	//	message = "تخفیف تمدید فقط در ۷ روز آخر اعتبار اشتراک قابل اعمال است"
//	//case errors.Is(err, domain.ErrAutoRenewAlreadyDisabled):
//	//	status = fiber.StatusBadRequest
//	//	code = "AUTO_RENEW_ALREADY_DISABLED"
//	//	message = "تمدید خودکار شما قبلاً غیرفعال است"
//	//case errors.Is(err, domain.ErrAutoRenewAlreadyEnabled):
//	//	status = fiber.StatusBadRequest
//	//	code = "AUTO_RENEW_ALREADY_ENABLED"
//	//	message = "تمدید خودکار شما قبلاً فعال است"
//	//
//	//// Application/service errors
//	//case errors.Is(err, domain.ErrNoPlanAvailable):
//	//	status = fiber.StatusNotFound
//	//	code = "NO_PLAN_AVAILABLE"
//	//	message = "در حال حاضر هیچ پکیج حق عضویتی برای نقش شما تعریف نشده است"
//	//case errors.Is(err, domain.ErrPlanInactive):
//	//	status = fiber.StatusBadRequest
//	//	code = "PLAN_INACTIVE"
//	//	message = "پکیج غیرفعال است و قابل خرید نمی‌باشد"
//	//case errors.Is(err, domain.ErrPaymentGatewayUnavailable):
//	//	status = fiber.StatusServiceUnavailable
//	//	code = "PAYMENT_GATEWAY_UNAVAILABLE"
//	//	message = "درگاه پرداخت در حال حاضر در دسترس نیست"
//	//case errors.Is(err, domain.ErrPaymentFailed):
//	//	status = fiber.StatusBadRequest
//	//	code = "PAYMENT_FAILED"
//	//	message = "پرداخت ناموفق بود"
//	//case errors.Is(err, domain.ErrUnauthorized):
//	//	status = fiber.StatusUnauthorized
//	//	code = "UNAUTHORIZED"
//	//	message = "شما مجاز به انجام این عملیات نیستید"
//	//case errors.Is(err, domain.ErrForbidden):
//	//	status = fiber.StatusForbidden
//	//	code = "FORBIDDEN"
//	//	message = "دسترسی غیرمجاز"
//
//	// Input/validation errors
//	case errors.Is(err, domain.ErrInvalidInput):
//		status = fiber.StatusBadRequest
//		code = appError.ErrInvalidInput
//		message = "ورودی نامعتبر است"
//	case errors.Is(err, domain.ErrInvalidUserID):
//		status = fiber.StatusBadRequest
//		code = appError.ErrInvalidUserID
//		message = "شناسه کاربر نامعتبر است"
//
//	default:
//		// If it's a generic error, we can still log it but return internal server error.
//		// In production, you'd log the error here.
//	}
//	return httpx.Error(c, status, code, message)
//}
