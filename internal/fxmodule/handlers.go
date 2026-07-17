package fxmodule

import (
	"log/slog"
	"subscription-service/internal/common/database"

	"go.uber.org/fx"

	"subscription-service/internal/plan/application"
	planInfra "subscription-service/internal/plan/infrastructure"
	planInterfaces "subscription-service/internal/plan/interfaces"
	subInterfaces "subscription-service/internal/subscription/interfaces"
)

type HandlersParams struct {
	fx.In

	Log        *slog.Logger
	PlanRepo   *planInfra.PlanRepository
	PlanOutbox *planInfra.OutboxAdapter
	// subRepo *subInfra.SubscriptionRepository
	// subOutbox *subInfra.OutboxAdapter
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
	createPlanHandler := application.NewCreatePlanHandler(params.PlanRepo, params.PlanOutbox, params.PoolTxStarter, params.Log)
	updatePlanHandler := application.NewUpdatePlanHandler(params.PlanRepo, params.PlanOutbox, params.PoolTxStarter, params.Log)
	deactivatePlanHandler := application.NewDeactivatePlanHandler(params.PlanRepo, params.PlanOutbox, params.PoolTxStarter, params.Log)
	getPlanHandler := application.NewGetPlanHandler(params.PlanRepo, params.Log)
	listPlanHandler := application.NewListPlansHandler(params.PlanRepo, params.Log)
	getByTitleHandler := application.NewGetPlanByTitleHandler(params.PlanRepo, params.Log)
	restoreHandler := application.NewRestorePlanHandler(params.PlanRepo, params.PlanOutbox, params.PoolTxStarter, params.Log)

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

	// subscription handlers
	// listPlansHandler := subApp.NewListPlansHandler(planRepo)
	// getStatusHandler := subApp.NewGetSubscriptionStatusHandler(subRepo)
	// purchaseHandler := subApp.NewPurchaseSubscriptionHandler(subRepo, planRepo, subOutbox, paymentClient)
	// renewHandler := subApp.NewRenewSubscriptionHandler(subRepo, planRepo, subOutbox, paymentClient)
	// cancelAutoRenewHandler := subApp.NewCancelAutoRenewHandler(subRepo, subOutbox, notifClient)
	// enableAutoRenewHandler := subApp.NewEnableAutoRenewHandler(subRepo)

	//subHTTP := subInterfaces.NewHTTPHandler(
	//// listPlansHandler,
	//// getStatusHandler,
	//// purchaseHandler,
	//// renewHandler,
	//// cancelAutoRenewHandler,
	//// enableAutoRenewHandler,
	//)

	return HandlersResult{
		PlanHTTP: planHTTP,
		//SubscriptionHTTP: subHTTP,
	}
}

// HandlersModule provides all HTTP handlers.
var HandlersModule = fx.Module("handlers",
	fx.Provide(ProvideHandlers),
)
