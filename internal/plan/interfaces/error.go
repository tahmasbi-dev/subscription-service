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
