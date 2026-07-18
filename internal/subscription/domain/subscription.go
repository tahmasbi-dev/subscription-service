package domain

import (
	"fmt"
	"time"
)

// Subscription is the aggregate root for user subscriptions.
type Subscription struct {
	ID               string
	UserID           string
	PlanID           int64
	Status           SubscriptionStatus
	StartDate        time.Time
	EndDate          time.Time
	AutoRenewEnabled bool
	RenewalCount     int
	LastRenewalDate  time.Time
	PaymentAmount    int64
	DiscountApplied  int
	CancelledAt      *time.Time
	CreatedAt        time.Time
	UpdatedAt        time.Time
	events           []DomainEvent
}

// NewSubscription creates a pending subscription (before payment).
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
func (s *Subscription) SetID(id string) {
	s.ID = id
}

// Activate confirms payment and activates the subscription.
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
	s.EndDate = now.AddDate(0, 0, duration.Days)
	s.PaymentAmount = paymentAmount
	s.DiscountApplied = 0
	s.UpdatedAt = now

	s.AddEvent(NewSubscriptionPurchasedEvent(s.ID, s.UserID, s.PlanID, paymentAmount))
	return nil
}

// Renew extends the subscription based on the plan duration.
// The new end date is calculated from the existing end date (not from now).
func (s *Subscription) Renew(duration Duration, paymentAmount int64, discountPercent int) error {
	if s.Status != StatusActive {
		return ErrSubscriptionNotActive
	}
	if time.Now().After(s.EndDate) {
		return ErrCannotRenewExpired
	}

	newEndDate := s.EndDate.AddDate(0, 0, duration.Days)

	s.Status = StatusActive // remains active
	s.EndDate = newEndDate
	s.RenewalCount++
	s.LastRenewalDate = time.Now()
	s.PaymentAmount = paymentAmount
	s.DiscountApplied = discountPercent
	s.UpdatedAt = time.Now()

	s.AddEvent(NewSubscriptionRenewedEvent(s.ID, newEndDate, paymentAmount, discountPercent))
	return nil
}

// IsEligibleForRenewalDiscount checks if the subscription is within the 7-day window.
func (s *Subscription) IsEligibleForRenewalDiscount(now time.Time) bool {
	if s.Status != StatusActive {
		return false
	}
	if now.After(s.EndDate) {
		return false
	}
	diffHours := s.EndDate.Sub(now).Hours()
	return diffHours > 0 && diffHours <= 7*24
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
	s.AddEvent(NewAutoRenewalDisabledEvent(s.ID, reason))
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
	return nil
}

// MarkExpired transitions the subscription to expired status.
func (s *Subscription) MarkExpired() error {
	if s.Status == StatusExpired {
		return nil // already expired
	}
	if s.Status == StatusPending || s.Status == StatusCancelled {
		return ErrInvalidStatusTransition
	}

	s.Status = StatusExpired
	s.UpdatedAt = time.Now()
	s.AddEvent(NewSubscriptionExpiredEvent(s.ID))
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
		return nil // already cancelled
	}
	if s.Status != StatusActive {
		return ErrInvalidStatusTransition
	}

	now := time.Now()
	s.Status = StatusCancelled
	s.CancelledAt = &now
	s.UpdatedAt = now
	s.AddEvent(NewSubscriptionCancelledEvent(s.ID))
	return nil
}

// ------------------------------------------------------------------------
// Domain Event handling
// ------------------------------------------------------------------------

func (s *Subscription) AddEvent(event DomainEvent) {
	s.events = append(s.events, event)
}

// PullEvents returns all pending events and clears the internal list.
func (s *Subscription) PullEvents() []DomainEvent {
	events := s.events
	s.events = []DomainEvent{}
	return events
}
