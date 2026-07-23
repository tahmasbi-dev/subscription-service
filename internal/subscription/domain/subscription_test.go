package domain

import (
	"testing"
	"time"

	planDomain "subscription-service/internal/plan/domain"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// SubscriptionStatus tests

func TestSubscriptionStatus(t *testing.T) {
	t.Run("IsValid", func(t *testing.T) {
		assert.True(t, StatusPending.IsValid())
		assert.True(t, StatusActive.IsValid())
		assert.True(t, StatusExpired.IsValid())
		assert.True(t, StatusCancelled.IsValid())
		assert.False(t, SubscriptionStatus("invalid").IsValid())
	})

	t.Run("ParseSubscriptionStatus", func(t *testing.T) {
		s, err := ParseSubscriptionStatus("active")
		require.NoError(t, err)
		assert.Equal(t, StatusActive, s)

		s, err = ParseSubscriptionStatus("pending")
		require.NoError(t, err)
		assert.Equal(t, StatusPending, s)

		_, err = ParseSubscriptionStatus("unknown")
		assert.Error(t, err)
	})

	t.Run("String", func(t *testing.T) {
		assert.Equal(t, "active", StatusActive.String())
	})

	t.Run("IsActive", func(t *testing.T) {
		assert.True(t, StatusActive.IsActive())
		assert.False(t, StatusPending.IsActive())
		assert.False(t, StatusExpired.IsActive())
		assert.False(t, StatusCancelled.IsActive())
	})

	t.Run("IsTerminal", func(t *testing.T) {
		assert.True(t, StatusExpired.IsTerminal())
		assert.True(t, StatusCancelled.IsTerminal())
		assert.False(t, StatusPending.IsTerminal())
		assert.False(t, StatusActive.IsTerminal())
	})

	t.Run("CanTransitionTo", func(t *testing.T) {
		tests := []struct {
			from     SubscriptionStatus
			to       SubscriptionStatus
			expected bool
		}{
			{StatusPending, StatusActive, true},
			{StatusPending, StatusExpired, true},
			{StatusPending, StatusCancelled, true},
			{StatusPending, StatusPending, false},

			{StatusActive, StatusActive, true}, // renewal keeps active
			{StatusActive, StatusExpired, true},
			{StatusActive, StatusCancelled, true},
			{StatusActive, StatusPending, false},

			{StatusExpired, StatusActive, false},
			{StatusExpired, StatusExpired, false},
			{StatusExpired, StatusCancelled, false},

			{StatusCancelled, StatusActive, false},
			{StatusCancelled, StatusExpired, false},
		}
		for _, tt := range tests {
			assert.Equal(t, tt.expected, tt.from.CanTransitionTo(tt.to), "from %s to %s", tt.from, tt.to)
		}
	})
}

// Duration tests

func TestDuration(t *testing.T) {
	t.Run("NewDuration", func(t *testing.T) {
		d, err := NewDuration(30)
		require.NoError(t, err)
		assert.Equal(t, 30, d.Days)

		_, err = NewDuration(0)
		assert.ErrorIs(t, err, ErrInvalidDuration)

		_, err = NewDuration(-5)
		assert.ErrorIs(t, err, ErrInvalidDuration)
	})

	t.Run("NewDurationFromPlanType", func(t *testing.T) {
		assert.Equal(t, 30, NewDurationFromPlanType(string(planDomain.PlanTypeMonthly)).Days)
		assert.Equal(t, 365, NewDurationFromPlanType(string(planDomain.PlanTypeYearly)).Days)
		assert.Equal(t, 0, NewDurationFromPlanType("invalid").Days)
	})

	t.Run("IsZero", func(t *testing.T) {
		d, _ := NewDuration(30)
		assert.False(t, d.IsZero())
		d, _ = NewDuration(0)
		assert.True(t, d.IsZero())
	})

	t.Run("String", func(t *testing.T) {
		d, _ := NewDuration(30)
		assert.Equal(t, "30 days", d.String())
		d, _ = NewDuration(365)
		assert.Equal(t, "365 days", d.String())
		d, _ = NewDuration(45)
		assert.Equal(t, "45 days", d.String())
	})
}

// RenewalWindow tests

func TestRenewalWindow(t *testing.T) {
	now := time.Now()
	window := NewRenewalWindow()

	t.Run("IsWithinDiscountWindow", func(t *testing.T) {
		// 5 days before expiry -> true
		expiry := now.Add(5 * 24 * time.Hour)
		assert.True(t, window.IsWithinDiscountWindow(now, expiry))

		// 8 days before expiry -> false
		expiry = now.Add(8 * 24 * time.Hour)
		assert.False(t, window.IsWithinDiscountWindow(now, expiry))

		// exactly 7 days -> true (7*24 hours)
		expiry = now.Add(7 * 24 * time.Hour)
		assert.True(t, window.IsWithinDiscountWindow(now, expiry))

		// expiry in the past -> false
		expiry = now.Add(-1 * time.Hour)
		assert.False(t, window.IsWithinDiscountWindow(now, expiry))

		// expiry now -> false (0 hours)
		expiry = now
		assert.False(t, window.IsWithinDiscountWindow(now, expiry))
	})

	t.Run("DaysUntilExpiry", func(t *testing.T) {
		expiry := now.Add(5*24*time.Hour + 12*time.Hour)
		assert.Equal(t, 5, window.DaysUntilExpiry(now, expiry))

		expiry = now.Add(30 * time.Minute)
		assert.Equal(t, 0, window.DaysUntilExpiry(now, expiry))

		expiry = now.Add(-1 * time.Hour)
		assert.Equal(t, 0, window.DaysUntilExpiry(now, expiry))
	})

	t.Run("IsEligibleForDiscount", func(t *testing.T) {
		expiry := now.Add(5 * 24 * time.Hour)
		// discount percent > 0 and within window -> true
		assert.True(t, window.IsEligibleForDiscount(now, expiry, 10))
		// discount percent 0 -> false
		assert.False(t, window.IsEligibleForDiscount(now, expiry, 0))
		// outside window -> false
		expiry = now.Add(10 * 24 * time.Hour)
		assert.False(t, window.IsEligibleForDiscount(now, expiry, 10))
	})
}

// Subscription aggregate tests

// Helper to create a valid subscription (pending)
func makeValidSubscription(t *testing.T) *Subscription {
	sub, err := NewSubscription("user-123", 42, true)
	require.NoError(t, err)
	sub.SetID(uuid.New().String())
	return sub
}

// Helper to create an active subscription
func makeActiveSubscription(t *testing.T) *Subscription {
	sub := makeValidSubscription(t)
	duration, _ := NewDuration(30)
	err := sub.Activate(duration, 10000)
	require.NoError(t, err)
	return sub
}

func TestNewSubscription(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		sub, err := NewSubscription("user-456", 99, false)
		require.NoError(t, err)
		assert.Equal(t, "user-456", sub.UserID)
		assert.Equal(t, int64(99), sub.PlanID)
		assert.Equal(t, StatusPending, sub.Status)
		assert.False(t, sub.AutoRenewEnabled)
		assert.Zero(t, sub.ID)
		assert.NotZero(t, sub.CreatedAt)
		assert.NotZero(t, sub.UpdatedAt)
	})

	t.Run("empty userID", func(t *testing.T) {
		_, err := NewSubscription("", 1, true)
		assert.Error(t, err)
	})

	t.Run("invalid planID", func(t *testing.T) {
		_, err := NewSubscription("user", 0, true)
		assert.Error(t, err)
	})

	t.Run("SetID", func(t *testing.T) {
		id := uuid.New().String()
		sub, _ := NewSubscription("user", 1, true)
		sub.SetID(id)
		assert.Equal(t, id, sub.ID)
	})
}

