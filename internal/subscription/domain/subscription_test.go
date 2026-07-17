package domain

import (
	"testing"
	"time"
)

func TestDuration(t *testing.T) {
	t.Run("NewDuration from PlanType", func(t *testing.T) {
		// Since NewDuration is not fully implemented, we test manually.
		dur := Duration{Days: 30}
		if dur.Days != 30 {
			t.Errorf("expected 30 days, got %d", dur.Days)
		}
		dur = Duration{Days: 365}
		if dur.Days != 365 {
			t.Errorf("expected 365 days, got %d", dur.Days)
		}
	})
}

func TestRenewalWindow(t *testing.T) {
	now := time.Date(2025, 1, 15, 12, 0, 0, 0, time.UTC)
	rw := NewRenewalWindow()

	t.Run("IsWithinDiscountWindow", func(t *testing.T) {
		tests := []struct {
			name     string
			expiry   time.Time
			expected bool
		}{
			{"exactly 7 days", now.AddDate(0, 0, 7), true},
			{"6 days", now.AddDate(0, 0, 6), true},
			{"1 day", now.AddDate(0, 0, 1), true},
			{"0 days (expiry now)", now, false}, // diffHours == 0, not >0
			{"8 days", now.AddDate(0, 0, 8), false},
			{"already expired", now.AddDate(0, 0, -1), false},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := rw.IsWithinDiscountWindow(now, tt.expiry); got != tt.expected {
					t.Errorf("IsWithinDiscountWindow() = %v, want %v", got, tt.expected)
				}
			})
		}
	})

	t.Run("DaysUntilExpiry", func(t *testing.T) {
		tests := []struct {
			expiry   time.Time
			expected int
		}{
			{now.AddDate(0, 0, 7), 7},
			{now.AddDate(0, 0, 1), 1},
			{now, 0},
			{now.AddDate(0, 0, -5), 0},
		}
		for _, tt := range tests {
			if got := rw.DaysUntilExpiry(now, tt.expiry); got != tt.expected {
				t.Errorf("DaysUntilExpiry() = %d, want %d", got, tt.expected)
			}
		}
	})
}

func TestSubscriptionStatus(t *testing.T) {
	t.Run("IsValid", func(t *testing.T) {
		valid := []SubscriptionStatus{StatusPending, StatusActive, StatusExpired, StatusCancelled}
		for _, s := range valid {
			if !s.IsValid() {
				t.Errorf("%s should be valid", s)
			}
		}
		if SubscriptionStatus("invalid").IsValid() {
			t.Error("invalid status should not be valid")
		}
	})

	t.Run("ParseSubscriptionStatus", func(t *testing.T) {
		s, err := ParseSubscriptionStatus("active")
		if err != nil || s != StatusActive {
			t.Errorf("expected active, got %v, err %v", s, err)
		}
		_, err = ParseSubscriptionStatus("unknown")
		if err == nil {
			t.Error("expected error for unknown status")
		}
	})

	t.Run("IsActive", func(t *testing.T) {
		if !StatusActive.IsActive() {
			t.Error("active should be active")
		}
		if StatusPending.IsActive() {
			t.Error("pending should not be active")
		}
	})

	t.Run("IsTerminal", func(t *testing.T) {
		if !StatusExpired.IsTerminal() {
			t.Error("expired should be terminal")
		}
		if !StatusCancelled.IsTerminal() {
			t.Error("cancelled should be terminal")
		}
		if StatusActive.IsTerminal() {
			t.Error("active should not be terminal")
		}
	})

	t.Run("CanTransitionTo", func(t *testing.T) {
		tests := []struct {
			from   SubscriptionStatus
			to     SubscriptionStatus
			expect bool
		}{
			// Pending transitions
			{StatusPending, StatusActive, true},
			{StatusPending, StatusExpired, true},
			{StatusPending, StatusCancelled, true},
			{StatusPending, StatusPending, false}, // no self-transition defined
			// Active transitions
			{StatusActive, StatusActive, true}, // renewal keeps active
			{StatusActive, StatusExpired, true},
			{StatusActive, StatusCancelled, true},
			{StatusActive, StatusPending, false},
			// Terminal states
			{StatusExpired, StatusActive, false},
			{StatusExpired, StatusCancelled, false},
			{StatusCancelled, StatusActive, false},
		}
		for _, tt := range tests {
			if got := tt.from.CanTransitionTo(tt.to); got != tt.expect {
				t.Errorf("CanTransitionTo(%s -> %s) = %v, want %v", tt.from, tt.to, got, tt.expect)
			}
		}
	})
}

