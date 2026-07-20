package application

import (
	"context"
	"subscription-service/internal/subscription/domain"
	"subscription-service/internal/subscription/infrastructure"

	"github.com/jackc/pgx/v5"
)

// TransactionStarter abstracts the start of a database transaction.
// This interface is used to allow mocking in tests.
type TransactionStarter interface {
	BeginTx(ctx context.Context, opts pgx.TxOptions) (pgx.Tx, error)
}

type PaymentGateway interface {
	// CreatePayment returns (transactionID, redirectURL, error).
	CreatePayment(ctx context.Context, userID string, amount int64, description string, metadata map[string]string) (transactionID string, redirectURL string, err error)
	// ConfirmPayment is called when the webhook arrives; returns (success, transactionID, error).
	ConfirmPayment(payload []byte, signature string) error
}

type NotificationService interface {
	SendEmail(ctx context.Context, to, subject, body string) error
	SendSMS(ctx context.Context, to, message string) error
	SendPush(ctx context.Context, userID, title, body string) error
}

// EventPublisher is the port for publishing Plan domain events.
type EventPublisher interface {
	PublishSubscriptionEvents(ctx context.Context, tx pgx.Tx, events ...domain.DomainEvent) error
}

// PlanReader defines the minimal contract for reading plan data.
// This is a PORT (output port)
type PlanReader interface {
	// ListByRoles returns plans that are active and match the given roles.
	// Returns only the data needed for the subscription context (read-only).
	ListByRoles(ctx context.Context, roles []string) ([]*infrastructure.PlanView, error)
	GetByID(ctx context.Context, id int64) (*infrastructure.PlanView, error)
}
