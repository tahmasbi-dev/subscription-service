package interfaces

import (
	"errors"
	"subscription-service/internal/subscription/domain"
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
	case errors.Is(err, domain.ErrInvalidUserID):
		status = fiber.StatusBadRequest
		code = appError.ErrInvalidUserID
		message = "شناسه کاربر نامعتبر است"
	case errors.Is(err, domain.ErrUnthorized):
		status = fiber.StatusForbidden
		code = appError.ErrUnauthorized
		message = "اجازه دسترسی ندارید"
	case errors.Is(err, domain.ErrSubscriptionNotFound):
		status = fiber.StatusNotFound
		code = appError.ErrSubscriptionsNotFound
		message = "اشتراک یافت نشد"
	case errors.Is(err, domain.ErrSubscriptionAlreadyActive):
		status = fiber.StatusConflict
		code = appError.ErrActiveSubscriptionExists
		message = "شما قبلاً یک اشتراک فعال دارید"
	case errors.Is(err, domain.ErrSubscriptionNotActive):
		status = fiber.StatusBadRequest
		code = appError.ErrSubscriptionNotActive
		message = "اشتراک فعال نیست"
	case errors.Is(err, domain.ErrCannotRenewExpired):
		status = fiber.StatusBadRequest
		code = appError.ErrCannotRenewExpired
		message = "امکان تمدید اشتراک منقضی شده وجود ندارد"
	case errors.Is(err, domain.ErrNotInRenewalWindow):
		status = fiber.StatusBadRequest
		code = appError.ErrNotInRenewalWindow
		message = "تخفیف تمدید فقط در ۷ روز آخر اعتبار اشتراک قابل اعمال است"
	case errors.Is(err, domain.ErrAutoRenewAlreadyDisabled):
		status = fiber.StatusBadRequest
		code = appError.ErrAutoRenewAlreadyDisabled
		message = "تمدید خودکار شما قبلاً غیرفعال است"
	case errors.Is(err, domain.ErrAutoRenewAlreadyEnabled):
		status = fiber.StatusBadRequest
		code = appError.ErrAutoRenewAlreadyEnabled
		message = "تمدید خودکار شما قبلاً فعال است"

	default:
		// If it's a generic error, we can still log it but return internal server error.
		// In production, you'd log the error here.
	}
	return httpx.Error(c, status, code, message)
}
