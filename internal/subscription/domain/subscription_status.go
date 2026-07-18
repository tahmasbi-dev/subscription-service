package domain

import "fmt"

type SubscriptionStatus string

const (
	StatusPending   SubscriptionStatus = "pending"
	StatusActive    SubscriptionStatus = "active"
	StatusExpired   SubscriptionStatus = "expired"
	StatusCancelled SubscriptionStatus = "cancelled"
)

var AllowedStatuses = map[SubscriptionStatus]bool{
	StatusPending:   true,
	StatusActive:    true,
	StatusExpired:   true,
	StatusCancelled: true,
}

func (s SubscriptionStatus) IsValid() bool {
	return AllowedStatuses[s]
}

func (s SubscriptionStatus) String() string {
	return string(s)
}

func ParseSubscriptionStatus(value string) (SubscriptionStatus, error) {
	s := SubscriptionStatus(value)
	if !s.IsValid() {
		return "", fmt.Errorf("invalid subscription status: %q", value)
	}
	return s, nil
}

func (s SubscriptionStatus) IsActive() bool {
	return s == StatusActive
}

func (s SubscriptionStatus) IsTerminal() bool {
	return s == StatusExpired || s == StatusCancelled
}

func (s SubscriptionStatus) CanTransitionTo(target SubscriptionStatus) bool {
	if s.IsTerminal() {
		return false
	}
	switch s {
	case StatusPending:
		return target == StatusActive || target == StatusExpired || target == StatusCancelled
	case StatusActive:
		return target == StatusActive || // renewal keeps active
			target == StatusExpired ||
			target == StatusCancelled
	default:
		return false
	}
}
