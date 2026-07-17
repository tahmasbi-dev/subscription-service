package fxmodule

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/fx"

	"subscription-service/internal/common/database"
	"subscription-service/internal/infrastructure/postgres"
)

// DatabaseParams defines the dependencies for the database module.
type DatabaseParams struct {
	fx.In

	Lifecycle fx.Lifecycle
	Logger    *slog.Logger
	Config    *Config
}

// DatabaseResult defines the outputs of the database module.
type DatabaseResult struct {
	fx.Out

	Pool          *pgxpool.Pool
	Queries       *postgres.Queries
	PoolTxStarter *database.PoolTxStarter
}

// ProvideDatabase creates and manages the database connection pool.
func ProvideDatabase(params DatabaseParams) (DatabaseResult, error) {
	pool, err := database.NewPool(params.Config.Database.URL)
	if err != nil {
		return DatabaseResult{}, err
	}

	// Register cleanup with Fx lifecycle
	params.Lifecycle.Append(fx.Hook{
		OnStop: func(ctx context.Context) error {
			params.Logger.Info("closing database connection pool")
			pool.Close()
			return nil
		},
	})

	queries := postgres.New(pool)

	params.Logger.Info("database connected")
	
	poolTxStarter := database.NewPoolTxStarter(pool)

	return DatabaseResult{
		Pool:          pool,
		Queries:       queries,
		PoolTxStarter: poolTxStarter,
	}, nil
}

// DatabaseModule provides database connectivity.
var DatabaseModule = fx.Module("database",
	fx.Provide(ProvideDatabase),
)
