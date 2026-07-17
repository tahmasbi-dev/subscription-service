package domain

import "fmt"

// SubscriptionStatus represents the lifecycle state of a subscription.
type SubscriptionStatus string

const (
	StatusPending   SubscriptionStatus = "pending"   // awaiting payment confirmation
	StatusActive    SubscriptionStatus = "active"    // fully active and valid
	StatusExpired   SubscriptionStatus = "expired"   // past the end date
	StatusCancelled SubscriptionStatus = "cancelled" // manually cancelled before expiry
)

// AllowedStatuses is a helper for validation.
var AllowedStatuses = map[SubscriptionStatus]bool{
	StatusPending:   true,
	StatusActive:    true,
	StatusExpired:   true,
	StatusCancelled: true,
}

// IsValid checks if the status is one of the allowed values.
func (s SubscriptionStatus) IsValid() bool {
	return AllowedStatuses[s]
}

// String returns the string representation.
func (s SubscriptionStatus) String() string {
	return string(s)
}

// ParseSubscriptionStatus converts a string to SubscriptionStatus with validation.
func ParseSubscriptionStatus(value string) (SubscriptionStatus, error) {
	s := SubscriptionStatus(value)
	if !s.IsValid() {
		return "", fmt.Errorf("invalid subscription status: %q", value)
	}
	return s, nil
}

// IsActive returns true if the status is active.
func (s SubscriptionStatus) IsActive() bool {
	return s == StatusActive
}

// IsTerminal returns true if the status is final (cannot transition to another state).
func (s SubscriptionStatus) IsTerminal() bool {
	return s == StatusExpired || s == StatusCancelled
}

// CanTransitionTo checks if moving from the current status to the target status is allowed.
func (s SubscriptionStatus) CanTransitionTo(target SubscriptionStatus) bool {
	// Terminal states cannot transition anywhere.
	if s.IsTerminal() {
		return false
	}

	switch s {
	case StatusPending:
		return target == StatusActive || target == StatusExpired || target == StatusCancelled
	case StatusActive:
		return target == StatusActive || // Renewal keeps status active
			target == StatusExpired ||
			target == StatusCancelled
	default:
		return false
	}
}
