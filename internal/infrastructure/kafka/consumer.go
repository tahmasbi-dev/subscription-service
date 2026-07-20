package kafka

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"subscription-service/internal/subscription/application"

	"github.com/segmentio/kafka-go"
)

type PaymentEvent struct {
	EventType      string `json:"event_type"` // "payment_completed"
	SubscriptionID string `json:"subscription_id"`
	TransactionID  string `json:"transaction_id"`
	Amount         int64  `json:"amount"`
	Status         string `json:"status"` // "success", "failed"
}

type PaymentConsumer struct {
	reader         *kafka.Reader
	confirmHandler *application.ConfirmPaymentHandler
	logger         *slog.Logger
	stopCh         chan struct{}
}

func NewPaymentConsumer(
	brokers []string,
	topic string,
	groupID string,
	confirmHandler *application.ConfirmPaymentHandler,
	logger *slog.Logger,
) *PaymentConsumer {
	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers:        brokers,
		Topic:          topic,
		GroupID:        groupID,
		MinBytes:       10e3,
		MaxBytes:       10e6,
		MaxWait:        1 * time.Second,
		CommitInterval: 0, // prevent auto commit after read, we do it manually at handleMessage
	})
	return &PaymentConsumer{
		reader:         reader,
		confirmHandler: confirmHandler,
		logger:         logger,
		stopCh:         make(chan struct{}),
	}
}

func (c *PaymentConsumer) Start(ctx context.Context) {
	c.logger.Info("starting payment consumer", "topic", c.reader.Config().Topic)
	for {
		select {
		case <-c.stopCh:
			c.logger.Info("stopping payment consumer")
			return
		case <-ctx.Done():
			c.logger.Info("context cancelled, stopping payment consumer")
			return
		default:
			msg, err := c.reader.ReadMessage(ctx)
			if err != nil {
				c.logger.Error("failed to read message", "error", err)
				continue
			}
			c.handleMessage(ctx, msg)
		}
	}
}

func (c *PaymentConsumer) handleMessage(ctx context.Context, msg kafka.Message) {
	var event PaymentEvent
	if err := json.Unmarshal(msg.Value, &event); err != nil {
		c.logger.Error("failed to unmarshal payment event", "error", err, "key", string(msg.Key))
		return
	}

	if event.EventType != "payment_completed" {
		c.logger.Debug("ignoring non-completed event", "event_type", event.EventType)
		return
	}

	if event.Status != "success" {
		c.logger.Warn("payment not successful", "status", event.Status)
		// Optionally handle failed payment event.
		return
	}

	cmd := application.ConfirmPaymentCommand{
		SubscriptionID: event.SubscriptionID,
		TransactionID:  event.TransactionID,
		Amount:         event.Amount,
	}
	if err := c.confirmHandler.Handle(ctx, cmd); err != nil {
		c.logger.Error("failed to activate subscription", "error", err)
		// Do NOT commit offset – it will be retried
		return
	}

	// Commit offset only on success
	if err := c.reader.CommitMessages(ctx, msg); err != nil {
		c.logger.Error("failed to commit offset", "error", err)
	}
}

func (c *PaymentConsumer) Stop() {
	close(c.stopCh)
	c.reader.Close()
}
