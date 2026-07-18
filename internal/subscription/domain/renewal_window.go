package domain

import "time"

type RenewalWindow struct{}

func NewRenewalWindow() RenewalWindow {
	return RenewalWindow{}
}

// IsWithinDiscountWindow checks if the current time is within 7 days before expiry.
func (r RenewalWindow) IsWithinDiscountWindow(now, expiry time.Time) bool {
	if now.After(expiry) {
		return false
	}
	diffHours := expiry.Sub(now).Hours()
	return diffHours > 0 && diffHours <= 7*24 // strictly > 0 hours
}

// DaysUntilExpiry returns the number of full days until expiry.
func (r RenewalWindow) DaysUntilExpiry(now, expiry time.Time) int {
	diff := expiry.Sub(now)
	if diff <= 0 {
		return 0
	}
	return int(diff.Hours() / 24)
}

// IsEligibleForDiscount is a convenience method.
func (r RenewalWindow) IsEligibleForDiscount(now, expiry time.Time, discountPercent int) bool {
	if discountPercent <= 0 {
		return false
	}
	return r.IsWithinDiscountWindow(now, expiry)
}
