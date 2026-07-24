package interfaces

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"subscription-service/internal/common/middleware"

	subCommands "subscription-service/internal/subscription/application/commands"
	subQueries "subscription-service/internal/subscription/application/queries"
	"subscription-service/internal/subscription/domain"
	appError "subscription-service/pkg/errors"
	"subscription-service/pkg/httpx"
)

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
	logger             *slog.Logger
}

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
	logger *slog.Logger,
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
		logger:                 logger,
	}
}

// Error mapping
func toHumaError(err error) error {
	if err == nil {
		return nil
	}

	switch {
	// 400 Bad Request
	case errors.Is(err, domain.ErrInvalidEndDate):
		return httpx.NewErrorResponse(http.StatusBadRequest, appError.ErrInvalidEndDate, "تاریخ انقضا نمیتواند قبل تر از تاریخ ایجاد باشد.")
	case errors.Is(err, domain.ErrInvalidInput):
		return httpx.NewErrorResponse(http.StatusBadRequest, appError.ErrInvalidInput, "ورودی نامعتبر است")
	case errors.Is(err, domain.ErrInvalidUserID):
		return httpx.NewErrorResponse(http.StatusBadRequest, appError.ErrInvalidUserID, "شناسه کاربر نامعتبر است")
	case errors.Is(err, domain.ErrInvalidPlanID):
		return httpx.NewErrorResponse(http.StatusBadRequest, appError.ErrInvalidPlanID, "شناسه پکیج نامعتبر است")
	case errors.Is(err, domain.ErrPlanInactive):
		return httpx.NewErrorResponse(http.StatusBadRequest, appError.ErrPlanInactiveOrDeleted, "پکیچ نامعتبر یا غیر فعال است.")
	case errors.Is(err, domain.ErrInvalidSubscriptionID):
		return httpx.NewErrorResponse(http.StatusBadRequest, appError.ErrInvalidSubscriptionID, "شناسه اشتراک نامعتبر است")
	case errors.Is(err, domain.ErrInvalidSubscriptionStatus):
		return httpx.NewErrorResponse(http.StatusBadRequest, appError.ErrInvalidSubscriptionStatus, "وضعیت اشتراک نامعتبر است")
	case errors.Is(err, domain.ErrSubscriptionNotActive):
		return httpx.NewErrorResponse(http.StatusBadRequest, appError.ErrSubscriptionNotActive, "اشتراک فعال نیست")
	case errors.Is(err, domain.ErrCannotRenewExpired):
		return httpx.NewErrorResponse(http.StatusBadRequest, appError.ErrCannotRenewExpired, "امکان تمدید اشتراک منقضی شده وجود ندارد")
	case errors.Is(err, domain.ErrNotInRenewalWindow):
		return httpx.NewErrorResponse(http.StatusBadRequest, appError.ErrNotInRenewalWindow, "تخفیف تمدید فقط در ۷ روز آخر اعتبار اشتراک قابل اعمال است")
	case errors.Is(err, domain.ErrAutoRenewAlreadyDisabled):
		return httpx.NewErrorResponse(http.StatusBadRequest, appError.ErrAutoRenewAlreadyDisabled, "تمدید خودکار شما قبلاً غیرفعال است")
	case errors.Is(err, domain.ErrAutoRenewAlreadyEnabled):
		return httpx.NewErrorResponse(http.StatusBadRequest, appError.ErrAutoRenewAlreadyEnabled, "تمدید خودکار شما قبلاً فعال است")

	// 403 Forbidden
	case errors.Is(err, domain.ErrUnthorized):
		return httpx.NewErrorResponse(http.StatusForbidden, appError.ErrUnauthorized, "اجازه دسترسی ندارید")

	// 404 Not Found
	case errors.Is(err, domain.ErrPlanNotFound):
		return httpx.NewErrorResponse(http.StatusNotFound, appError.ErrPlanNotFound, "پکیج مورد نظر یافت نشد")
	case errors.Is(err, domain.ErrSubscriptionNotFound):
		return httpx.NewErrorResponse(http.StatusNotFound, appError.ErrSubscriptionsNotFound, "اشتراک یافت نشد")
	case errors.Is(err, domain.ErrNoActiveSubscription):
		return httpx.NewErrorResponse(http.StatusOK, appError.ErrNoActiveSubscription, "شما هیچ اشتراک فعالی ندارید.")

	// 409 Conflict
	case errors.Is(err, domain.ErrSubscriptionAlreadyActive):
		return httpx.NewErrorResponse(http.StatusConflict, appError.ErrActiveSubscriptionExists, "شما قبلاً یک اشتراک فعال دارید")

	default:
		return httpx.NewErrorResponse(http.StatusInternalServerError, appError.ErrInternalServerError, "خطای سیستمی رخ داده است. لطفاً شکیبایی کنید")
	}
}

// Context helpers
func getUserID(ctx context.Context) string {
	id, _ := ctx.Value(middleware.UserIDKey).(string)
	return id
}

func getAdminID(ctx context.Context) string {
	return getUserID(ctx)
}
func getRoles(ctx context.Context) []string {
	roles, _ := ctx.Value("user_roles").([]string)
	return roles
}
