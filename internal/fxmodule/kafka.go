package fxmodule

import (
	"context"
	"log/slog"
	infraKafka "subscription-service/internal/infrastructure/kafka"

	"github.com/segmentio/kafka-go"
	"go.uber.org/fx"

	"subscription-service/internal/common/eventbus"
)

// ProvideKafkaWriter creates a Kafka writer from configuration.
func ProvideKafkaWriter(cfg *Config) *kafka.Writer {
	return &kafka.Writer{
		Addr:     kafka.TCP(cfg.Kafka.Brokers...),
		Balancer: &kafka.LeastBytes{},
	}
}

// ProvideMessageBroker provides the Kafka broker implementation.
func ProvideMessageBroker(writer *kafka.Writer) eventbus.MessageBroker {
	return eventbus.NewKafkaBroker(writer)
}

func RegisterKafkaTopics(
	lc fx.Lifecycle,
	cfg *Config,
	logger *slog.Logger,
) {
	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			logger.Info("ensuring kafka topics")

			if err := infraKafka.EnsureTopics(ctx, cfg.Kafka.Brokers[0]); err != nil {
				return err
			}

			logger.Info("kafka topics ready")
			return nil
		},
	})
}

// KafkaModule provides Kafka dependencies.
var KafkaModule = fx.Module("kafka",
	fx.Provide(
		ProvideKafkaWriter,
		ProvideMessageBroker,
	),
	fx.Invoke(RegisterKafkaTopics),
)
