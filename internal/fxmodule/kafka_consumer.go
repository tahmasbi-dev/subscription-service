package fxmodule

import (
	"context"
	"log/slog"
	"subscription-service/internal/subscription/application/commands"
	"subscription-service/internal/subscription/infrastructure/kafka"

	"go.uber.org/fx"
)

type PaymentConsumerParams struct {
	fx.In

	Lifecycle      fx.Lifecycle
	Logger         *slog.Logger
	Config         *Config
	ConfirmHandler *commands.ConfirmPaymentHandler
}

func ProvidePaymentConsumer(params PaymentConsumerParams) *kafka.PaymentConsumer {
	consumer := kafka.NewPaymentConsumer(
		params.Config.Kafka.Brokers,
		"payment-events",
		"subscription-service-group",
		params.ConfirmHandler,
		params.Logger,
	)

	params.Lifecycle.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			go consumer.Start(ctx)
			return nil
		},
		OnStop: func(ctx context.Context) error {
			consumer.Stop()
			return nil
		},
	})

	return consumer
}

var KafkaConsumerModule = fx.Module("kafka_consumer",
	fx.Provide(ProvidePaymentConsumer),
)