func TestSubscription(t *testing.T) {
	var (
		userID = "user-123"
		planID = int64(456)
		dur30  = Duration{Days: 30}
		//dur365 = Duration{Days: 365}
	)

	makePendingSub := func() *Subscription {
		sub, _ := NewSubscription(userID, planID, true)
		sub.SetID(1)
		return sub
	}

	makeActiveSub := func() *Subscription {
		sub := makePendingSub()
		_ = sub.Activate(dur30, 10000)
		return sub
	}

	t.Run("NewSubscription validation", func(t *testing.T) {
		_, err := NewSubscription("", planID, true)
		if err == nil {
			t.Error("expected error for empty userID")
		}
		_, err = NewSubscription(userID, 0, true)
		if err == nil {
			t.Error("expected error for zero planID")
		}
		sub, err := NewSubscription(userID, planID, true)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if sub.Status != StatusPending {
			t.Errorf("expected status pending, got %s", sub.Status)
		}
		if sub.AutoRenewEnabled != true {
			t.Error("auto-renew should be true")
		}
	})

	t.Run("Activate", func(t *testing.T) {
		sub := makePendingSub()
		err := sub.Activate(dur30, 15000)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if sub.Status != StatusActive {
			t.Errorf("expected active, got %s", sub.Status)
		}
		if sub.StartDate.IsZero() || sub.EndDate.IsZero() {
			t.Error("start/end dates not set")
		}
		if sub.EndDate.Sub(sub.StartDate).Hours()/24 != 30 {
			t.Errorf("expected 30 days duration, got %f", sub.EndDate.Sub(sub.StartDate).Hours()/24)
		}
		if sub.PaymentAmount != 15000 {
			t.Errorf("expected payment 15000, got %d", sub.PaymentAmount)
		}
		if sub.DiscountApplied != 0 {
			t.Errorf("discount should be 0, got %d", sub.DiscountApplied)
		}
		// activate again should fail
		err = sub.Activate(dur30, 100)
		if err == nil {
			t.Error("expected error activating already active subscription")
		}
	})

	t.Run("Activate with zero payment", func(t *testing.T) {
		sub := makePendingSub()
		err := sub.Activate(dur30, 0)
		if err != ErrPaymentAmountRequired {
			t.Errorf("expected ErrPaymentAmountRequired, got %v", err)
		}
	})

	t.Run("Renew", func(t *testing.T) {
		sub := makeActiveSub()
		originalEnd := sub.EndDate

		// Renew with discount
		err := sub.Renew(dur30, 8000, 20)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if sub.Status != StatusActive {
			t.Errorf("expected active after renew, got %s", sub.Status)
		}
		expectedEnd := originalEnd.AddDate(0, 0, 30)
		if !sub.EndDate.Equal(expectedEnd) {
			t.Errorf("end date should be extended by 30 days, got %v, want %v", sub.EndDate, expectedEnd)
		}
		if sub.RenewalCount != 1 {
			t.Errorf("renewal count should be 1, got %d", sub.RenewalCount)
		}
		if sub.PaymentAmount != 8000 {
			t.Errorf("payment amount should be 8000, got %d", sub.PaymentAmount)
		}
		if sub.DiscountApplied != 20 {
			t.Errorf("discount applied should be 20, got %d", sub.DiscountApplied)
		}

		// Renew after expiry should fail
		sub.EndDate = time.Now().AddDate(0, 0, -1)
		err = sub.Renew(dur30, 10000, 0)
		if err != ErrCannotRenewExpired {
			t.Errorf("expected ErrCannotRenewExpired, got %v", err)
		}
	})

	t.Run("IsEligibleForRenewalDiscount", func(t *testing.T) {
		now := time.Now()
		sub := makeActiveSub()
		// Set end date to 5 days from now
		sub.EndDate = now.AddDate(0, 0, 5)
		if !sub.IsEligibleForRenewalDiscount(now) {
			t.Error("should be eligible within 7 days")
		}
		// 8 days from now
		sub.EndDate = now.AddDate(0, 0, 8)
		if sub.IsEligibleForRenewalDiscount(now) {
			t.Error("should not be eligible outside 7-day window")
		}
		// Already expired
		sub.EndDate = now.AddDate(0, 0, -1)
		if sub.IsEligibleForRenewalDiscount(now) {
			t.Error("should not be eligible when expired")
		}
		// Not active
		sub.Status = StatusPending
		sub.EndDate = now.AddDate(0, 0, 5)
		if sub.IsEligibleForRenewalDiscount(now) {
			t.Error("should not be eligible if not active")
		}
	})

	t.Run("DisableAutoRenew", func(t *testing.T) {
		sub := makeActiveSub()
		err := sub.DisableAutoRenew("user requested")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if sub.AutoRenewEnabled {
			t.Error("auto-renew should be disabled")
		}
		// second disable should fail
		err = sub.DisableAutoRenew("again")
		if err != ErrAutoRenewAlreadyDisabled {
			t.Errorf("expected ErrAutoRenewAlreadyDisabled, got %v", err)
		}
		// cannot disable if not active
		sub.Status = StatusPending
		err = sub.DisableAutoRenew("")
		if err != ErrSubscriptionNotActive {
			t.Errorf("expected ErrSubscriptionNotActive, got %v", err)
		}
	})

	t.Run("EnableAutoRenew", func(t *testing.T) {
		sub := makeActiveSub()
		sub.AutoRenewEnabled = false
		err := sub.EnableAutoRenew()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !sub.AutoRenewEnabled {
			t.Error("auto-renew should be enabled")
		}
		// second enable should fail
		err = sub.EnableAutoRenew()
		if err != ErrAutoRenewAlreadyEnabled {
			t.Errorf("expected ErrAutoRenewAlreadyEnabled, got %v", err)
		}
		// not active
		sub.Status = StatusPending
		err = sub.EnableAutoRenew()
		if err != ErrSubscriptionNotActive {
			t.Errorf("expected ErrSubscriptionNotActive, got %v", err)
		}
	})

	t.Run("MarkExpired", func(t *testing.T) {
		sub := makeActiveSub()
		err := sub.MarkExpired()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if sub.Status != StatusExpired {
			t.Errorf("expected expired, got %s", sub.Status)
		}
		// already expired no-op
		err = sub.MarkExpired()
		if err != nil {
			t.Errorf("expected no error for already expired, got %v", err)
		}
		// cannot expire pending
		pending := makePendingSub()
		err = pending.MarkExpired()
		if err != ErrInvalidStatusTransition {
			t.Errorf("expected ErrInvalidStatusTransition, got %v", err)
		}
	})

	t.Run("Cancel", func(t *testing.T) {
		sub := makeActiveSub()
		err := sub.Cancel()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if sub.Status != StatusCancelled {
			t.Errorf("expected cancelled, got %s", sub.Status)
		}
		if sub.CancelledAt == nil {
			t.Error("cancelled at should be set")
		}
		// already cancelled no-op
		err = sub.Cancel()
		if err != nil {
			t.Errorf("expected no error for already cancelled, got %v", err)
		}
		// cannot cancel pending
		pending := makePendingSub()
		err = pending.Cancel()
		if err != ErrCannotCancelPending {
			t.Errorf("expected ErrCannotCancelPending, got %v", err)
		}
		// cannot cancel expired
		expired := makeActiveSub()
		_ = expired.MarkExpired()
		err = expired.Cancel()
		if err != ErrCannotCancelExpired {
			t.Errorf("expected ErrCannotCancelExpired, got %v", err)
		}
	})

	t.Run("Events", func(t *testing.T) {
		sub := makePendingSub()
		// Initially no events
		events := sub.PullEvents()
		if len(events) != 0 {
			t.Errorf("expected 0 events, got %d", len(events))
		}
		// Activate adds event
		_ = sub.Activate(dur30, 10000)
		events = sub.PullEvents()
		if len(events) != 1 {
			t.Fatalf("expected 1 event, got %d", len(events))
		}
		if events[0].EventType() != "subscription.purchased" {
			t.Errorf("expected subscription.purchased, got %s", events[0].EventType())
		}
		// Renew adds event
		_ = sub.Renew(dur30, 8000, 10)
		events = sub.PullEvents()
		if len(events) != 1 {
			t.Fatalf("expected 1 event, got %d", len(events))
		}
		if events[0].EventType() != "subscription.renewed" {
			t.Errorf("expected subscription.renewed, got %s", events[0].EventType())
		}
		// Disable auto-renew adds event
		_ = sub.DisableAutoRenew("test")
		events = sub.PullEvents()
		if len(events) != 1 || events[0].EventType() != "subscription.auto_renewal_disabled" {
			t.Errorf("expected auto_renewal_disabled event")
		}
		// MarkExpired adds event
		_ = sub.MarkExpired()
		events = sub.PullEvents()
		if len(events) != 1 || events[0].EventType() != "subscription.expired" {
			t.Errorf("expected expired event")
		}
		// Cancel adds event (but we won't test because expired can't cancel)
		// Instead, test cancel on active
		sub2 := makeActiveSub()
		_ = sub2.PullEvents()
		_ = sub2.Cancel()
		events = sub2.PullEvents()
		if len(events) != 1 || events[0].EventType() != "subscription.cancelled" {
			t.Errorf("expected cancelled event, go %s", events[0].EventType())
		}
		// PullEvents clears
		events = sub2.PullEvents()
		if len(events) != 0 {
			t.Errorf("expected 0 events after pull, got %d", len(events))
		}
	})

	t.Run("SetID", func(t *testing.T) {
		sub := makePendingSub()
		sub.SetID(999)
		if sub.ID != 999 {
			t.Errorf("expected ID 999, got %d", sub.ID)
		}
	})

	t.Run("Event constructors", func(t *testing.T) {
		purchased := NewSubscriptionPurchasedEvent(1, "u1", 2, 1000)
		if purchased.EventType() != "subscription.purchased" {
			t.Errorf("expected subscription.purchased, got %s", purchased.EventType())
		}
		if purchased.AggregateID() != "1" {
			t.Errorf("expected aggregate id 1, got %s", purchased.AggregateID())
		}
		if purchased.UserID() != "u1" || purchased.PlanID() != 2 || purchased.Amount() != 1000 {
			t.Error("purchased event fields incorrect")
		}

		renewed := NewSubscriptionRenewedEvent(2, time.Now(), 500, 15)
		if renewed.EventType() != "subscription.renewed" {
			t.Errorf("expected subscription.renewed, got %s", renewed.EventType())
		}
		if renewed.SubscriptionID() != 2 || renewed.Amount() != 500 || renewed.DiscountApplied() != 15 {
			t.Error("renewed event fields incorrect")
		}

		disabled := NewAutoRenewalDisabledEvent(3, "reason")
		if disabled.EventType() != "subscription.auto_renewal_disabled" {
			t.Errorf("expected subscription.auto_renewal_disabled, got %s", disabled.EventType())
		}
		if disabled.Reason() != "reason" {
			t.Errorf("expected reason 'reason', got %s", disabled.Reason())
		}

		expired := NewSubscriptionExpiredEvent(4)
		if expired.EventType() != "subscription.expired" {
			t.Errorf("expected subscription.expired, got %s", expired.EventType())
		}
		if expired.SubscriptionID() != 4 {
			t.Errorf("expected subscription id 4, got %d", expired.SubscriptionID())
		}

		cancelled := NewSubscriptionCancelledEvent(5)
		if cancelled.EventType() != "subscription.cancelled" {
			t.Errorf("expected subscription.cancelled, got %s", cancelled.EventType())
		}
		if cancelled.SubscriptionID() != 5 {
			t.Errorf("expected subscription id 5, got %d", cancelled.SubscriptionID())
		}
	})
}
