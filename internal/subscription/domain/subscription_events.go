package domain

import (
	"fmt"
	"time"
)

// DomainEvent is the base interface for all domain events.
type DomainEvent interface {
	EventType() string
	AggregateID() string
	OccurredAt() time.Time
}

// BaseEvent provides common fields for all domain events.
type BaseEvent struct {
	occurredAt time.Time
}

func (e BaseEvent) OccurredAt() time.Time {
	return e.occurredAt
}

// SubscriptionPurchased event
type SubscriptionPurchased struct {
	BaseEvent
	subscriptionID int64
	userID         string
	planID         int64
	amount         int64
}

func NewSubscriptionPurchasedEvent(subscriptionID int64, userID string, planID int64, amount int64) *SubscriptionPurchased {
	return &SubscriptionPurchased{
		BaseEvent:      BaseEvent{occurredAt: time.Now()},
		subscriptionID: subscriptionID,
		userID:         userID,
		planID:         planID,
		amount:         amount,
	}
}

func (e *SubscriptionPurchased) EventType() string {
	return "subscription.purchased"
}

func (e *SubscriptionPurchased) AggregateID() string {
	return fmt.Sprintf("%d", e.subscriptionID)
}

func (e *SubscriptionPurchased) SubscriptionID() int64 {
	return e.subscriptionID
}

func (e *SubscriptionPurchased) UserID() string {
	return e.userID
}

func (e *SubscriptionPurchased) PlanID() int64 {
	return e.planID
}

func (e *SubscriptionPurchased) Amount() int64 {
	return e.amount
}

// SubscriptionRenewed event
type SubscriptionRenewed struct {
	BaseEvent
	subscriptionID  int64
	newEndDate      time.Time
	amount          int64
	discountApplied int
}

func NewSubscriptionRenewedEvent(subscriptionID int64, newEndDate time.Time, amount int64, discountApplied int) *SubscriptionRenewed {
	return &SubscriptionRenewed{
		BaseEvent:       BaseEvent{occurredAt: time.Now()},
		subscriptionID:  subscriptionID,
		newEndDate:      newEndDate,
		amount:          amount,
		discountApplied: discountApplied,
	}
}

func (e *SubscriptionRenewed) EventType() string {
	return "subscription.renewed"
}

func (e *SubscriptionRenewed) AggregateID() string {
	return fmt.Sprintf("%d", e.subscriptionID)
}

func (e *SubscriptionRenewed) SubscriptionID() int64 {
	return e.subscriptionID
}

func (e *SubscriptionRenewed) Amount() int64 {
	return e.amount
}

func (e *SubscriptionRenewed) DiscountApplied() int {
	return e.discountApplied
}

// AutoRenewalDisabled event
type AutoRenewalDisabled struct {
	BaseEvent
	subscriptionID int64
	reason         string
}

func NewAutoRenewalDisabledEvent(subscriptionID int64, reason string) *AutoRenewalDisabled {
	return &AutoRenewalDisabled{
		BaseEvent:      BaseEvent{occurredAt: time.Now()},
		subscriptionID: subscriptionID,
		reason:         reason,
	}
}

func (e *AutoRenewalDisabled) EventType() string {
	return "subscription.auto_renewal_disabled"
}

func (e *AutoRenewalDisabled) AggregateID() string {
	return fmt.Sprintf("%d", e.subscriptionID)
}

func (e *AutoRenewalDisabled) SubscriptionID() int64 {
	return e.subscriptionID
}

func (e *AutoRenewalDisabled) Reason() string {
	return e.reason
}

// SubscriptionExpired event
type SubscriptionExpired struct {
	BaseEvent
	subscriptionID int64
}

func NewSubscriptionExpiredEvent(subscriptionID int64) *SubscriptionExpired {
	return &SubscriptionExpired{
		BaseEvent:      BaseEvent{occurredAt: time.Now()},
		subscriptionID: subscriptionID,
	}
}

func (e *SubscriptionExpired) EventType() string {
	return "subscription.expired"
}

func (e *SubscriptionExpired) AggregateID() string {
	return fmt.Sprintf("%d", e.subscriptionID)
}

func (e *SubscriptionExpired) SubscriptionID() int64 {
	return e.subscriptionID
}

// SubscriptionCancelled event
type SubscriptionCancelled struct {
	BaseEvent
	subscriptionID int64
}

func NewSubscriptionCancelledEvent(subscriptionID int64) *SubscriptionCancelled {
	return &SubscriptionCancelled{
		BaseEvent:      BaseEvent{occurredAt: time.Now()},
		subscriptionID: subscriptionID,
	}
}

func (e *SubscriptionCancelled) EventType() string {
	return "subscription.cancelled"
}

func (e *SubscriptionCancelled) AggregateID() string {
	return fmt.Sprintf("%d", e.subscriptionID)
}

func (e *SubscriptionCancelled) SubscriptionID() int64 {
	return e.subscriptionID
}
