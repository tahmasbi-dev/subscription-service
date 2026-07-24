package fxmodule

import (
	planInterfaces "subscription-service/internal/plan/interfaces"
	subInterfaces "subscription-service/internal/subscription/interfaces"

	"github.com/danielgtaylor/huma/v2"
	"go.uber.org/fx"
)

func RegisterRoutes(
	api huma.API,
	plan *planInterfaces.HTTPHandler,
	sub *subInterfaces.HTTPHandler,
) {
	planInterfaces.RegisterPlanRoutes(api, plan)
	subInterfaces.RegisterSubscriptionRoutes(api, sub)
}

var RoutesModule = fx.Module("routes",
	fx.Invoke(RegisterRoutes),
)