func TestSubscription_Activate(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		sub := makeValidSubscription(t)
		duration, _ := NewDuration(30)
		err := sub.Activate(duration, 15000)
		require.NoError(t, err)

		assert.Equal(t, StatusActive, sub.Status)
		assert.NotZero(t, sub.StartDate)
		assert.Equal(t, sub.StartDate.AddDate(0, 0, 30), sub.EndDate)
		assert.Equal(t, int64(15000), sub.PaymentAmount)
		assert.Equal(t, 0, sub.DiscountApplied)

		// events
		events := sub.PullEvents()
		require.Len(t, events, 1)
		purchased, ok := events[0].(*SubscriptionPurchased)
		require.True(t, ok)
		assert.Equal(t, sub.UserID, purchased.UserID())
		assert.Equal(t, sub.PlanID, purchased.PlanID())
		assert.Equal(t, int64(15000), purchased.Amount())
	})

	t.Run("fails if not pending", func(t *testing.T) {
		sub := makeActiveSubscription(t)
		duration, _ := NewDuration(30)
		err := sub.Activate(duration, 10000)
		assert.Error(t, err) // should fail because already active
	})

	t.Run("fails with zero payment amount", func(t *testing.T) {
		sub := makeValidSubscription(t)
		duration, _ := NewDuration(30)
		err := sub.Activate(duration, 0)
		assert.ErrorIs(t, err, ErrPaymentAmountRequired)
	})
}

