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

	Log        *slog.Logger
	PlanRepo   *planInfra.PlanRepository
	PlanOutbox *planInfra.OutboxAdapter
	SubRepo    *subInfra.SubscriptionRepo
	SubOutbox  *subInfra.OutboxAdapter
	// paymentClient *subInfra.PaymentHTTPClient
	// notifClient *subInfra.NotificationHTTPClient
	PoolTxStarter *database.PoolTxStarter
}

// HandlersResult defines the outputs of the handlers module.
type HandlersResult struct {
	fx.Out

	PlanHTTP         *planInterfaces.HTTPHandler
	SubscriptionHTTP *subInterfaces.HTTPHandler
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
	// subscription handlers
	listPlansHandler := subApplication.NewListPlansHandler(planReaderAdapter, params.Log)
	// getStatusHandler := subApp.NewGetSubscriptionStatusHandler(subRepo)
	// purchaseHandler := subApp.NewPurchaseSubscriptionHandler(subRepo, planRepo, subOutbox, paymentClient)
	// renewHandler := subApp.NewRenewSubscriptionHandler(subRepo, planRepo, subOutbox, paymentClient)
	// cancelAutoRenewHandler := subApp.NewCancelAutoRenewHandler(subRepo, subOutbox, notifClient)
	// enableAutoRenewHandler := subApp.NewEnableAutoRenewHandler(subRepo)

	// admin handlers
	adminCreateHandler := subApplication.NewAdminCreateSubscriptionHandler(planReaderAdapter, params.SubRepo, params.SubOutbox, params.PoolTxStarter, params.Log)
	adminGetHandler := subApplication.NewAdminGetSubscriptionHandler(planReaderAdapter, params.SubRepo, params.Log)
	adminListHandler := subApplication.NewAdminListSubscriptionsHandler(params.SubRepo, params.Log)
	adminUpdateHandler := subApplication.NewAdminUpdateSubscriptionHandler(planReaderAdapter, params.SubRepo, params.Log, params.SubOutbox, params.PoolTxStarter)
	adminCancelHandler := subApplication.NewAdminCancelSubscriptionHandler(params.SubRepo, params.SubOutbox, params.PoolTxStarter, params.Log)
	adminExtendHandler := subApplication.NewAdminExtendSubscriptionHandler(params.SubRepo, params.SubOutbox, params.PoolTxStarter, params.Log)

	subHTTP := subInterfaces.NewHTTPHandler(
		listPlansHandler,
		adminCreateHandler,
		adminGetHandler,
		adminListHandler,
		adminUpdateHandler,
		adminCancelHandler,
		adminExtendHandler,
	)

	return HandlersResult{
		PlanHTTP:         planHTTP,
		SubscriptionHTTP: subHTTP,
	}
}

// HandlersModule provides all HTTP handlers.
var HandlersModule = fx.Module("handlers",
	fx.Provide(ProvideHandlers),
)
