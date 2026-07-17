package fxmodule

import (
	"github.com/segmentio/kafka-go"
	"go.uber.org/fx"

	"subscription-service/internal/common/eventbus"
)

// ProvideKafkaWriter creates a Kafka writer from configuration.
func ProvideKafkaWriter(cfg *Config) *kafka.Writer {
	return kafka.NewWriter(kafka.WriterConfig{
		Brokers: cfg.Kafka.Brokers,
		// Topic is set per message; we don't set a default.
		Balancer: &kafka.LeastBytes{},
	})
}

// ProvideMessageBroker provides the Kafka broker implementation.
func ProvideMessageBroker(writer *kafka.Writer) eventbus.MessageBroker {
	return eventbus.NewKafkaBroker(writer)
}

// KafkaModule provides Kafka dependencies.
var KafkaModule = fx.Module("kafka",
	fx.Provide(
		ProvideKafkaWriter,
		ProvideMessageBroker,
	),
)
