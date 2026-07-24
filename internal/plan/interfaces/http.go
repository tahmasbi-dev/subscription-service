package interfaces

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"subscription-service/internal/common/middleware"
	appError "subscription-service/pkg/errors"
	"subscription-service/pkg/httpx"

	planCommands "subscription-service/internal/plan/application/commands"
	planQueries "subscription-service/internal/plan/application/queries"
	"subscription-service/internal/plan/domain"
)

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
		getHandler:        getHandler,
		listHandler:       listHandler,
		getByTitleHandler: getByTitleHandler,
		restoreHandler:    restoreHandler,
		logger:            logger,
	}
}

func toHumaError(err error) error {
	if err == nil {
		return nil
	}

	switch {
	// 400 Bad Request
	case errors.Is(err, domain.ErrPlanTitleEmpty):
		return httpx.NewErrorResponse(http.StatusBadRequest, appError.ErrPlanTitleEmpty, "عنوان پکیج نمی‌تواند خالی باشد")
	case errors.Is(err, domain.ErrPlanTitleTooShort):
		return httpx.NewErrorResponse(http.StatusBadRequest, appError.ErrPlanTitleTooShort, "عنوان پکیج باید حداقل ۳ کاراکتر باشد")
	case errors.Is(err, domain.ErrPlanTitleTooLong):
		return httpx.NewErrorResponse(http.StatusBadRequest, appError.ErrPlanTitleTooLong, "عنوان پکیج نمی‌تواند بیشتر از ۱۰۰ کاراکتر باشد")
	case errors.Is(err, domain.ErrPlanTypeNotSelected):
		return httpx.NewErrorResponse(http.StatusBadRequest, appError.ErrPlanTypeNotSelected, "نوع پکیج باید ماهانه یا سالانه باشد")
	case errors.Is(err, domain.ErrInvalidPrice):
		return httpx.NewErrorResponse(http.StatusBadRequest, appError.ErrInvalidPrice, "مبلغ باید بیشتر از صفر باشد")
	case errors.Is(err, domain.ErrNoRoleSelected):
		return httpx.NewErrorResponse(http.StatusBadRequest, appError.ErrNoRoleSelected, "حداقل یک نقش باید انتخاب شود")
	case errors.Is(err, domain.ErrInvalidRole):
		return httpx.NewErrorResponse(http.StatusBadRequest, appError.ErrInvalidRole, "نقش انتخاب شده نامعتبر است")
	case errors.Is(err, domain.ErrInvalidDiscountPercent):
		return httpx.NewErrorResponse(http.StatusBadRequest, appError.ErrInvalidDiscountPercent, "درصد تخفیف باید بین ۰ تا ۱۰۰ باشد")
	case errors.Is(err, domain.ErrInvalidPlanID):
		return httpx.NewErrorResponse(http.StatusBadRequest, appError.ErrInvalidPlanID, "شناسه پکیج نامعتبر است")
	case errors.Is(err, domain.ErrInvalidPlanType):
		return httpx.NewErrorResponse(http.StatusBadRequest, appError.ErrInvalidPlanTyPE, "نوع پکیج نامعتبر است")
	case errors.Is(err, domain.ErrInvalidInput):
		return httpx.NewErrorResponse(http.StatusBadRequest, appError.ErrInvalidInput, "ورودی نامعتبر است")
	case errors.Is(err, domain.ErrPlanNotActivated):
		return httpx.NewErrorResponse(http.StatusBadRequest, appError.ErrPlanNotActivated, "پکیج فعال نیست")

	// 404 Not Found
	case errors.Is(err, domain.ErrPlanNotFound):
		return httpx.NewErrorResponse(http.StatusNotFound, appError.ErrPlanNotFound, "پکیج یافت نشد")

	// 409 Conflict
	case errors.Is(err, domain.ErrDuplicatePlanTitle):
		return httpx.NewErrorResponse(http.StatusConflict, appError.ErrDuplicatePlanTitle, "عنوان پکیج قبلاً استفاده شده است")
	case errors.Is(err, domain.ErrPlanAlreadyDeactivated):
		return httpx.NewErrorResponse(http.StatusConflict, appError.ErrPlanAlreadyDeactivated, "پکیج قبلاً غیرفعال شده است")
	case errors.Is(err, domain.ErrPlanIsActive):
		return httpx.NewErrorResponse(http.StatusConflict, appError.ErrPlanIsActive, "پکیج فعال است و نمی‌توان آن را حذف کرد")

	default:
		return httpx.NewErrorResponse(http.StatusInternalServerError, appError.ErrInternalServerError, "خطای داخلی سرور")
	}
}

func getUserID(ctx context.Context) string {
	id, _ := ctx.Value(middleware.UserIDKey).(string)
	return id
}

func getAdminID(ctx context.Context) string {
	return getUserID(ctx)
}