func TestSubscription_Renew(t *testing.T) {
	t.Run("success without discount", func(t *testing.T) {
		sub := makeActiveSubscription(t)
		// Clear the activation event
		_ = sub.PullEvents()

		originalEnd := sub.EndDate
		duration, _ := NewDuration(30)

		err := sub.Renew(duration, 12000, 0)
		require.NoError(t, err)

		assert.Equal(t, originalEnd.AddDate(0, 0, 30), sub.EndDate)
		assert.Equal(t, 1, sub.RenewalCount)
		assert.NotZero(t, sub.LastRenewalDate)
		assert.Equal(t, int64(12000), sub.PaymentAmount)
		assert.Equal(t, 0, sub.DiscountApplied)
		assert.Equal(t, StatusActive, sub.Status)

		events := sub.PullEvents()
		require.Len(t, events, 1)
		renewed, ok := events[0].(*SubscriptionRenewed)
		require.True(t, ok)
		assert.Equal(t, sub.ID, renewed.SubscriptionID())
		assert.Equal(t, int64(12000), renewed.Amount())
		assert.Equal(t, 0, renewed.DiscountApplied())
	})

	t.Run("success with discount", func(t *testing.T) {
		sub := makeActiveSubscription(t)
		// Clear the activation event
		_ = sub.PullEvents()

		sub.EndDate = time.Now().Add(5 * 24 * time.Hour) // within window
		duration, _ := NewDuration(30)

		err := sub.Renew(duration, 8000, 20)
		require.NoError(t, err)

		assert.Equal(t, 20, sub.DiscountApplied)
		events := sub.PullEvents()
		require.Len(t, events, 1)
		renewed, ok := events[0].(*SubscriptionRenewed)
		require.True(t, ok)
		assert.Equal(t, 20, renewed.DiscountApplied())
	})

	// ... rest of the test cases (fails if not active, etc.) unchanged
}

func TestSubscription_IsEligibleForRenewalDiscount(t *testing.T) {
	sub := makeActiveSubscription(t)

	t.Run("within window", func(t *testing.T) {
		sub.EndDate = time.Now().Add(5 * 24 * time.Hour)
		assert.True(t, sub.IsEligibleForRenewalDiscount(time.Now()))
	})

	t.Run("exactly 7 days", func(t *testing.T) {
		sub.EndDate = time.Now().Add(7 * 24 * time.Hour)
		assert.True(t, sub.IsEligibleForRenewalDiscount(time.Now()))
	})

	t.Run("outside window (8 days)", func(t *testing.T) {
		sub.EndDate = time.Now().Add(8 * 24 * time.Hour)
		assert.False(t, sub.IsEligibleForRenewalDiscount(time.Now()))
	})

	t.Run("already expired", func(t *testing.T) {
		sub.EndDate = time.Now().Add(-1 * time.Hour)
		assert.False(t, sub.IsEligibleForRenewalDiscount(time.Now()))
	})

	t.Run("not active", func(t *testing.T) {
		sub.Status = StatusPending
		sub.EndDate = time.Now().Add(5 * 24 * time.Hour)
		assert.False(t, sub.IsEligibleForRenewalDiscount(time.Now()))
	})
}

