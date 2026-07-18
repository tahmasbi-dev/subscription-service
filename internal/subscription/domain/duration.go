package domain

import (
	"fmt"
	planDomain "subscription-service/internal/plan/domain"
)

type Duration struct {
	Days int
}

func NewDuration(days int) (Duration, error) {
	if days <= 0 {
		return Duration{}, ErrInvalidDuration
	}
	return Duration{Days: days}, nil
}

func NewDurationFromPlanType(planType planDomain.PlanType) Duration {
	switch planType {
	case planDomain.PlanTypeMonthly:
		return Duration{Days: 30}
	case planDomain.PlanTypeYearly:
		return Duration{Days: 365}
	default:
		return Duration{Days: 0}
	}
}

func (d Duration) IsZero() bool {
	return d.Days == 0
}

func (d Duration) String() string {
	if d.Days == 30 {
		return "30 days"
	}
	if d.Days == 365 {
		return "365 days"
	}
	return fmt.Sprintf("%d days", d.Days)
}
