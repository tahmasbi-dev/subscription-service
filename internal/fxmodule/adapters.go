package fxmodule

import (
	"go.uber.org/fx"

	"subscription-service/internal/common/outbox"
	planInfra "subscription-service/internal/plan/infrastructure"
	// subInfra "subscription-service/internal/subscription/infrastructure"
)

// AdaptersResult defines the outputs of the adapters module.
type AdaptersResult struct {
	fx.Out

	PlanOutbox *planInfra.OutboxAdapter
	// SubOutbox  *subInfra.OutboxAdapter
}

// ProvideAdapters creates outbox adapters for each bounded context.
func ProvideAdapters(outboxRepo outbox.Repository) AdaptersResult {
	return AdaptersResult{
		PlanOutbox: planInfra.NewOutboxAdapter(outboxRepo),
		// SubOutbox:  subInfra.NewOutboxAdapter(outboxRepo),
	}
}

// AdaptersModule provides all infrastructure adapters.
var AdaptersModule = fx.Module("adapters",
	fx.Provide(ProvideAdapters),
)