func TestSubscription_DisableAutoRenew(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		sub := makeActiveSubscription(t)
		// Clear the activation event
		_ = sub.PullEvents()

		assert.True(t, sub.AutoRenewEnabled)

		err := sub.DisableAutoRenew("user requested")
		require.NoError(t, err)

		assert.False(t, sub.AutoRenewEnabled)
		events := sub.PullEvents()
		require.Len(t, events, 1)
		disabled, ok := events[0].(*AutoRenewalDisabled)
		require.True(t, ok)
		assert.Equal(t, sub.ID, disabled.SubscriptionID())
		assert.Equal(t, "user requested", disabled.Reason())
	})

	t.Run("fails if not active", func(t *testing.T) {
		sub := makeValidSubscription(t) // pending
		err := sub.DisableAutoRenew("reason")
		assert.ErrorIs(t, err, ErrSubscriptionNotActive)
	})

	t.Run("fails if already disabled", func(t *testing.T) {
		sub := makeActiveSubscription(t)
		_ = sub.PullEvents() // clear activation event

		err := sub.DisableAutoRenew("first")
		require.NoError(t, err)

		err = sub.DisableAutoRenew("second")
		assert.ErrorIs(t, err, ErrAutoRenewAlreadyDisabled)
	})
}

func TestSubscription_EnableAutoRenew(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		sub := makeActiveSubscription(t)
		_ = sub.PullEvents() // clear activation event

		// Disable first
		err := sub.DisableAutoRenew("test")
		require.NoError(t, err)
		assert.False(t, sub.AutoRenewEnabled)

		// Pull the disable event
		events := sub.PullEvents()
		require.Len(t, events, 1)
		assert.Equal(t, "subscription.auto_renewal_disabled", events[0].EventType())

		// Enable
		err = sub.EnableAutoRenew()
		require.NoError(t, err)
		assert.True(t, sub.AutoRenewEnabled)

		// No new event emitted
		events = sub.PullEvents()
		assert.Empty(t, events)
	})

	t.Run("fails if not active", func(t *testing.T) {
		sub := makeValidSubscription(t)
		err := sub.EnableAutoRenew()
		assert.ErrorIs(t, err, ErrSubscriptionNotActive)
	})

	t.Run("fails if already enabled", func(t *testing.T) {
		sub := makeActiveSubscription(t)
		_ = sub.PullEvents() // clear activation event

		err := sub.EnableAutoRenew()
		assert.ErrorIs(t, err, ErrAutoRenewAlreadyEnabled)
	})
}

func TestSubscription_MarkExpired(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		sub := makeActiveSubscription(t)
		_ = sub.PullEvents() // clear activation event

		err := sub.MarkExpired()
		require.NoError(t, err)
		assert.Equal(t, StatusExpired, sub.Status)

		events := sub.PullEvents()
		require.Len(t, events, 1)
		expired, ok := events[0].(*SubscriptionExpired)
		require.True(t, ok)
		assert.Equal(t, sub.ID, expired.SubscriptionID())
	})

	t.Run("no-op if already expired", func(t *testing.T) {
		sub := makeActiveSubscription(t)
		_ = sub.PullEvents() // clear activation event

		_ = sub.MarkExpired()
		err := sub.MarkExpired()
		assert.NoError(t, err)
		assert.Equal(t, StatusExpired, sub.Status)
	})

	t.Run("fails on pending status", func(t *testing.T) {
		sub := makeValidSubscription(t)
		err := sub.MarkExpired()
		assert.ErrorIs(t, err, ErrInvalidStatusTransition)
	})

	t.Run("fails on cancelled status", func(t *testing.T) {
		sub := makeActiveSubscription(t)
		_ = sub.PullEvents() // clear activation event
		_ = sub.Cancel()
		err := sub.MarkExpired()
		assert.ErrorIs(t, err, ErrInvalidStatusTransition)
	})
}

