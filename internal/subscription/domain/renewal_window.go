package domain

import "time"

// RenewalWindow is a value object that encapsulates the rules for
// applying a renewal discount (7 days before expiry).
type RenewalWindow struct{}

// IsWithinDiscountWindow checks if the current time is within 7 days before the expiry date.
// Returns false if already expired or exactly at expiry (0 hours left).
func (r RenewalWindow) IsWithinDiscountWindow(now, expiry time.Time) bool {
	if now.After(expiry) {
		return false
	}
	diffHours := expiry.Sub(now).Hours()
	return diffHours > 0 && diffHours <= 7*24 // strictly greater than 0 hours
}

// NewRenewalWindow returns a new RenewalWindow value object.
func NewRenewalWindow() RenewalWindow {
	return RenewalWindow{}
}

// DaysUntilExpiry returns the number of full days until expiry.
func (r RenewalWindow) DaysUntilExpiry(now, expiry time.Time) int {
	diff := expiry.Sub(now)
	if diff <= 0 {
		return 0
	}
	return int(diff.Hours() / 24)
}
