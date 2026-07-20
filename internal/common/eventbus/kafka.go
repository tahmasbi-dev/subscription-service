package eventbus

import (
	"context"

	"github.com/segmentio/kafka-go"
)

//go:generate go run go.uber.org/mock/mockgen@latest -destination=../mocks/mock_message_broker.go -package=mocks . MessageBroker

// MessageBroker defines the transport interface.
type MessageBroker interface {
	Publish(ctx context.Context, topic string, key string, value []byte) error
	Close() error
}

// KafkaBroker implements MessageBroker for Apache Kafka.
type KafkaBroker struct {
	writer *kafka.Writer
}

func NewKafkaBroker(writer *kafka.Writer) *KafkaBroker {
	return &KafkaBroker{writer: writer}
}

func (b *KafkaBroker) Publish(ctx context.Context, topic string, key string, value []byte) error {
	return b.writer.WriteMessages(ctx, kafka.Message{
		Topic: topic,
		Key:   []byte(key), // Usually AggregateID for partitioning
		Value: value,
	})
}

func (b *KafkaBroker) Close() error {
	return b.writer.Close()
}
