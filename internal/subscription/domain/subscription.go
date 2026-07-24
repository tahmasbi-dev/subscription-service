package domain

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Subscription is the aggregate root for user subscriptions.
type Subscription struct {
	ID                   string
	UserID               string
	PlanID               int64
	Status               SubscriptionStatus
	StartDate            time.Time
	EndDate              time.Time
	AutoRenewEnabled     bool
	RenewalCount         int
	LastRenewalDate      time.Time
	PaymentAmount        int64
	PaymentTransactionID string
	DiscountApplied      int
	CancelledAt          *time.Time
	CreatedAt            time.Time
	UpdatedAt            time.Time
	events               []DomainEvent
}

// NewSubscription creates a pending subscription (before payment).
func NewSubscription(userID string, planID int64, autoRenewEnabled bool) (*Subscription, error) {
	if userID == "" {
		return nil, ErrInvalidUserID
	}
	if planID <= 0 {
		return nil, ErrInvalidPlanID
	}
	now := time.Now()
	return &Subscription{
		ID:               uuid.New().String(), // generate here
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

// SetPaymentTransactionID sets the payment transaction ID (called after payment creation).
func (s *Subscription) SetPaymentTransactionID(txID string) {
	s.PaymentTransactionID = txID
	s.UpdatedAt = time.Now()
}

// MarkAsFailed transitions a pending subscription to cancelled.
func (s *Subscription) MarkAsFailed(reason string) error {
	if s.Status != StatusPending {
		return fmt.Errorf("only pending subscriptions can be marked as failed")
	}
	s.Status = StatusCancelled
	s.UpdatedAt = time.Now()
	s.AddEvent(NewSubscriptionFailedEvent(s.ID, reason))
	return nil
}

// SetID sets the aggregate ID (called by repository after insert).
func (s *Subscription) SetID(id string) {
	s.ID = id
}

func (s *Subscription) Activate(duration Duration, paymentAmount int64) error {
	if s.Status != StatusPending {
		return ErrInvalidSubscriptionStatus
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
	s.PaymentTransactionID = "" // clear after activation
	s.UpdatedAt = now

	s.AddEvent(NewSubscriptionPurchasedEvent(s.ID, s.UserID, s.PlanID, paymentAmount))
	return nil
}

func (s *Subscription) Renew(duration Duration, paymentAmount int64, discountPercent int) error {
	if s.Status != StatusActive {
		return ErrSubscriptionNotActive
	}
	if time.Now().After(s.EndDate) {
		return ErrCannotRenewExpired
	}

	newEndDate := s.EndDate.AddDate(0, 0, duration.Days)
	s.EndDate = newEndDate
	s.RenewalCount++
	s.LastRenewalDate = time.Now()
	s.PaymentAmount = paymentAmount
	s.DiscountApplied = discountPercent
	s.PaymentTransactionID = "" // clear after renewal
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

// AdminActivate activates a subscription with admin-specified dates and payment details.
// This bypasses the standard purchase flow.
func (s *Subscription) AdminActivate(duration Duration, startDate, endDate time.Time, paymentAmount int64, discountApplied int) error {
	if s.Status != StatusPending {
		return ErrInvalidSubscriptionStatus
	}
	if paymentAmount <= 0 {
		return ErrPaymentAmountRequired
	}
	if endDate.Before(startDate) || endDate.Equal(startDate) {
		return ErrInvalidEndDate
	}
	// Optionally validate that duration matches (startDate + duration == endDate)? Not required for admin.

	s.Status = StatusActive
	s.StartDate = startDate
	s.EndDate = endDate
	s.PaymentAmount = paymentAmount
	s.DiscountApplied = discountApplied
	s.UpdatedAt = time.Now()

	s.AddEvent(NewSubscriptionAdminCreatedEvent(s.ID, s.UserID, s.PlanID, paymentAmount, discountApplied))
	return nil
}

// AdminExtend extends the subscription by the given number of days.
func (s *Subscription) AdminExtend(days int, updatedBy string) error {
	if s.Status != StatusActive {
		return ErrSubscriptionNotActive
	}
	if days <= 0 {
		return ErrInvalidDuration
	}
	s.EndDate = s.EndDate.AddDate(0, 0, days)
	s.UpdatedAt = time.Now()
	s.AddEvent(NewSubscriptionExtendedEvent(s.ID, days, updatedBy))
	return nil
}

// AdminUpdatePlan changes the plan ID.
func (s *Subscription) AdminUpdatePlan(planID int64, updatedBy string) error {
	if s.Status != StatusActive && s.Status != StatusPending {
		return ErrSubscriptionNotActive
	}
	s.PlanID = planID
	s.UpdatedAt = time.Now()
	// Optionally add event? We'll add a generic AdminUpdated event.
	s.AddEvent(NewSubscriptionAdminUpdatedEvent(s.ID, updatedBy))
	return nil
}

// AdminUpdateDates allows admin to modify start/end dates.
func (s *Subscription) AdminUpdateDates(startDate, endDate time.Time, updatedBy string) error {
	if s.Status != StatusActive {
		return ErrSubscriptionNotActive
	}
	if endDate.Before(startDate) || endDate.Equal(startDate) {
		return ErrInvalidEndDate
	}
	s.StartDate = startDate
	s.EndDate = endDate
	s.UpdatedAt = time.Now()
	s.AddEvent(NewSubscriptionAdminUpdatedEvent(s.ID, updatedBy))
	return nil
}

// AdminUpdatePayment updates payment amount and discount.
func (s *Subscription) AdminUpdatePayment(paymentAmount int64, discountApplied int, updatedBy string) error {
	if s.Status != StatusActive {
		return ErrSubscriptionNotActive
	}
	if paymentAmount <= 0 {
		return ErrPaymentAmountRequired
	}
	s.PaymentAmount = paymentAmount
	s.DiscountApplied = discountApplied
	s.UpdatedAt = time.Now()
	s.AddEvent(NewSubscriptionAdminUpdatedEvent(s.ID, updatedBy))
	return nil
}

// AdminUpdateAutoRenew toggles auto-renew.
func (s *Subscription) AdminUpdateAutoRenew(enabled bool, updatedBy string) error {
	if s.Status != StatusActive {
		return ErrSubscriptionNotActive
	}
	s.AutoRenewEnabled = enabled
	s.UpdatedAt = time.Now()
	s.AddEvent(NewSubscriptionAdminUpdatedEvent(s.ID, updatedBy))
	return nil
}

// AddReminderEvent adds an expiring reminder event without changing subscription state.
func (s *Subscription) AddReminderEvent(daysRemaining int, planTitle string, discount int) {
	s.AddEvent(NewSubscriptionExpiringReminderEvent(s.ID, s.UserID, daysRemaining, planTitle, discount))
}

// Domain Event handling

func (s *Subscription) AddEvent(event DomainEvent) {
	s.events = append(s.events, event)
}

// PullEvents returns all pending events and clears the internal list.
func (s *Subscription) PullEvents() []DomainEvent {
	events := s.events
	s.events = []DomainEvent{}
	return events
}
