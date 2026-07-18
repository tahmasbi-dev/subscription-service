package domain

import (
	"fmt"
	"time"
)

// DomainEvent interface (same as Plan)
type DomainEvent interface {
	EventType() string
	AggregateID() string
	OccurredAt() time.Time
}

type BaseEvent struct {
	occurredAt time.Time
}

func (e BaseEvent) OccurredAt() time.Time {
	return e.occurredAt
}

// SubscriptionPurchased data type
type SubscriptionPurchased struct {
	BaseEvent
	subscriptionID string
	userID         string
	planID         int64
	amount         int64
}

func NewSubscriptionPurchasedEvent(subscriptionID string, userID string, planID int64, amount int64) *SubscriptionPurchased {
	return &SubscriptionPurchased{
		BaseEvent:      BaseEvent{occurredAt: time.Now()},
		subscriptionID: subscriptionID,
		userID:         userID,
		planID:         planID,
		amount:         amount,
	}
}

func (e *SubscriptionPurchased) EventType() string      { return "subscription.purchased" }
func (e *SubscriptionPurchased) AggregateID() string    { return fmt.Sprintf("%s", e.subscriptionID) }
func (e *SubscriptionPurchased) SubscriptionID() string { return e.subscriptionID }
func (e *SubscriptionPurchased) UserID() string         { return e.userID }
func (e *SubscriptionPurchased) PlanID() int64          { return e.planID }
func (e *SubscriptionPurchased) Amount() int64          { return e.amount }

// SubscriptionRenewed data type
type SubscriptionRenewed struct {
	BaseEvent
	subscriptionID  string
	newEndDate      time.Time
	amount          int64
	discountApplied int
}

func NewSubscriptionRenewedEvent(subscriptionID string, newEndDate time.Time, amount int64, discountApplied int) *SubscriptionRenewed {
	return &SubscriptionRenewed{
		BaseEvent:       BaseEvent{occurredAt: time.Now()},
		subscriptionID:  subscriptionID,
		newEndDate:      newEndDate,
		amount:          amount,
		discountApplied: discountApplied,
	}
}

func (e *SubscriptionRenewed) EventType() string      { return "subscription.renewed" }
func (e *SubscriptionRenewed) AggregateID() string    { return fmt.Sprintf("%s", e.subscriptionID) }
func (e *SubscriptionRenewed) SubscriptionID() string { return e.subscriptionID }
func (e *SubscriptionRenewed) Amount() int64          { return e.amount }
func (e *SubscriptionRenewed) DiscountApplied() int   { return e.discountApplied }

// AutoRenewalDisabled data type
type AutoRenewalDisabled struct {
	BaseEvent
	subscriptionID string
	reason         string
}

func NewAutoRenewalDisabledEvent(subscriptionID string, reason string) *AutoRenewalDisabled {
	return &AutoRenewalDisabled{
		BaseEvent:      BaseEvent{occurredAt: time.Now()},
		subscriptionID: subscriptionID,
		reason:         reason,
	}
}

func (e *AutoRenewalDisabled) EventType() string      { return "subscription.auto_renewal_disabled" }
func (e *AutoRenewalDisabled) AggregateID() string    { return fmt.Sprintf("%s", e.subscriptionID) }
func (e *AutoRenewalDisabled) SubscriptionID() string { return e.subscriptionID }
func (e *AutoRenewalDisabled) Reason() string         { return e.reason }

// SubscriptionExpired data type
type SubscriptionExpired struct {
	BaseEvent
	subscriptionID string
}

func NewSubscriptionExpiredEvent(subscriptionID string) *SubscriptionExpired {
	return &SubscriptionExpired{
		BaseEvent:      BaseEvent{occurredAt: time.Now()},
		subscriptionID: subscriptionID,
	}
}

func (e *SubscriptionExpired) EventType() string      { return "subscription.expired" }
func (e *SubscriptionExpired) AggregateID() string    { return fmt.Sprintf("%s", e.subscriptionID) }
func (e *SubscriptionExpired) SubscriptionID() string { return e.subscriptionID }

// SubscriptionCancelled data type
type SubscriptionCancelled struct {
	BaseEvent
	subscriptionID string
}

func NewSubscriptionCancelledEvent(subscriptionID string) *SubscriptionCancelled {
	return &SubscriptionCancelled{
		BaseEvent:      BaseEvent{occurredAt: time.Now()},
		subscriptionID: subscriptionID,
	}
}

func (e *SubscriptionCancelled) EventType() string      { return "subscription.cancelled" }
func (e *SubscriptionCancelled) AggregateID() string    { return fmt.Sprintf("%s", e.subscriptionID) }
func (e *SubscriptionCancelled) SubscriptionID() string { return e.subscriptionID }
