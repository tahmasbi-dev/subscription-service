package application

import (
	"context"
	"database/sql"
)

type PaymentGateway interface {
	// CreatePayment returns (transactionID, redirectURL, error).
	CreatePayment(ctx context.Context, userID string, amount int64, description string, metadata map[string]string) (string, string, error)
	// ConfirmPayment is called when the webhook arrives; returns (success, transactionID, error).
	ConfirmPayment(payload []byte, signature string) error
}

type NotificationService interface {
	SendEmail(ctx context.Context, to, subject, body string) error
	SendSMS(ctx context.Context, to, message string) error
	SendPush(ctx context.Context, userID, title, body string) error
}

// EventPublisher is the port for publishing Subscription domain events.
type EventPublisher interface {
	PublishSubscriptionEvents(ctx context.Context, tx *sql.Tx, events ...interface{}) error
}
