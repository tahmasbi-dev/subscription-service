package fxmodule

import (
	"log/slog"
	"subscription-service/internal/common/database"
	subApplication "subscription-service/internal/subscription/application"
	subInfra "subscription-service/internal/subscription/infrastructure"

	"go.uber.org/fx"

	planApplication "subscription-service/internal/plan/application"
	planInfra "subscription-service/internal/plan/infrastructure"
	planInterfaces "subscription-service/internal/plan/interfaces"
	subInterfaces "subscription-service/internal/subscription/interfaces"
)

type HandlersParams struct {
	fx.In

	Log           *slog.Logger
	PlanRepo      *planInfra.PlanRepository
	PlanOutbox    *planInfra.OutboxAdapter
	SubRepo       *subInfra.SubscriptionRepo
	SubOutbox     *subInfra.OutboxAdapter
	PaymentClient subApplication.PaymentGateway
	PoolTxStarter *database.PoolTxStarter
}

// HandlersResult defines the outputs of the handlers module.
type HandlersResult struct {
	fx.Out

	PlanHTTP                          *planInterfaces.HTTPHandler
	SubscriptionHTTP                  *subInterfaces.HTTPHandler
	ConfirmHandler                    *subApplication.ConfirmPaymentHandler
	AutoRenewHandler                  *subApplication.AutoRenewHandler
	ExpirationNotificationHandler     *subApplication.ExpirationNotificationHandler
	CancelPendingSubscriptionsHandler *subApplication.CancelPendingSubscriptionsHandler
}

// ProvideHandlers creates all HTTP handlers.
func ProvideHandlers(params HandlersParams) HandlersResult {
	// plan handlers
	createPlanHandler := planApplication.NewCreatePlanHandler(params.PlanRepo, params.PlanOutbox, params.PoolTxStarter, params.Log)
	updatePlanHandler := planApplication.NewUpdatePlanHandler(params.PlanRepo, params.PlanOutbox, params.PoolTxStarter, params.Log)
	deactivatePlanHandler := planApplication.NewDeactivatePlanHandler(params.PlanRepo, params.PlanOutbox, params.PoolTxStarter, params.Log)
	getPlanHandler := planApplication.NewGetPlanHandler(params.PlanRepo, params.Log)
	listPlanHandler := planApplication.NewListPlansHandler(params.PlanRepo, params.Log)
	getByTitleHandler := planApplication.NewGetPlanByTitleHandler(params.PlanRepo, params.Log)
	restoreHandler := planApplication.NewRestorePlanHandler(params.PlanRepo, params.PlanOutbox, params.PoolTxStarter, params.Log)

	planHTTP := planInterfaces.NewHTTPHandler(
		createPlanHandler,
		deactivatePlanHandler,
		getPlanHandler,
		listPlanHandler,
		getByTitleHandler,
		updatePlanHandler,
		restoreHandler,
		params.Log,
	)

	planReaderAdapter := subInfra.NewPlanReaderAdapter(params.PlanRepo)

	confirmHandler := subApplication.NewConfirmPaymentHandler(
		params.SubRepo,
		planReaderAdapter,
		params.PoolTxStarter,
		params.SubOutbox,
		params.Log,
	)

	cancelPendingHandler := subApplication.NewCancelPendingSubscriptionsHandler(
		params.SubRepo,
		params.SubOutbox,
		params.PoolTxStarter,
		params.Log,
	)

	// In ProvideHandlers or a separate provider function
	autoRenewalProvider := subApplication.NewAutoRenewHandler(params.SubRepo, planReaderAdapter, params.PaymentClient, params.SubOutbox, params.PoolTxStarter, params.Log)
	expirationHandler := subApplication.NewExpirationNotificationHandler(
		params.SubRepo,
		planReaderAdapter,
		params.SubOutbox,
		params.PoolTxStarter,
		params.Log,
	)

	// subscription handlers
	listPlansHandler := subApplication.NewListPlansHandler(planReaderAdapter, params.Log)
	getStatusHandler := subApplication.NewGetSubscriptionStatusHandler(
		params.SubRepo,
		planReaderAdapter,
		params.Log,
	)
	purchaseHandler := subApplication.NewPurchaseSubscriptionHandler(planReaderAdapter, params.SubRepo, params.PoolTxStarter, params.PaymentClient, params.SubOutbox, params.Log)
	renewHandler := subApplication.NewRenewSubscriptionHandler(
		planReaderAdapter,
		params.SubRepo,
		params.PoolTxStarter,
		params.PaymentClient,
		params.SubOutbox,
		params.Log,
	)
	cancelAutoRenewHandler := subApplication.NewCancelAutoRenewHandler(
		params.SubRepo,
		params.SubOutbox,
		params.PoolTxStarter,
		params.Log,
	)
	enableAutoRenewHandler := subApplication.NewEnableAutoRenewHandler(
		params.SubRepo,
		params.SubOutbox,
		params.PoolTxStarter,
		params.Log,
	)

	// admin handlers
	adminCreateHandler := subApplication.NewAdminCreateSubscriptionHandler(planReaderAdapter, params.SubRepo, params.SubOutbox, params.PoolTxStarter, params.Log)
	adminGetHandler := subApplication.NewAdminGetSubscriptionHandler(planReaderAdapter, params.SubRepo, params.Log)
	adminListHandler := subApplication.NewAdminListSubscriptionsHandler(params.SubRepo, params.Log)
	adminUpdateHandler := subApplication.NewAdminUpdateSubscriptionHandler(planReaderAdapter, params.SubRepo, params.Log, params.SubOutbox, params.PoolTxStarter)
	adminCancelHandler := subApplication.NewAdminCancelSubscriptionHandler(params.SubRepo, params.SubOutbox, params.PoolTxStarter, params.Log)
	adminExtendHandler := subApplication.NewAdminExtendSubscriptionHandler(params.SubRepo, params.SubOutbox, params.PoolTxStarter, params.Log)

	subHTTP := subInterfaces.NewHTTPHandler(
		listPlansHandler,
		purchaseHandler,
		getStatusHandler,
		cancelAutoRenewHandler,
		enableAutoRenewHandler,
		renewHandler,
		adminCreateHandler,
		adminGetHandler,
		adminListHandler,
		adminUpdateHandler,
		adminCancelHandler,
		adminExtendHandler,
	)

	return HandlersResult{
		PlanHTTP:                          planHTTP,
		SubscriptionHTTP:                  subHTTP,
		ConfirmHandler:                    confirmHandler,
		AutoRenewHandler:                  autoRenewalProvider,
		ExpirationNotificationHandler:     expirationHandler,
		CancelPendingSubscriptionsHandler: cancelPendingHandler,
	}
}

// HandlersModule provides all HTTP handlers.
var HandlersModule = fx.Module("handlers",
	fx.Provide(ProvideHandlers),
)
