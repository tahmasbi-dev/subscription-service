package domain

import (
	"fmt"
	"time"
)

// Subscription is the aggregate root for user subscriptions.
// It manages the lifecycle of a subscription including purchase, activation,
// renewal, expiry, and auto-renewal settings.
type Subscription struct {
	ID               int64
	UserID           string
	PlanID           int64
	Status           SubscriptionStatus
	StartDate        time.Time
	EndDate          time.Time
	AutoRenewEnabled bool
	RenewalCount     int
	LastRenewalDate  time.Time
	PaymentAmount    int64 // in smallest currency unit (e.g., IRR)
	DiscountApplied  int   // percentage (0-100)
	CancelledAt      *time.Time
	CreatedAt        time.Time
	UpdatedAt        time.Time
	events           []DomainEvent
}

// NewSubscription creates a new pending subscription.
// This is called before the user completes payment.
func NewSubscription(userID string, planID int64, autoRenewEnabled bool) (*Subscription, error) {
	if userID == "" {
		return nil, fmt.Errorf("user ID cannot be empty")
	}
	if planID <= 0 {
		return nil, fmt.Errorf("plan ID must be positive")
	}

	now := time.Now()
	return &Subscription{
		UserID:           userID,
		PlanID:           planID,
		Status:           StatusPending,
		AutoRenewEnabled: autoRenewEnabled,
		RenewalCount:     0,
		CreatedAt:        now,
		UpdatedAt:        now,
		events:           []DomainEvent{},
	}, nil
}

// SetID sets the aggregate ID (called by repository after insert).
func (s *Subscription) SetID(id int64) {
	s.ID = id
}

// Activate confirms the purchase and activates the subscription.
func (s *Subscription) Activate(duration Duration, paymentAmount int64) error {
	if s.Status != StatusPending {
		return fmt.Errorf("subscription must be pending to activate, current status: %s", s.Status)
	}
	if paymentAmount <= 0 {
		return ErrPaymentAmountRequired
	}

	now := time.Now()
	s.Status = StatusActive
	s.StartDate = now
	s.EndDate = now.AddDate(0, 0, duration.Day())
	s.PaymentAmount = paymentAmount
	s.DiscountApplied = 0
	s.UpdatedAt = now

	s.addEvent(NewSubscriptionPurchasedEvent(s.ID, s.UserID, s.PlanID, paymentAmount))
	return nil
}

// Renew extends the subscription based on the plan duration.
// The new end date is calculated from the existing end date (not from now).
// If discount is provided, it applies to the renewal price.
func (s *Subscription) Renew(duration Duration, paymentAmount int64, discountPercent int) error {
	if s.Status != StatusActive {
		return ErrSubscriptionNotActive
	}
	if time.Now().After(s.EndDate) {
		return ErrCannotRenewExpired
	}

	// New end date = existing end date + duration.
	newEndDate := s.EndDate.AddDate(0, 0, duration.Day())

	s.Status = StatusActive // remains active
	s.EndDate = newEndDate
	s.RenewalCount++
	s.LastRenewalDate = time.Now()
	s.PaymentAmount = paymentAmount
	s.DiscountApplied = discountPercent
	s.UpdatedAt = time.Now()

	s.addEvent(NewSubscriptionRenewedEvent(s.ID, newEndDate, paymentAmount, discountPercent))
	return nil
}

// IsEligibleForRenewalDiscount checks if the subscription is within the
// 7-day window before expiry.
func (s *Subscription) IsEligibleForRenewalDiscount(now time.Time) bool {
	if s.Status != StatusActive {
		return false
	}
	if now.After(s.EndDate) {
		return false
	}
	// Within 7 days before expiry.
	diffHours := s.EndDate.Sub(now).Hours()
	return diffHours <= 7*24 && diffHours > 0
}

// DisableAutoRenew turns off automatic renewal.
func (s *Subscription) DisableAutoRenew(reason string) error {
	if s.Status != StatusActive {
		return ErrSubscriptionNotActive
	}
	if !s.AutoRenewEnabled {
		return ErrAutoRenewAlreadyDisabled
	}

	s.AutoRenewEnabled = false
	s.UpdatedAt = time.Now()

	s.addEvent(NewAutoRenewalDisabledEvent(s.ID, reason))
	return nil
}

// EnableAutoRenew turns on automatic renewal.
func (s *Subscription) EnableAutoRenew() error {
	if s.Status != StatusActive {
		return ErrSubscriptionNotActive
	}
	if s.AutoRenewEnabled {
		return ErrAutoRenewAlreadyEnabled
	}

	s.AutoRenewEnabled = true
	s.UpdatedAt = time.Now()
	// No event required for enabling, but we could add one if needed.
	return nil
}

// MarkExpired transitions the subscription to expired status.
func (s *Subscription) MarkExpired() error {
	if s.Status == StatusExpired {
		return nil // already expired, no-op
	}
	if s.Status == StatusPending || s.Status == StatusCancelled {
		return ErrInvalidStatusTransition
	}

	s.Status = StatusExpired
	s.UpdatedAt = time.Now()

	s.addEvent(NewSubscriptionExpiredEvent(s.ID))
	return nil
}

// Cancel manually cancels an active subscription.
func (s *Subscription) Cancel() error {
	if s.Status == StatusExpired {
		return ErrCannotCancelExpired
	}
	if s.Status == StatusPending {
		return ErrCannotCancelPending
	}
	if s.Status == StatusCancelled {
		return nil // already cancelled, no-op
	}
	if s.Status != StatusActive {
		return ErrInvalidStatusTransition
	}

	now := time.Now()
	s.Status = StatusCancelled
	s.CancelledAt = &now
	s.UpdatedAt = now

	s.addEvent(NewSubscriptionCancelledEvent(s.ID))
	return nil
}

// ------------------------------------------------------------------------
// Domain Event handling
// ------------------------------------------------------------------------

func (s *Subscription) addEvent(event DomainEvent) {
	s.events = append(s.events, event)
}

// PullEvents returns all pending events and clears the internal list.
func (s *Subscription) PullEvents() []DomainEvent {
	events := s.events
	s.events = []DomainEvent{}
	return events
}
