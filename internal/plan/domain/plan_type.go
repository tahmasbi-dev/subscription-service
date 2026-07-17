package domain

// PlanType represents the billing interval for a subscription plan.
type PlanType string

const (
	PlanTypeMonthly PlanType = "monthly"
	PlanTypeYearly  PlanType = "yearly"
)

// AllowedPlanTypes is a helper for validation.
var AllowedPlanTypes = map[PlanType]bool{
	PlanTypeMonthly: true,
	PlanTypeYearly:  true,
}

// IsValid checks if the PlanType is one of the allowed values.
func (t PlanType) IsValid() bool {
	return AllowedPlanTypes[t]
}

// DurationDays returns the number of days this plan type covers.
func (t PlanType) DurationDays() int {
	switch t {
	case PlanTypeMonthly:
		return 30
	case PlanTypeYearly:
		return 365
	default:
		return 0
	}
}

// String returns the string representation.
func (t PlanType) String() string {
	return string(t)
}

// ParsePlanType converts a string to PlanType with validation.
func ParsePlanType(s string) (PlanType, error) {
	t := PlanType(s)
	if !t.IsValid() {
		return "", ErrInvalidPlanType
	}
	return t, nil
}
