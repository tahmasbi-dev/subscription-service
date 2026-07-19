package fxmodule

import (
	"subscription-service/internal/common/outbox"

	"go.uber.org/fx"

	"subscription-service/internal/infrastructure/postgres"
	planInfra "subscription-service/internal/plan/infrastructure"
	subInfra "subscription-service/internal/subscription/infrastructure"
)

// RepositoriesResult defines the outputs of the repositories module.
type RepositoriesResult struct {
	fx.Out

	PlanRepo   *planInfra.PlanRepository
	SubRepo    *subInfra.SubscriptionRepo
	OutboxRepo *outbox.OutboxRepository
}

// ProvideRepositories creates all repository implementations.
func ProvideRepositories(queries *postgres.Queries) RepositoriesResult {
	return RepositoriesResult{
		PlanRepo:   planInfra.NewPlanRepository(queries),
		SubRepo:    subInfra.NewSubscriptionRepo(queries),
		OutboxRepo: outbox.NewOutboxRepository(queries),
	}
}

// RepositoriesModule provides all repositories.
var RepositoriesModule = fx.Module("repositories",
	fx.Provide(ProvideRepositories),
)