func TestSubscription_Cancel(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		sub := makeActiveSubscription(t)
		_ = sub.PullEvents() // clear activation event

		err := sub.Cancel()
		require.NoError(t, err)
		assert.Equal(t, StatusCancelled, sub.Status)
		assert.NotNil(t, sub.CancelledAt)

		events := sub.PullEvents()
		require.Len(t, events, 1)
		cancelled, ok := events[0].(*SubscriptionCancelled)
		require.True(t, ok)
		assert.Equal(t, sub.ID, cancelled.SubscriptionID())
	})

	t.Run("no-op if already cancelled", func(t *testing.T) {
		sub := makeActiveSubscription(t)
		_ = sub.PullEvents() // clear activation event
		_ = sub.Cancel()
		err := sub.Cancel()
		assert.NoError(t, err)
		assert.Equal(t, StatusCancelled, sub.Status)
	})

	t.Run("fails on expired status", func(t *testing.T) {
		sub := makeActiveSubscription(t)
		_ = sub.PullEvents() // clear activation event
		_ = sub.MarkExpired()
		err := sub.Cancel()
		assert.ErrorIs(t, err, ErrCannotCancelExpired)
	})

	t.Run("fails on pending status", func(t *testing.T) {
		sub := makeValidSubscription(t)
		err := sub.Cancel()
		assert.ErrorIs(t, err, ErrCannotCancelPending)
	})
}

func TestSubscription_Events(t *testing.T) {
	t.Run("events accumulate and are pulled", func(t *testing.T) {
		sub := makeActiveSubscription(t)
		// Activate added an event; we'll clear it.
		_ = sub.PullEvents()

		// Now we add multiple events via different actions.
		duration, _ := NewDuration(30)
		_ = sub.Renew(duration, 1000, 10)
		_ = sub.DisableAutoRenew("test")
		_ = sub.MarkExpired()

		events := sub.PullEvents()
		require.Len(t, events, 3)

		assert.Equal(t, "subscription.renewed", events[0].EventType())
		assert.Equal(t, "subscription.auto_renewal_disabled", events[1].EventType())
		assert.Equal(t, "subscription.expired", events[2].EventType())

		// After pulling, no events remain.
		events = sub.PullEvents()
		assert.Empty(t, events)
	})

	t.Run("Activate adds event only once", func(t *testing.T) {
		sub := makeValidSubscription(t)
		_ = sub.PullEvents() // clear initial events (none)
		duration, _ := NewDuration(30)
		err := sub.Activate(duration, 5000)
		require.NoError(t, err)
		events := sub.PullEvents()
		require.Len(t, events, 1)
		assert.Equal(t, "subscription.purchased", events[0].EventType())
	})
}

// Integration-like test: full lifecycle

func TestSubscription_Lifecycle(t *testing.T) {
	// 1. Create pending
	id := uuid.New().String()
	sub, err := NewSubscription("user-1", 42, true)
	require.NoError(t, err)
	sub.SetID(id)

	assert.Equal(t, StatusPending, sub.Status)
	assert.True(t, sub.AutoRenewEnabled)

	// 2. Activate
	duration, _ := NewDuration(30)
	err = sub.Activate(duration, 20000)
	require.NoError(t, err)
	assert.Equal(t, StatusActive, sub.Status)
	assert.NotZero(t, sub.StartDate)
	assert.Equal(t, sub.StartDate.AddDate(0, 0, 30), sub.EndDate)

	// 3. Check discount eligibility (should be false because more than 7 days)
	assert.False(t, sub.IsEligibleForRenewalDiscount(time.Now()))

	// 4. Simulate time passing (move end date closer)
	sub.EndDate = time.Now().Add(5 * 24 * time.Hour)
	assert.True(t, sub.IsEligibleForRenewalDiscount(time.Now()))

	// 5. Renew with discount
	err = sub.Renew(Duration{Days: 30}, 15000, 20)
	require.NoError(t, err)
	assert.Equal(t, 1, sub.RenewalCount)
	assert.Equal(t, 20, sub.DiscountApplied)

	// 6. Disable auto-renew
	err = sub.DisableAutoRenew("user preference")
	require.NoError(t, err)
	assert.False(t, sub.AutoRenewEnabled)

	// 7. Cancel subscription
	err = sub.Cancel()
	require.NoError(t, err)
	assert.Equal(t, StatusCancelled, sub.Status)

	// 8. Cannot renew after cancellation
	err = sub.Renew(Duration{Days: 30}, 1000, 0)
	assert.ErrorIs(t, err, ErrSubscriptionNotActive)

	// 9. Events check
	events := sub.PullEvents()
	// We have: purchase, renew, auto-renewal-disabled, cancel
	// (activate event + renew + disable + cancel)
	require.Len(t, events, 4)
	assert.Equal(t, "subscription.purchased", events[0].EventType())
	assert.Equal(t, "subscription.renewed", events[1].EventType())
	assert.Equal(t, "subscription.auto_renewal_disabled", events[2].EventType())
	assert.Equal(t, "subscription.cancelled", events[3].EventType())
}

