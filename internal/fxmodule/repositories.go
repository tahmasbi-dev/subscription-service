package fxmodule

import (
	"go.uber.org/fx"

	"subscription-service/internal/infrastructure/postgres"
	"subscription-service/internal/plan/infrastructure"
)

// RepositoriesResult defines the outputs of the repositories module.
type RepositoriesResult struct {
	fx.Out

	PlanRepo *infrastructure.PlanRepository
	// SubRepo     *subInfra.SubscriptionRepository
	// OutboxRepo  *outbox.OutboxRepository
}

// ProvideRepositories creates all repository implementations.
func ProvideRepositories(queries *postgres.Queries) RepositoriesResult {
	return RepositoriesResult{
		PlanRepo: infrastructure.NewPlanRepository(queries),
		// SubRepo:     subInfra.NewSubscriptionRepository(queries),
		// OutboxRepo:  outbox.NewOutboxRepository(queries),
	}
}

// RepositoriesModule provides all repositories.
var RepositoriesModule = fx.Module("repositories",
	fx.Provide(ProvideRepositories),
)
