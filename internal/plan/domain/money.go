package domain

import (
	"fmt"
	"strings"
)

// Money represents a monetary value with its currency.
// amount is stored in the smallest unit (e.g., IRR is integer without decimals).
type Money struct {
	amount   int64
	currency string
}

// NewMoney creates a validated Money value object.
func NewMoney(amount int64, currency string) (Money, error) {
	if amount <= 0 {
		return Money{}, ErrInvalidPrice
	}
	cur := strings.ToUpper(strings.TrimSpace(currency))
	if cur == "" {
		return Money{}, ErrPlanCurrencyEmpty
	}
	return Money{amount: amount, currency: cur}, nil
}

// Amount returns the monetary value in the smallest unit.
func (m Money) Amount() int64 {
	return m.amount
}

// Currency returns the currency code.
func (m Money) Currency() string {
	return m.currency
}

// IsZero returns true if the amount is zero.
func (m Money) IsZero() bool {
	return m.amount == 0
}

// Equals compares two Money values for equality.
func (m Money) Equals(other Money) bool {
	return m.amount == other.amount && m.currency == other.currency
}

// Add returns a new Money representing the sum of two Money values.
func (m Money) Add(other Money) (Money, error) {
	if m.currency != other.currency {
		return Money{}, fmt.Errorf("cannot add different currencies: %s and %s", m.currency, other.Currency())
	}
	return NewMoney(m.amount+other.amount, m.currency)
}

// Subtract returns a new Money representing the difference.
func (m Money) Subtract(other Money) (Money, error) {
	if m.currency != other.currency {
		return Money{}, fmt.Errorf("cannot subtract different currencies: %s and %s", m.currency, other.Currency())
	}
	if m.amount < other.amount {
		return Money{}, fmt.Errorf("insufficient funds: cannot subtract %d from %d", other.amount, m.amount)
	}
	return NewMoney(m.amount-other.amount, m.currency)
}

// Multiply returns new Money multiplied by a scalar (e.g., for discount calculation).
func (m Money) Multiply(factor int64) (Money, error) {
	if factor < 0 {
		return Money{}, fmt.Errorf("factor cannot be negative: %d", factor)
	}
	return NewMoney(m.amount*factor, m.currency)
}

// ApplyDiscount returns new Money after applying a percentage discount.
func (m Money) ApplyDiscount(discount DiscountPercent) (Money, error) {
	if !discount.IsValid() {
		return Money{}, ErrInvalidDiscountPercent
	}
	if int(discount) == 0 {
		return m, nil
	}
	// discount is percentage
	discounted := m.amount * int64(100-discount) / 100
	return NewMoney(discounted, m.currency)
}

// String returns a human-readable representation.
func (m Money) String() string {
	return fmt.Sprintf("%d %s", m.amount, m.currency)
}