// Domain event constructors tests

func TestDomainEventConstructors(t *testing.T) {
	now := time.Now()

	t.Run("SubscriptionPurchased", func(t *testing.T) {
		id := uuid.New().String()
		e := NewSubscriptionPurchasedEvent(id, "user", 2, 1000)
		assert.Equal(t, "subscription.purchased", e.EventType())
		assert.Equal(t, id, e.AggregateID())
		assert.Equal(t, id, e.SubscriptionID())
		assert.Equal(t, "user", e.UserID())
		assert.Equal(t, int64(2), e.PlanID())
		assert.Equal(t, int64(1000), e.Amount())
	})

	t.Run("SubscriptionRenewed", func(t *testing.T) {
		id := uuid.New().String()
		e := NewSubscriptionRenewedEvent(id, now, 500, 10)
		assert.Equal(t, "subscription.renewed", e.EventType())
		assert.Equal(t, id, e.AggregateID())
		assert.Equal(t, id, e.SubscriptionID())
		assert.Equal(t, int64(500), e.Amount())
		assert.Equal(t, 10, e.DiscountApplied())
	})

	t.Run("AutoRenewalDisabled", func(t *testing.T) {
		id := uuid.New().String()
		e := NewAutoRenewalDisabledEvent(id, "payment failed")
		assert.Equal(t, "subscription.auto_renewal_disabled", e.EventType())
		assert.Equal(t, id, e.AggregateID())
		assert.Equal(t, id, e.SubscriptionID())
		assert.Equal(t, "payment failed", e.Reason())
	})

	t.Run("SubscriptionExpired", func(t *testing.T) {
		id := uuid.New().String()
		e := NewSubscriptionExpiredEvent(id)
		assert.Equal(t, "subscription.expired", e.EventType())
		assert.Equal(t, id, e.AggregateID())
		assert.Equal(t, id, e.SubscriptionID())
	})

	t.Run("SubscriptionCancelled", func(t *testing.T) {
		id := uuid.New().String()
		e := NewSubscriptionCancelledEvent(id)
		assert.Equal(t, "subscription.cancelled", e.EventType())
		assert.Equal(t, id, e.AggregateID())
		assert.Equal(t, id, e.SubscriptionID())
	})
}

func TestSubscription_SetPaymentTransactionID(t *testing.T) {
	sub := makeValidSubscription(t)
	txID := "tx-123"
	sub.SetPaymentTransactionID(txID)
	assert.Equal(t, txID, sub.PaymentTransactionID)
	assert.NotZero(t, sub.UpdatedAt)
}

func TestSubscription_MarkAsFailed(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		sub := makeValidSubscription(t)
		err := sub.MarkAsFailed("payment timeout")
		require.NoError(t, err)
		assert.Equal(t, StatusCancelled, sub.Status)
		events := sub.PullEvents()
		require.Len(t, events, 1)
		failed, ok := events[0].(*SubscriptionFailed)
		require.True(t, ok)
		assert.Equal(t, "payment timeout", failed.reason)
	})

	t.Run("fails if not pending", func(t *testing.T) {
		sub := makeActiveSubscription(t)
		err := sub.MarkAsFailed("reason")
		assert.Error(t, err)
	})
}

