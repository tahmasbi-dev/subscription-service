package domain

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

type ListFilters struct {
	UserID string
	Status SubscriptionStatus
	PlanID int64
	Offset int
	Limit  int
}

// Repository defines the persistence contract for Subscription aggregates.
type Repository interface {
	// Save inserts or updates a subscription.
	Save(ctx context.Context, tx pgx.Tx, sub *Subscription) (*Subscription, error)

	// GetByID retrieves a subscription by its ID.
	GetByID(ctx context.Context, id string) (*Subscription, error)

	// GetActiveByUserID retrieves the currently active subscription for a user.
	// Returns nil if no active subscription exists.
	GetActiveByUserID(ctx context.Context, userID string) (*Subscription, error)

	// GetLatestByUserID retrieves the most recent subscription for a user (active or not).
	GetLatestByUserID(ctx context.Context, userID string) (*Subscription, error)

	// ListByStatusAndEndDate retrieves subscriptions with a specific status and end date.
	ListByStatusAndEndDate(ctx context.Context, status SubscriptionStatus, endDate time.Time) ([]*Subscription, error)

	// ListExpiringInDays retrieves active subscriptions that expire in exactly the given number of days.
	ListExpiringInDays(ctx context.Context, days int) ([]*Subscription, error)

	// ListAutoRenewDue retrieves active subscriptions with auto-renew enabled that expire within the next 24 hours.
	ListAutoRenewDue(ctx context.Context) ([]*Subscription, error)

	ListSubscriptions(ctx context.Context, filters ListFilters) ([]*Subscription, int64, error)

	ListPendingOlderThan(ctx context.Context, cutoff time.Time) ([]*Subscription, error)
}
