package domain

// DiscountPercent represents a percentage discount between 0 and 100.
type DiscountPercent int

// IsValid checks if the discount is within the allowed range.
func (d DiscountPercent) IsValid() bool {
	return d >= 0 && d <= 100
}

// Validate returns an error if the discount is invalid.
func (d DiscountPercent) Validate() error {
	if !d.IsValid() {
		return ErrInvalidDiscountPercent
	}
	return nil
}

// Int returns the integer value.
func (d DiscountPercent) Int() int {
	return int(d)
}

// NewDiscountPercent creates a validated DiscountPercent.
func NewDiscountPercent(value int) (DiscountPercent, error) {
	d := DiscountPercent(value)
	if err := d.Validate(); err != nil {
		return 0, err
	}
	return d, nil
}

// ToFactor returns the decimal multiplier for calculations (e.g., 20 -> 0.80).
// To avoid floating point, we use integer arithmetic in Money.ApplyDiscount.
func (d DiscountPercent) ToFactor() float64 {
	return float64(100-d.Int()) / 100.0
}
