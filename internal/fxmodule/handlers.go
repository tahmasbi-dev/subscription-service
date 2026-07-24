package fxmodule

import (
	"log/slog"
	"subscription-service/internal/common/cache"
	"subscription-service/internal/common/database"
	planCommands "subscription-service/internal/plan/application/commands"
	planQueries "subscription-service/internal/plan/application/queries"
	planInfra "subscription-service/internal/plan/infrastructure"
	planInterfaces "subscription-service/internal/plan/interfaces"
	subApplication "subscription-service/internal/subscription/application"
	subCommands "subscription-service/internal/subscription/application/commands"
	subQueries "subscription-service/internal/subscription/application/queries"
	subInfra "subscription-service/internal/subscription/infrastructure"
	subInterfaces "subscription-service/internal/subscription/interfaces"

	"go.uber.org/fx"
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
	Cache         cache.Cache
}

// HandlersResult defines the outputs of the handlers module.
type HandlersResult struct {
	fx.Out

	PlanHTTP                          *planInterfaces.HTTPHandler
	SubscriptionHTTP                  *subInterfaces.HTTPHandler
	ConfirmHandler                    *subCommands.ConfirmPaymentHandler
	AutoRenewHandler                  *subCommands.AutoRenewHandler
	ExpirationNotificationHandler     *subCommands.ExpirationNotificationHandler
	CancelPendingSubscriptionsHandler *subCommands.CancelPendingSubscriptionsHandler
}

// ProvideHandlers creates all HTTP handlers.
func ProvideHandlers(params HandlersParams) HandlersResult {

	// plan handlers
	createPlanHandler := planCommands.NewCreatePlanHandler(params.PlanRepo, params.PlanOutbox, params.PoolTxStarter, params.Cache, params.Log)
	updatePlanHandler := planCommands.NewUpdatePlanHandler(params.PlanRepo, params.PlanOutbox, params.PoolTxStarter, params.Cache, params.Log)
	deactivatePlanHandler := planCommands.NewDeactivatePlanHandler(params.PlanRepo, params.PlanOutbox, params.PoolTxStarter, params.Cache, params.Log)
	restoreHandler := planCommands.NewRestorePlanHandler(params.PlanRepo, params.PlanOutbox, params.PoolTxStarter, params.Cache, params.Log)
	getPlanHandler := planQueries.NewGetPlanHandler(params.PlanRepo, params.Log)
	listPlanHandler := planQueries.NewListPlansHandler(params.PlanRepo, params.Cache, params.Log)
	getByTitleHandler := planQueries.NewGetPlanByTitleHandler(params.PlanRepo, params.Log)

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

	confirmHandler := subCommands.NewConfirmPaymentHandler(
		params.SubRepo,
		planReaderAdapter,
		params.PoolTxStarter,
		params.SubOutbox,
		params.Cache,
		params.Log,
	)

	cancelPendingHandler := subCommands.NewCancelPendingSubscriptionsHandler(
		params.SubRepo,
		params.SubOutbox,
		params.PoolTxStarter,
		params.Cache,
		params.Log,
	)

	// In ProvideHandlers or a separate provider function
	autoRenewalProvider := subCommands.NewAutoRenewHandler(params.SubRepo, planReaderAdapter, params.PaymentClient, params.SubOutbox, params.PoolTxStarter, params.Cache, params.Log)
	expirationHandler := subCommands.NewExpirationNotificationHandler(
		params.SubRepo,
		planReaderAdapter,
		params.SubOutbox,
		params.PoolTxStarter,
		params.Cache,
		params.Log,
	)

	// subscription handlers
	listPlansHandler := subQueries.NewListPlansHandler(planReaderAdapter, params.Cache, params.Log)
	getStatusHandler := subQueries.NewGetSubscriptionStatusHandler(
		params.SubRepo,
		planReaderAdapter,
		params.Cache,
		params.Log,
	)
	purchaseHandler := subCommands.NewPurchaseSubscriptionHandler(planReaderAdapter, params.SubRepo, params.PoolTxStarter, params.PaymentClient, params.SubOutbox, params.Cache, params.Log)
	renewHandler := subCommands.NewRenewSubscriptionHandler(
		planReaderAdapter,
		params.SubRepo,
		params.PoolTxStarter,
		params.PaymentClient,
		params.SubOutbox,
		params.Cache,
		params.Log,
	)
	cancelAutoRenewHandler := subCommands.NewCancelAutoRenewHandler(
		params.SubRepo,
		params.SubOutbox,
		params.PoolTxStarter,
		params.Cache,
		params.Log,
	)
	enableAutoRenewHandler := subCommands.NewEnableAutoRenewHandler(
		params.SubRepo,
		params.SubOutbox,
		params.PoolTxStarter,
		params.Cache,
		params.Log,
	)

	// admin handlers
	adminCreateHandler := subCommands.NewAdminCreateSubscriptionHandler(planReaderAdapter, params.SubRepo, params.SubOutbox, params.PoolTxStarter, params.Cache, params.Log)
	adminGetHandler := subQueries.NewAdminGetSubscriptionHandler(planReaderAdapter, params.Cache, params.SubRepo, params.Log)
	adminListHandler := subQueries.NewAdminListSubscriptionsHandler(params.SubRepo, params.Cache, params.Log)
	adminUpdateHandler := subCommands.NewAdminUpdateSubscriptionHandler(planReaderAdapter, params.SubRepo, params.Log, params.SubOutbox, params.PoolTxStarter, params.Cache)
	adminCancelHandler := subCommands.NewAdminCancelSubscriptionHandler(params.SubRepo, params.SubOutbox, params.PoolTxStarter, params.Cache, params.Log)
	adminExtendHandler := subCommands.NewAdminExtendSubscriptionHandler(params.SubRepo, params.SubOutbox, params.PoolTxStarter, params.Cache, params.Log)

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
		params.Log,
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
