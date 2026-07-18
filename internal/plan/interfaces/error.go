package interfaces

import (
	"errors"
	"subscription-service/internal/plan/domain"
	appError "subscription-service/pkg/errors"
	"subscription-service/pkg/httpx"

	"github.com/gofiber/fiber/v3"
)

// handleError maps domain errors to HTTP status and JSON error response.
// Returns an error that Fiber can handle (by returning it from the handler).
func (h *HTTPHandler) handleError(c fiber.Ctx, err error) error {
	// Default fallback
	status := fiber.StatusInternalServerError
	code := appError.ErrInternalServerError
	message := "خطای سیستمی رخ داده است. لطفاً شکیبایی کنید"

	switch {
	// Plan domain errors
	case errors.Is(err, domain.ErrPlanTitleEmpty):
		status = fiber.StatusBadRequest
		code = appError.ErrPlanTitleEmpty
		message = "لطفاً عنوان پکیج را وارد کنید"
	case errors.Is(err, domain.ErrPlanTitleTooShort):
		status = fiber.StatusBadRequest
		code = appError.ErrPlanTitleTooShort
		message = "عنوان پکیج باید حداقل ۳ کاراکتر باشد"
	case errors.Is(err, domain.ErrPlanTitleTooLong):
		status = fiber.StatusBadRequest
		code = appError.ErrPlanTitleTooLong
		message = "عنوان پکیج نمی‌تواند بیشتر از ۱۰۰ کاراکتر باشد"
	case errors.Is(err, domain.ErrDuplicatePlanTitle):
		status = fiber.StatusConflict
		code = appError.ErrDuplicatePlanTitle
		message = "این عنوان قبلاً برای پکیج دیگری استفاده شده است"
	case errors.Is(err, domain.ErrPlanTypeNotSelected):
		status = fiber.StatusBadRequest
		code = appError.ErrPlanTypeNotSelected
		message = "لطفاً نوع پکیج را انتخاب کنید"
	case errors.Is(err, domain.ErrInvalidPrice):
		status = fiber.StatusBadRequest
		code = appError.ErrInvalidPrice
		message = "قیمت باید بیشتر از صفر باشد"
	case errors.Is(err, domain.ErrNoRoleSelected):
		status = fiber.StatusBadRequest
		code = appError.ErrNoRoleSelected
		message = "لطفاً حداقل یک نقش را انتخاب کنید"
	case errors.Is(err, domain.ErrInvalidRole):
		status = fiber.StatusBadRequest
		code = appError.ErrInvalidRole
		message = "نقش انتخاب شده معتبر نیست"
	case errors.Is(err, domain.ErrInvalidDiscountPercent):
		status = fiber.StatusBadRequest
		code = appError.ErrInvalidDiscountPercent
		message = "درصد تخفیف باید بین ۰ تا ۱۰۰ باشد"
	case errors.Is(err, domain.ErrPlanNotFound):
		status = fiber.StatusNotFound
		code = appError.ErrPlanNotFound
		message = "پکیج مورد نظر یافت نشد"
	case errors.Is(err, domain.ErrPlanAlreadyDeactivated):
		status = fiber.StatusConflict
		code = appError.ErrPlanAlreadyDeactivated
		message = "پکیج قبلاً غیرفعال شده است"
	case errors.Is(err, domain.ErrPlanIsActive):
		status = fiber.StatusConflict
		code = appError.ErrPlanIsActive
		message = "پکیج فعال است و قابل حذف نمی‌باشد"
	case errors.Is(err, domain.ErrPlanNotActivated):
		status = fiber.StatusBadRequest
		code = appError.ErrPlanNotActivated
		message = "پکیج غیرفعال است"
	case errors.Is(err, domain.ErrInvalidPlanID):
		status = fiber.StatusBadRequest
		code = appError.ErrInvalidPlanID
		message = "شناسه پکیج نامعتبر است"
	case errors.Is(err, domain.ErrInvalidPlanType):
		status = fiber.StatusBadRequest
		code = appError.ErrInvalidPlanTyPE
		message = "نوع پکیج نامعتبر است"

	// Subscription domain errors (might be used later)
	//case errors.Is(err, domain.ErrSubscriptionNotFound):
	//	status = fiber.StatusNotFound
	//	code = "SUBSCRIPTION_NOT_FOUND"
	//	message = "اشتراک یافت نشد"
	//case errors.Is(err, domain.ErrSubscriptionAlreadyActive):
	//	status = fiber.StatusConflict
	//	code = "ACTIVE_SUBSCRIPTION_EXISTS"
	//	message = "شما قبلاً یک اشتراک فعال دارید"
	//case errors.Is(err, domain.ErrSubscriptionNotActive):
	//	status = fiber.StatusBadRequest
	//	code = "SUBSCRIPTION_NOT_ACTIVE"
	//	message = "اشتراک فعال نیست"
	//case errors.Is(err, domain.ErrCannotRenewExpired):
	//	status = fiber.StatusBadRequest
	//	code = "CANNOT_RENEW_EXPIRED"
	//	message = "امکان تمدید اشتراک منقضی شده وجود ندارد"
	//case errors.Is(err, domain.ErrNotInRenewalWindow):
	//	status = fiber.StatusBadRequest
	//	code = "NOT_IN_RENEWAL_WINDOW"
	//	message = "تخفیف تمدید فقط در ۷ روز آخر اعتبار اشتراک قابل اعمال است"
	//case errors.Is(err, domain.ErrAutoRenewAlreadyDisabled):
	//	status = fiber.StatusBadRequest
	//	code = "AUTO_RENEW_ALREADY_DISABLED"
	//	message = "تمدید خودکار شما قبلاً غیرفعال است"
	//case errors.Is(err, domain.ErrAutoRenewAlreadyEnabled):
	//	status = fiber.StatusBadRequest
	//	code = "AUTO_RENEW_ALREADY_ENABLED"
	//	message = "تمدید خودکار شما قبلاً فعال است"
	//
	//// Application/service errors
	//case errors.Is(err, domain.ErrNoPlanAvailable):
	//	status = fiber.StatusNotFound
	//	code = "NO_PLAN_AVAILABLE"
	//	message = "در حال حاضر هیچ پکیج حق عضویتی برای نقش شما تعریف نشده است"
	//case errors.Is(err, domain.ErrPlanInactive):
	//	status = fiber.StatusBadRequest
	//	code = "PLAN_INACTIVE"
	//	message = "پکیج غیرفعال است و قابل خرید نمی‌باشد"
	//case errors.Is(err, domain.ErrPaymentGatewayUnavailable):
	//	status = fiber.StatusServiceUnavailable
	//	code = "PAYMENT_GATEWAY_UNAVAILABLE"
	//	message = "درگاه پرداخت در حال حاضر در دسترس نیست"
	//case errors.Is(err, domain.ErrPaymentFailed):
	//	status = fiber.StatusBadRequest
	//	code = "PAYMENT_FAILED"
	//	message = "پرداخت ناموفق بود"
	//case errors.Is(err, domain.ErrUnauthorized):
	//	status = fiber.StatusUnauthorized
	//	code = "UNAUTHORIZED"
	//	message = "شما مجاز به انجام این عملیات نیستید"
	//case errors.Is(err, domain.ErrForbidden):
	//	status = fiber.StatusForbidden
	//	code = "FORBIDDEN"
	//	message = "دسترسی غیرمجاز"

	// Input/validation errors
	case errors.Is(err, domain.ErrInvalidInput):
		status = fiber.StatusBadRequest
		code = appError.ErrInvalidInput
		message = "ورودی نامعتبر است"
	case errors.Is(err, domain.ErrInvalidUserID):
		status = fiber.StatusBadRequest
		code = appError.ErrInvalidUserID
		message = "شناسه کاربر نامعتبر است"

	default:
		// If it's a generic error, we can still log it but return internal server error.
		// In production, you'd log the error here.
	}
	return httpx.Error(c, status, code, message)
}
