package fxmodule

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/fx"

	"subscription-service/internal/common/eventbus"
	"subscription-service/internal/common/outbox"
	"subscription-service/internal/infrastructure/postgres"
)

type OutboxParams struct {
	fx.In

	Lifecycle fx.Lifecycle
	Logger    *slog.Logger
	Config    *Config
	Pool      *pgxpool.Pool
	Queries   *postgres.Queries
	Broker    eventbus.MessageBroker // from KafkaModule
}

type OutboxResult struct {
	fx.Out

	Repository outbox.Repository
	Publisher  *outbox.Publisher
}

func ProvideOutbox(params OutboxParams) OutboxResult {
	repo := outbox.NewOutboxRepository(params.Queries)

	publisher := outbox.NewOutboxPublisher(
		params.Pool,
		repo,
		params.Broker,
		params.Config.Outbox.Interval,
		params.Config.Outbox.BatchSize,
		"main",
		params.Logger,
	)

	params.Lifecycle.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			params.Logger.Info("starting outbox publisher")
			go publisher.Start(ctx)
			return nil
		},
		OnStop: func(ctx context.Context) error {
			params.Logger.Info("stopping outbox publisher")
			publisher.Stop()
			return nil
		},
	})

	return OutboxResult{
		Repository: repo,
		Publisher:  publisher,
	}
}

var OutboxModule = fx.Module("outbox",
	fx.Provide(ProvideOutbox),
)