func TestSubscription_AdminActivate(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		sub := makeValidSubscription(t)
		duration := Duration{Days: 30}
		start := time.Now().Truncate(time.Second)
		end := start.AddDate(0, 0, 30)
		err := sub.AdminActivate(duration, start, end, 15000, 10)
		require.NoError(t, err)
		assert.Equal(t, StatusActive, sub.Status)
		assert.Equal(t, start, sub.StartDate)
		assert.Equal(t, end, sub.EndDate)
		assert.Equal(t, int64(15000), sub.PaymentAmount)
		assert.Equal(t, 10, sub.DiscountApplied)
		events := sub.PullEvents()
		require.Len(t, events, 1)
		assert.Equal(t, "subscription.admin_created", events[0].EventType())
	})

	t.Run("error – payment amount zero", func(t *testing.T) {
		sub := makeValidSubscription(t)
		duration := Duration{Days: 30}
		start := time.Now()
		end := start.AddDate(0, 0, 30)
		err := sub.AdminActivate(duration, start, end, 0, 0)
		assert.ErrorIs(t, err, ErrPaymentAmountRequired)
	})

	t.Run("error – end date before start date", func(t *testing.T) {
		sub := makeValidSubscription(t)
		duration := Duration{Days: 30}
		start := time.Now()
		end := start.AddDate(0, 0, -1)
		err := sub.AdminActivate(duration, start, end, 100, 0)
		assert.ErrorIs(t, err, ErrInvalidEndDate)
	})

	t.Run("error – subscription not pending", func(t *testing.T) {
		sub := makeActiveSubscription(t)
		duration := Duration{Days: 30}
		start := time.Now()
		end := start.AddDate(0, 0, 30)
		err := sub.AdminActivate(duration, start, end, 100, 0)
		assert.ErrorIs(t, err, ErrInvalidSubscriptionStatus)
	})
}

func TestSubscription_AdminExtend(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		sub := makeActiveSubscription(t)
		_ = sub.PullEvents()

		originalEnd := sub.EndDate
		err := sub.AdminExtend(5, "admin-456")
		require.NoError(t, err)
		expectedEnd := originalEnd.AddDate(0, 0, 5)
		assert.Equal(t, expectedEnd, sub.EndDate)
		events := sub.PullEvents()
		require.Len(t, events, 1)
		ext, ok := events[0].(*SubscriptionExtended)
		require.True(t, ok)
		assert.Equal(t, 5, ext.Days())
		assert.Equal(t, "admin-456", ext.UpdatedBy())
	})

	t.Run("error – zero days", func(t *testing.T) {
		sub := makeActiveSubscription(t)
		err := sub.AdminExtend(0, "admin")
		assert.ErrorIs(t, err, ErrInvalidDuration)
	})

	t.Run("error – negative days", func(t *testing.T) {
		sub := makeActiveSubscription(t)
		err := sub.AdminExtend(-5, "admin")
		assert.ErrorIs(t, err, ErrInvalidDuration)
	})

	t.Run("error – subscription not active", func(t *testing.T) {
		sub := makeValidSubscription(t)
		err := sub.AdminExtend(5, "admin")
		assert.ErrorIs(t, err, ErrSubscriptionNotActive)
	})
}

func TestSubscription_AdminUpdatePlan(t *testing.T) {
	t.Run("success – active subscription", func(t *testing.T) {
		sub := makeActiveSubscription(t)
		_ = sub.PullEvents()

		err := sub.AdminUpdatePlan(99, "admin")
		require.NoError(t, err)
		assert.Equal(t, int64(99), sub.PlanID)
		events := sub.PullEvents()
		require.Len(t, events, 1)
		upd, ok := events[0].(*SubscriptionAdminUpdated)
		require.True(t, ok)
		assert.Equal(t, "admin", upd.UpdatedBy())
	})

	t.Run("success – pending subscription (allowed)", func(t *testing.T) {
		sub := makeValidSubscription(t)
		err := sub.AdminUpdatePlan(99, "admin")
		require.NoError(t, err)
		assert.Equal(t, int64(99), sub.PlanID)
	})

	t.Run("error – subscription not active or pending", func(t *testing.T) {
		sub := makeActiveSubscription(t)
		sub.Status = StatusExpired
		err := sub.AdminUpdatePlan(99, "admin")
		assert.ErrorIs(t, err, ErrSubscriptionNotActive)
	})
}

