package kafka

import (
	"context"
	"fmt"
	"net"
	"strconv"

	"github.com/segmentio/kafka-go"
)

func EnsureTopics(ctx context.Context, brokers []string) error {
	var lastErr error
	for _, broker := range brokers {
		err := ensureTopicsOnBroker(ctx, broker)
		if err == nil {
			return nil
		}
		lastErr = err
	}
	return fmt.Errorf("failed to create topics on any broker: %w", lastErr)
}

func ensureTopicsOnBroker(ctx context.Context, broker string) error {
	conn, err := kafka.DialContext(ctx, "tcp", broker)
	if err != nil {
		return err
	}
	defer conn.Close()
	controller, err := conn.Controller()
	if err != nil {
		return err
	}
	controllerConn, err := kafka.DialContext(ctx, "tcp", net.JoinHostPort(controller.Host, strconv.Itoa(controller.Port)))
	if err != nil {
		return err
	}
	defer controllerConn.Close()

	return controllerConn.CreateTopics(
		kafka.TopicConfig{
			Topic:             "plan-events",
			NumPartitions:     1,
			ReplicationFactor: 1,
		},
		kafka.TopicConfig{
			Topic:             "plan-events-dlq",
			NumPartitions:     1,
			ReplicationFactor: 1,
		},
		kafka.TopicConfig{
			Topic:             "payment-events",
			NumPartitions:     1,
			ReplicationFactor: 1,
		},
		kafka.TopicConfig{
			Topic:             "subscription-events",
			NumPartitions:     1,
			ReplicationFactor: 1,
		},
	)
}
