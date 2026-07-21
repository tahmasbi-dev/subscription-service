package fxmodule

import (
	"log/slog"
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
	createPlanHandler := planCommands.NewCreatePlanHandler(params.PlanRepo, params.PlanOutbox, params.PoolTxStarter, params.Log)
	updatePlanHandler := planCommands.NewUpdatePlanHandler(params.PlanRepo, params.PlanOutbox, params.PoolTxStarter, params.Log)
	deactivatePlanHandler := planCommands.NewDeactivatePlanHandler(params.PlanRepo, params.PlanOutbox, params.PoolTxStarter, params.Log)
	restoreHandler := planCommands.NewRestorePlanHandler(params.PlanRepo, params.PlanOutbox, params.PoolTxStarter, params.Log)
	getPlanHandler := planQueries.NewGetPlanHandler(params.PlanRepo, params.Log)
	listPlanHandler := planQueries.NewListPlansHandler(params.PlanRepo, params.Log)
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
		params.Log,
	)

	cancelPendingHandler := subCommands.NewCancelPendingSubscriptionsHandler(
		params.SubRepo,
		params.SubOutbox,
		params.PoolTxStarter,
		params.Log,
	)

	// In ProvideHandlers or a separate provider function
	autoRenewalProvider := subCommands.NewAutoRenewHandler(params.SubRepo, planReaderAdapter, params.PaymentClient, params.SubOutbox, params.PoolTxStarter, params.Log)
	expirationHandler := subCommands.NewExpirationNotificationHandler(
		params.SubRepo,
		planReaderAdapter,
		params.SubOutbox,
		params.PoolTxStarter,
		params.Log,
	)

	// subscription handlers
	listPlansHandler := subQueries.NewListPlansHandler(planReaderAdapter, params.Log)
	getStatusHandler := subQueries.NewGetSubscriptionStatusHandler(
		params.SubRepo,
		planReaderAdapter,
		params.Log,
	)
	purchaseHandler := subCommands.NewPurchaseSubscriptionHandler(planReaderAdapter, params.SubRepo, params.PoolTxStarter, params.PaymentClient, params.SubOutbox, params.Log)
	renewHandler := subCommands.NewRenewSubscriptionHandler(
		planReaderAdapter,
		params.SubRepo,
		params.PoolTxStarter,
		params.PaymentClient,
		params.SubOutbox,
		params.Log,
	)
	cancelAutoRenewHandler := subCommands.NewCancelAutoRenewHandler(
		params.SubRepo,
		params.SubOutbox,
		params.PoolTxStarter,
		params.Log,
	)
	enableAutoRenewHandler := subCommands.NewEnableAutoRenewHandler(
		params.SubRepo,
		params.SubOutbox,
		params.PoolTxStarter,
		params.Log,
	)

	// admin handlers
	adminCreateHandler := subCommands.NewAdminCreateSubscriptionHandler(planReaderAdapter, params.SubRepo, params.SubOutbox, params.PoolTxStarter, params.Log)
	adminGetHandler := subQueries.NewAdminGetSubscriptionHandler(planReaderAdapter, params.SubRepo, params.Log)
	adminListHandler := subQueries.NewAdminListSubscriptionsHandler(params.SubRepo, params.Log)
	adminUpdateHandler := subCommands.NewAdminUpdateSubscriptionHandler(planReaderAdapter, params.SubRepo, params.Log, params.SubOutbox, params.PoolTxStarter)
	adminCancelHandler := subCommands.NewAdminCancelSubscriptionHandler(params.SubRepo, params.SubOutbox, params.PoolTxStarter, params.Log)
	adminExtendHandler := subCommands.NewAdminExtendSubscriptionHandler(params.SubRepo, params.SubOutbox, params.PoolTxStarter, params.Log)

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
