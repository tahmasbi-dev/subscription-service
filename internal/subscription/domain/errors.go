package domain

import "errors"

// Sentinel errors for Subscription aggregate
var (
	ErrSubscriptionNotFound      = errors.New("subscription not found")
	ErrInvalidSubscriptionStatus = errors.New("invalid subscription status")
	ErrInvalidStatusTransition   = errors.New("invalid status transition")
	ErrSubscriptionAlreadyActive = errors.New("user already has an active subscription")
	ErrSubscriptionNotActive     = errors.New("subscription is not active")
	ErrSubscriptionExpired       = errors.New("subscription has already expired")
	ErrCannotRenewExpired        = errors.New("cannot renew an expired subscription")
	ErrNotInRenewalWindow        = errors.New("renewal discount window has not started or has passed")
	ErrAutoRenewAlreadyDisabled  = errors.New("auto-renew is already disabled")
	ErrAutoRenewAlreadyEnabled   = errors.New("auto-renew is already enabled")
	ErrInvalidDuration           = errors.New("duration must be greater than zero")
	ErrInvalidEndDate            = errors.New("end date must be after start date")
	ErrPaymentAmountRequired     = errors.New("payment amount is required for activation")
	ErrCannotCancelExpired       = errors.New("cannot cancel an already expired subscription")
	ErrCannotCancelPending       = errors.New("cannot cancel a pending subscription")
)
