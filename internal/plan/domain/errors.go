package domain

import "errors"

var (
	ErrPlanTitleEmpty         = errors.New("plan title cannot be empty")
	ErrCreatedByEmpty         = errors.New("created by cannot be empty")
	ErrUpdatedByEmpty         = errors.New("updated by cannot be empty")
	ErrPlanTitleTooShort      = errors.New("plan title must be at least 3 characters")
	ErrPlanTitleTooLong       = errors.New("plan title cannot exceed 100 characters")
	ErrDuplicatePlanTitle     = errors.New("plan title already exists")
	ErrPlanTypeNotSelected    = errors.New("plan type must be either monthly or yearly")
	ErrInvalidPrice           = errors.New("price must be greater than zero")
	ErrPlanCurrencyEmpty      = errors.New("plan currency cannot be empty")
	ErrNoRoleSelected         = errors.New("at least one role must be selected")
	ErrInvalidRole            = errors.New("one or more selected roles are invalid")
	ErrInvalidDiscountPercent = errors.New("discount percent must be between 0 and 100")
	ErrPlanNotFound           = errors.New("plan not found")
	ErrPlanAlreadyDeactivated = errors.New("plan is already deactivated")
	ErrPlanIsActive           = errors.New("plan is currently active and cannot be deleted")
	ErrPlanNotActivated       = errors.New("plan is not activated")
	ErrInvalidInput           = errors.New("invalid input")
	ErrInvalidUserID          = errors.New("invalid user ID")
	ErrInvalidPlanID          = errors.New("invalid plan ID")
	ErrInvalidPlanType        = errors.New("invalid plan type")
)
