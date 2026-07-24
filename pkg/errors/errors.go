package errors

const (
	// Plan Management Errors
	ErrInvalidPlanID          = "INVALID_PLAN_ID"
	ErrInvalidPlanType        = "INVALID_PLAN_TYPE"
	ErrPlanTitleEmpty         = "PLAN_TITLE_EMPTY"
	ErrPlanTitleTooShort      = "PLAN_TITLE_TOO_SHORT"
	ErrPlanTitleTooLong       = "PLAN_TITLE_TOO_LONG"
	ErrDuplicatePlanTitle     = "DUPLICATE_PLAN_TITLE"
	ErrPlanTypeNotSelected    = "PLAN_TYPE_NOT_SELECTED"
	ErrInvalidPrice           = "INVALID_PRICE"
	ErrNoRoleSelected         = "NO_ROLE_SELECTED"
	ErrInvalidDiscountPercent = "INVALID_DISCOUNT_PERCENT"
	ErrInvalidRole            = "INVALID_ROLE"
	ErrPlanNotFound           = "PLAN_NOT_FOUND"
	ErrPlanAlreadyDeactivated = "PLAN_ALREADY_DEACTIVATED"
	ErrPlanIsActive           = "PLAN_IS_ACTIVE"
	ErrPlanNotActivated       = "PLAN_NOT_ACTIVATED"
	ErrInvalidInput           = "INVALID_INPUT"
	ErrInvalidUserID          = "INVALID_USER_ID"
	ErrMissingTitle           = "MISSING_TITLE"
	ErrUnauthorized           = "UNAUTHORIZED"
	ErrMissingRolesParameter  = "MISSING_ROLES_PARAMETER"
	// Subscription Errors
	ErrNoPlanAvailable           = "NO_PLAN_AVAILABLE"
	ErrPlanFetchFailed           = "PLAN_FETCH_FAILED"
	ErrActiveSubscriptionExists  = "ACTIVE_SUBSCRIPTION_EXISTS"
	ErrInvalidPlanSelected       = "INVALID_PLAN_SELECTED"
	ErrNoActiveSubscription      = "NO_ACTIVE_SUBSCRIPTION"
	ErrNoSubscriptionHistory     = "NO_SUBSCRIPTION_HISTORY"
	ErrSubscriptionFetchFailed   = "SUBSCRIPTION_FETCH_FAILED"
	ErrInvalidExpiryDate         = "INVALID_EXPIRY_DATE"
	ErrSubscriptionsNotFound     = "SUBSCRIPTION_NOT_FOUND"
	ErrSubscriptionNotActive     = "SUBSCRIPTION_NOT_ACTIVE"
	ErrCannotRenewExpired        = "CANNOT_RENEW_EXPIRED"
	ErrInvalidEndDate            = "INVALID_END_DATE"
	ErrInvalidSubscriptionID     = "INVALID_SUBSCRIPTION_ID"
	ErrInvalidSubscriptionStatus = "INVALID_SUBSCRIPTION_STATUS"

	// Payment Errors
	ErrPaymentFailed             = "PAYMENT_FAILED"
	ErrPaymentCancelled          = "PAYMENT_CANCELLED"
	ErrPaymentGatewayUnavailable = "PAYMENT_GATEWAY_UNAVAILABLE"
	ErrPaymentGatewayTimeout     = "PAYMENT_GATEWAY_TIMEOUT"
	ErrNoPaymentMethod           = "NO_PAYMENT_METHOD"
	ErrInsufficientBalance       = "INSUFFICIENT_BALANCE"

	// Discount Errors
	ErrNotInRenewalWindow        = "NOT_IN_RENEWAL_WINDOW"
	ErrNoRenewalDiscount         = "NO_RENEWAL_DISCOUNT"
	ErrDiscountCalculationFailed = "DISCOUNT_CALCULATION_FAILED"
	ErrDiscountExpired           = "DISCOUNT_EXPIRED"

	// Auto-Renewal Errors
	ErrPlanInactiveOrDeleted    = "PLAN_INACTIVE_OR_DELETED"
	ErrAutoRenewDisabled        = "AUTO_RENEW_DISABLED"
	ErrAutoRenewAlreadyDisabled = "AUTO_RENEW_ALREADY_DISABLED"
	ErrAutoRenewAlreadyEnabled  = "AUTO_RENEW_ALREADY_ENABLED"
	ErrCancellationNotConfirmed = "CANCELLATION_NOT_CONFIRMED"

	// Notification Errors
	ErrSmsProviderUnavailable   = "SMS_PROVIDER_UNAVAILABLE"
	ErrEmailProviderUnavailable = "EMAIL_PROVIDER_UNAVAILABLE"
	ErrUserNoEmail              = "USER_NO_EMAIL"
	ErrUserNoMobile             = "USER_NO_MOBILE"
	ErrSmsQuotaExhausted        = "SMS_QUOTA_EXHAUSTED"
	ErrEmailQuotaExhausted      = "EMAIL_QUOTA_EXHAUSTED"
	ErrCronJobFailed            = "CRON_JOB_FAILED"

	// System/General Errors
	ErrInternalServerError     = "INTERNAL_SERVER_ERROR"
	ErrGlobalRateLimitExceeded = "GLOBAL_RATE_LIMIT_EXCEEDED"
	ErrInvalidRequestBody      = "INVALID_REQUEST_BODY"
)
