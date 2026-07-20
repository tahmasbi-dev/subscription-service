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

// SubscriptionAdminCreated is emitted when an admin creates a subscription for a user.
type SubscriptionAdminCreated struct {
	BaseEvent
	subscriptionID  string
	userID          string
	planID          int64
	amount          int64
	discountApplied int
}

// NewSubscriptionAdminCreatedEvent creates a new SubscriptionAdminCreated event.
func NewSubscriptionAdminCreatedEvent(subscriptionID, userID string, planID int64, amount int64, discountApplied int) *SubscriptionAdminCreated {
	return &SubscriptionAdminCreated{
		BaseEvent:       BaseEvent{occurredAt: time.Now()},
		subscriptionID:  subscriptionID,
		userID:          userID,
		planID:          planID,
		amount:          amount,
		discountApplied: discountApplied,
	}
}

func (e *SubscriptionAdminCreated) EventType() string {
	return "subscription.admin_created"
}

func (e *SubscriptionAdminCreated) AggregateID() string {
	return e.subscriptionID
}

func (e *SubscriptionAdminCreated) SubscriptionID() string {
	return e.subscriptionID
}

func (e *SubscriptionAdminCreated) UserID() string {
	return e.userID
}

func (e *SubscriptionAdminCreated) PlanID() int64 {
	return e.planID
}

func (e *SubscriptionAdminCreated) Amount() int64 {
	return e.amount
}

func (e *SubscriptionAdminCreated) DiscountApplied() int {
	return e.discountApplied
}

// SubscriptionExtended is emitted when an admin extends a subscription's end date.
type SubscriptionExtended struct {
	BaseEvent
	subscriptionID string
	days           int
	updatedBy      string
}

// NewSubscriptionExtendedEvent creates a new SubscriptionExtended event.
func NewSubscriptionExtendedEvent(subscriptionID string, days int, updatedBy string) *SubscriptionExtended {
	return &SubscriptionExtended{
		BaseEvent:      BaseEvent{occurredAt: time.Now()},
		subscriptionID: subscriptionID,
		days:           days,
		updatedBy:      updatedBy,
	}
}

func (e *SubscriptionExtended) EventType() string {
	return "subscription.extended"
}

func (e *SubscriptionExtended) AggregateID() string {
	return e.subscriptionID
}

func (e *SubscriptionExtended) SubscriptionID() string {
	return e.subscriptionID
}

func (e *SubscriptionExtended) Days() int {
	return e.days
}

func (e *SubscriptionExtended) UpdatedBy() string {
	return e.updatedBy
}

// SubscriptionAdminUpdated is a generic event emitted when an admin updates any
// field of a subscription (plan, dates, payment, auto-renew, etc.).
type SubscriptionAdminUpdated struct {
	BaseEvent
	subscriptionID string
	updatedBy      string
}

// NewSubscriptionAdminUpdatedEvent creates a new SubscriptionAdminUpdated event.
func NewSubscriptionAdminUpdatedEvent(subscriptionID, updatedBy string) *SubscriptionAdminUpdated {
	return &SubscriptionAdminUpdated{
		BaseEvent:      BaseEvent{occurredAt: time.Now()},
		subscriptionID: subscriptionID,
		updatedBy:      updatedBy,
	}
}

func (e *SubscriptionAdminUpdated) EventType() string {
	return "subscription.admin_updated"
}

func (e *SubscriptionAdminUpdated) AggregateID() string {
	return e.subscriptionID
}

func (e *SubscriptionAdminUpdated) SubscriptionID() string {
	return e.subscriptionID
}

func (e *SubscriptionAdminUpdated) UpdatedBy() string {
	return e.updatedBy
}

type SubscriptionFailed struct {
	BaseEvent
	subscriptionID string
	reason         string
}

func NewSubscriptionFailedEvent(subscriptionID, reason string) *SubscriptionFailed {
	return &SubscriptionFailed{
		BaseEvent:      BaseEvent{occurredAt: time.Now()},
		subscriptionID: subscriptionID,
		reason:         reason,
	}
}

func (e *SubscriptionFailed) EventType() string   { return "subscription.failed" }
func (e *SubscriptionFailed) AggregateID() string { return e.subscriptionID }

// SubscriptionExpiringReminder is emitted when a subscription is about to expire.
type SubscriptionExpiringReminder struct {
	BaseEvent
	subscriptionID string
	userID         string
	daysRemaining  int
	planTitle      string
	discount       int
}

func NewSubscriptionExpiringReminderEvent(subscriptionID, userID string, daysRemaining int, planTitle string, discount int) *SubscriptionExpiringReminder {
	return &SubscriptionExpiringReminder{
		BaseEvent:      BaseEvent{occurredAt: time.Now()},
		subscriptionID: subscriptionID,
		userID:         userID,
		daysRemaining:  daysRemaining,
		planTitle:      planTitle,
		discount:       discount,
	}
}

func (e *SubscriptionExpiringReminder) EventType() string      { return "subscription.expiring_reminder" }
func (e *SubscriptionExpiringReminder) AggregateID() string    { return e.subscriptionID }
func (e *SubscriptionExpiringReminder) SubscriptionID() string { return e.subscriptionID }
func (e *SubscriptionExpiringReminder) UserID() string         { return e.userID }
func (e *SubscriptionExpiringReminder) DaysRemaining() int     { return e.daysRemaining }
func (e *SubscriptionExpiringReminder) PlanTitle() string      { return e.planTitle }
func (e *SubscriptionExpiringReminder) Discount() int          { return e.discount }
