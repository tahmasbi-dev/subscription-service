package domain

import "errors"

var (
	// Subscription errors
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
	ErrNoPaymentMethod           = errors.New("no payment method found")
	ErrInsufficientBalance       = errors.New("insufficient balance")
	ErrPlanInactive              = errors.New("plan is inactive or deleted")
	ErrNoActiveSubscription      = errors.New("no active subscription found")
	ErrDiscountWindowExpired     = errors.New("discount window has expired")
	ErrInvalidUserID             = errors.New("invalid user id")
	ErrUnthorized                = errors.New("unathorized")
	ErrInvalidInput              = errors.New("invalid input")
	ErrInvalidSubscriptionID     = errors.New("invalid subscription id")
	ErrPlanNotActivated          = errors.New("plan is not activated")
	ErrPlanNotFound              = errors.New("plan not found")
	ErrInvalidPlanID             = errors.New("invalid plan id")
)