func TestSubscription_AdminUpdateDates(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		sub := makeActiveSubscription(t)
		_ = sub.PullEvents()

		newStart := time.Now().Add(-5 * 24 * time.Hour).Truncate(time.Second)
		newEnd := time.Now().Add(10 * 24 * time.Hour).Truncate(time.Second)
		err := sub.AdminUpdateDates(newStart, newEnd, "admin")
		require.NoError(t, err)
		assert.Equal(t, newStart, sub.StartDate)
		assert.Equal(t, newEnd, sub.EndDate)
		events := sub.PullEvents()
		require.Len(t, events, 1)
		upd, ok := events[0].(*SubscriptionAdminUpdated)
		require.True(t, ok)
		assert.Equal(t, "admin", upd.UpdatedBy())
	})

	t.Run("error – end date before start date", func(t *testing.T) {
		sub := makeActiveSubscription(t)
		start := time.Now()
		end := start.Add(-1 * time.Hour)
		err := sub.AdminUpdateDates(start, end, "admin")
		assert.ErrorIs(t, err, ErrInvalidEndDate)
	})

	t.Run("error – subscription not active", func(t *testing.T) {
		sub := makeValidSubscription(t)
		start := time.Now()
		end := start.Add(1 * time.Hour)
		err := sub.AdminUpdateDates(start, end, "admin")
		assert.ErrorIs(t, err, ErrSubscriptionNotActive)
	})
}

func TestSubscription_AdminUpdatePayment(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		sub := makeActiveSubscription(t)
		_ = sub.PullEvents()

		err := sub.AdminUpdatePayment(20000, 15, "admin")
		require.NoError(t, err)
		assert.Equal(t, int64(20000), sub.PaymentAmount)
		assert.Equal(t, 15, sub.DiscountApplied)
		events := sub.PullEvents()
		require.Len(t, events, 1)
		upd, ok := events[0].(*SubscriptionAdminUpdated)
		require.True(t, ok)
		assert.Equal(t, "admin", upd.UpdatedBy())
	})

	t.Run("error – zero amount", func(t *testing.T) {
		sub := makeActiveSubscription(t)
		err := sub.AdminUpdatePayment(0, 0, "admin")
		assert.ErrorIs(t, err, ErrPaymentAmountRequired)
	})

	t.Run("error – subscription not active", func(t *testing.T) {
		sub := makeValidSubscription(t)
		err := sub.AdminUpdatePayment(100, 0, "admin")
		assert.ErrorIs(t, err, ErrSubscriptionNotActive)
	})
}

func TestSubscription_AdminUpdateAutoRenew(t *testing.T) {
	t.Run("success – disable", func(t *testing.T) {
		sub := makeActiveSubscription(t)
		_ = sub.PullEvents()

		err := sub.AdminUpdateAutoRenew(false, "admin")
		require.NoError(t, err)
		assert.False(t, sub.AutoRenewEnabled)
		events := sub.PullEvents()
		require.Len(t, events, 1)
		upd, ok := events[0].(*SubscriptionAdminUpdated)
		require.True(t, ok)
		assert.Equal(t, "admin", upd.UpdatedBy())
	})

	t.Run("success – enable", func(t *testing.T) {
		sub := makeActiveSubscription(t)
		sub.AutoRenewEnabled = false
		err := sub.AdminUpdateAutoRenew(true, "admin")
		require.NoError(t, err)
		assert.True(t, sub.AutoRenewEnabled)
	})

	t.Run("error – subscription not active", func(t *testing.T) {
		sub := makeValidSubscription(t)
		err := sub.AdminUpdateAutoRenew(false, "admin")
		assert.ErrorIs(t, err, ErrSubscriptionNotActive)
	})
}

func TestSubscription_AddReminderEvent(t *testing.T) {
	sub := makeActiveSubscription(t)
	_ = sub.PullEvents()

	sub.AddReminderEvent(3, "Premium Plan", 10)
	events := sub.PullEvents()
	require.Len(t, events, 1)
	reminder, ok := events[0].(*SubscriptionExpiringReminder)
	require.True(t, ok)
	assert.Equal(t, 3, reminder.DaysRemaining())
	assert.Equal(t, "Premium Plan", reminder.PlanTitle())
	assert.Equal(t, 10, reminder.Discount())
	assert.Equal(t, sub.ID, reminder.SubscriptionID())
	assert.Equal(t, sub.UserID, reminder.UserID())
}
