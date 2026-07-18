package domain

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDiscountPercent(t *testing.T) {
	t.Run("NewDiscountPercent valid", func(t *testing.T) {
		d, err := NewDiscountPercent(50)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if d.Int() != 50 {
			t.Errorf("expected 50, got %d", d.Int())
		}
	})

	t.Run("NewDiscountPercent invalid", func(t *testing.T) {
		_, err := NewDiscountPercent(-5)
		if err == nil {
			t.Error("expected error for negative value")
		}
		_, err = NewDiscountPercent(150)
		if err == nil {
			t.Error("expected error for >100")
		}
	})

	t.Run("IsValid", func(t *testing.T) {
		if !DiscountPercent(0).IsValid() {
			t.Error("0 should be valid")
		}
		if !DiscountPercent(100).IsValid() {
			t.Error("100 should be valid")
		}
		if DiscountPercent(-1).IsValid() {
			t.Error("-1 should be invalid")
		}
		if DiscountPercent(101).IsValid() {
			t.Error("101 should be invalid")
		}
	})

	t.Run("ToFactor", func(t *testing.T) {
		tests := []struct {
			input    DiscountPercent
			expected float64
		}{
			{0, 1.0},
			{20, 0.8},
			{100, 0.0},
		}
		for _, tt := range tests {
			if got := tt.input.ToFactor(); got != tt.expected {
				t.Errorf("ToFactor(%d) = %f, want %f", tt.input, got, tt.expected)
			}
		}
	})
}

func TestPlanType(t *testing.T) {
	t.Run("IsValid", func(t *testing.T) {
		if !PlanTypeMonthly.IsValid() {
			t.Error("monthly should be valid")
		}
		if !PlanTypeYearly.IsValid() {
			t.Error("yearly should be valid")
		}
		if PlanType("quarterly").IsValid() {
			t.Error("quarterly should be invalid")
		}
	})

	t.Run("DurationDays", func(t *testing.T) {
		if PlanTypeMonthly.DurationDays() != 30 {
			t.Errorf("monthly duration should be 30, got %d", PlanTypeMonthly.DurationDays())
		}
		if PlanTypeYearly.DurationDays() != 365 {
			t.Errorf("yearly duration should be 365, got %d", PlanTypeYearly.DurationDays())
		}
		if PlanType("invalid").DurationDays() != 0 {
			t.Error("invalid type should return 0")
		}
	})

	t.Run("ParsePlanType", func(t *testing.T) {
		pt, err := ParsePlanType("monthly")
		if err != nil || pt != PlanTypeMonthly {
			t.Errorf("expected monthly, got %v, err %v", pt, err)
		}
		pt, err = ParsePlanType("yearly")
		if err != nil || pt != PlanTypeYearly {
			t.Errorf("expected yearly, got %v, err %v", pt, err)
		}
		_, err = ParsePlanType("quarterly")
		if err == nil {
			t.Error("expected error for quarterly")
		}
	})
}

func TestMoney(t *testing.T) {
	validMoney, _ := NewMoney(1000, "IRR")
	validMoney2, _ := NewMoney(2000, "IRR")
	usdMoney, _ := NewMoney(100, "USD")

	t.Run("NewMoney validation", func(t *testing.T) {
		_, err := NewMoney(0, "IRR")
		if err == nil {
			t.Error("expected error for zero amount")
		}
		_, err = NewMoney(100, "")
		if err == nil {
			t.Error("expected error for empty currency")
		}
		// currency trimmed and upper
		m, err := NewMoney(100, "  usd  ")
		if err != nil || m.Currency() != "USD" {
			t.Errorf("expected USD, got %s", m.Currency())
		}
	})

	t.Run("Equals", func(t *testing.T) {
		m1, _ := NewMoney(100, "IRR")
		m2, _ := NewMoney(100, "IRR")
		m3, _ := NewMoney(200, "IRR")
		if !m1.Equals(m2) {
			t.Error("equal money should be equal")
		}
		if m1.Equals(m3) {
			t.Error("different amounts should not be equal")
		}
		if m1.Equals(usdMoney) {
			t.Error("different currencies should not be equal")
		}
	})

	t.Run("Add", func(t *testing.T) {
		sum, err := validMoney.Add(validMoney2)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if sum.Amount() != 3000 || sum.Currency() != "IRR" {
			t.Errorf("expected 3000 IRR, got %d %s", sum.Amount(), sum.Currency())
		}
		_, err = validMoney.Add(usdMoney)
		if err == nil {
			t.Error("expected error for different currencies")
		}
	})

	t.Run("Subtract", func(t *testing.T) {
		diff, err := validMoney2.Subtract(validMoney)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if diff.Amount() != 1000 {
			t.Errorf("expected 1000, got %d", diff.Amount())
		}
		_, err = validMoney.Subtract(validMoney2)
		if err == nil {
			t.Error("expected error for insufficient funds")
		}
		_, err = validMoney.Subtract(usdMoney)
		if err == nil {
			t.Error("expected error for different currencies")
		}
	})

	t.Run("Multiply", func(t *testing.T) {
		product, err := validMoney.Multiply(3)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if product.Amount() != 3000 {
			t.Errorf("expected 3000, got %d", product.Amount())
		}
		_, err = validMoney.Multiply(-1)
		if err == nil {
			t.Error("expected error for negative factor")
		}
	})

	t.Run("ApplyDiscount", func(t *testing.T) {
		discount, _ := NewDiscountPercent(20)
		discounted, err := validMoney.ApplyDiscount(discount)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		// 1000 * (100-20)/100 = 800
		if discounted.Amount() != 800 {
			t.Errorf("expected 800, got %d", discounted.Amount())
		}
		// 0% discount
		zero, _ := NewDiscountPercent(0)
		m, _ := discounted.ApplyDiscount(zero)
		if m.Amount() != 800 {
			t.Errorf("expected 800, got %d", m.Amount())
		}
		// invalid discount
		invalid := DiscountPercent(200)
		_, err = validMoney.ApplyDiscount(invalid)
		if err == nil {
			t.Error("expected error for invalid discount")
		}
	})
}

func TestPlan(t *testing.T) {
	price, _ := NewMoney(10000, "IRR")
	discount, _ := NewDiscountPercent(10)
	roles := []string{"seller_real", "seller_corp", "customer"}
	invalidRoles := []string{"seller_real", "invalid"}
	adminID, _ := uuid.NewUUID()
	makeValidPlan := func() *Plan {
		p, _ := NewPlan(
			"Basic Plan",
			PlanTypeMonthly,
			price,
			roles,
			discount,
			true,
			"description",
			adminID.String(),
		)
		p.SetID(1)
		return p
	}

	t.Run("NewPlan validation", func(t *testing.T) {
		tests := []struct {
			name      string
			title     string
			planType  PlanType
			price     Money
			roles     []string
			discount  DiscountPercent
			autoRenew bool
			createdBy string
			desc      string
			wantErr   error
		}{
			{"valid", "Basic", PlanTypeMonthly, price, roles, discount, true, adminID.String(), "desc", nil},
			{"empty title", "", PlanTypeMonthly, price, roles, discount, true, adminID.String(), "desc", ErrPlanTitleEmpty},
			{"empty created by", "Basic", PlanTypeMonthly, price, roles, discount, true, "", "desc", ErrCreatedByEmpty},
			{"title too short", "AB", PlanTypeMonthly, price, roles, discount, true, adminID.String(), "desc", ErrPlanTitleTooShort},
			{"title too long", "Lorem ipsum dolor sit amet, consectetuer adipiscing elit. Aenean commodo ligula eget dolor. Aenean massa. Cum sociis natoque penatibus et magnis dis parturient montes, nascetur ridiculus mus. Donec quam felis, ultricies nec, pellentesque eu, pretium quis, sem. Nulla consequat massa quis enim. Donec pede justo, fringilla vel, aliquet nec, vulputate eget, arcu. In enim justo, rhoncus ut, imperdiet a, venenatis vitae, justo. Nullam dictum felis eu pede mollis pretium. Integer tincidunt. Cras dapibus. Vivamus elementum semper nisi. Aenean vulputate eleifend tellus. Aenean leo ligula, porttitor eu, consequat vitae, eleifend ac, enim. Aliquam lorem ante, dapibus in, viverra quis, feugiat a, tellus. Phasellus viverra nulla ut metus varius laoreet. Quisque rutrum. Aenean imperdiet. Etiam ultricies nisi vel augue. Curabitur ullamcorper ultricies nisi. Nam eget dui. Etiam rhoncus. Maecenas tempus, tellus eget condimentum rhoncus, sem quam semper libero, sit amet adipiscing sem neque sed ipsum. Nam quam nunc, blandit vel, luctus pulvinar, hendrerit id, lorem. Maecenas nec odio et ante tincidunt tempus. Donec vitae sapien ut libero venenatis faucibus. Nullam quis ante. Etiam sit amet orci eget eros faucibus tincidunt. Duis leo. Sed fringilla mauris sit amet nibh. Donec sodales sagittis magna. Sed consequat, leo eget bibendum sodales, augue velit cursus nunc,", PlanTypeMonthly, price, roles, discount, true, adminID.String(), "desc", ErrPlanTitleTooLong},
			{"invalid plan type", "Basic", "quarterly", price, roles, discount, true, adminID.String(), "desc", ErrPlanTypeNotSelected},
			{"zero price", "Basic", PlanTypeMonthly, Money{}, roles, discount, true, adminID.String(), "desc", ErrInvalidPrice},
			{"empty roles", "Basic", PlanTypeMonthly, price, []string{}, discount, true, adminID.String(), "desc", ErrNoRoleSelected},
			{"invalid roles", "Basic", PlanTypeMonthly, price, invalidRoles, discount, true, adminID.String(), "desc", ErrInvalidRole},
			{"invalid discount", "Basic", PlanTypeMonthly, price, roles, DiscountPercent(200), true, adminID.String(), "desc", ErrInvalidDiscountPercent},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				_, err := NewPlan(tt.title, tt.planType, tt.price, tt.roles, tt.discount, tt.autoRenew, tt.desc, tt.createdBy)
				if !errors.Is(err, tt.wantErr) {
					t.Errorf("expected error %v, got %v", tt.wantErr, err)
				}
			})
		}
	})

	t.Run("Update", func(t *testing.T) {
		p := makeValidPlan()
		newPrice, _ := NewMoney(20000, "IRR")
		newDiscount, _ := NewDiscountPercent(20)
		newRoles := []string{"customer"}
		err := p.Update("New Title", PlanTypeYearly, newPrice, newRoles, newDiscount, false, "new desc", adminID.String())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if p.Title != "New Title" || p.Type != PlanTypeYearly || p.Price.Amount() != 20000 {
			t.Errorf("plan not updated correctly")
		}
		// Try updating inactive plan
		_ = p.Deactivate("reason", adminID.String())

		err = p.Update("Should fail", PlanTypeMonthly, price, roles, discount, true, "", adminID.String())
		if err == nil {
			t.Error("expected error updating inactive plan")
		}
		// Validation errors
		err = p.Update("", PlanTypeMonthly, price, roles, discount, true, "", adminID.String())
		if !errors.Is(err, ErrPlanNotActivated) {
			t.Errorf("expected ErrPlanTitleEmpty, got %v", err)
		}
	})

	t.Run("Update validation", func(t *testing.T) {
		p := makeValidPlan()
		newPrice, _ := NewMoney(20000, "IRR")
		newDiscount, _ := NewDiscountPercent(20)

		// Valid update
		err := p.Update("New Title", PlanTypeYearly, newPrice, []string{"customer"}, newDiscount, false, "new desc", adminID.String())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// Invalid role should now fail with ValidateRoles
		err = p.Update("New Title", PlanTypeYearly, newPrice, []string{"invalid_role"}, newDiscount, false, "new desc", adminID.String())
		if !errors.Is(err, ErrInvalidRole) {
			t.Errorf("expected ErrInvalidRole, got %v", err)
		}
	})

	t.Run("Deactivate", func(t *testing.T) {
		p := makeValidPlan()
		err := p.Deactivate("no reason", adminID.String())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if p.IsActive {
			t.Error("plan should be inactive")
		}
		// second deactivation should fail
		err = p.Deactivate("again", adminID.String())
		if !errors.Is(err, ErrPlanAlreadyDeactivated) {
			t.Errorf("expected ErrPlanAlreadyDeactivated, got %v", err)
		}
	})

	t.Run("events", func(t *testing.T) {
		p := makeValidPlan()
		// Initially no events? NewPlan doesn't add events.
		events := p.PullEvents()
		if len(events) != 0 {
			t.Errorf("expected 0 events, got %d", len(events))
		}
		// Update adds event
		_ = p.Update("updated", PlanTypeYearly, price, roles, discount, true, "", adminID.String())
		events = p.PullEvents()
		if len(events) != 1 {
			t.Fatalf("expected 1 event, got %d", len(events))
		}
		if events[0].EventType() != "plan.updated" {
			t.Errorf("expected plan.updated, got %s", events[0].EventType())
		}
		// Deactivate adds event
		p.Deactivate("reason", "admin")
		events = p.PullEvents()
		if len(events) != 1 {
			t.Fatalf("expected 1 event, got %d", len(events))
		}
		if events[0].EventType() != "plan.deactivated" {
			t.Errorf("expected plan.deactivated, got %s", events[0].EventType())
		}
		// PullEvents clears
		events = p.PullEvents()
		if len(events) != 0 {
			t.Errorf("expected 0 events after pull, got %d", len(events))
		}
	})

	t.Run("Event constructors", func(t *testing.T) {
		created := NewPlanCreatedEvent(1, "Test", PlanTypeMonthly)
		if created.EventType() != "plan.created" {
			t.Errorf("expected plan.created, got %s", created.EventType())
		}
		if created.AggregateID() != "1" {
			t.Errorf("expected aggregate id 1, got %s", created.AggregateID())
		}
		if created.Title() != "Test" || created.PlanType() != PlanTypeMonthly {
			t.Error("created event fields incorrect")
		}

		updated := NewPlanUpdatedEvent(2, "admin123")
		if updated.EventType() != "plan.updated" {
			t.Errorf("expected plan.updated, got %s", updated.EventType())
		}
		if updated.AdminID() != "admin123" {
			t.Errorf("expected admin123, got %s", updated.AdminID())
		}

		deactivated := NewPlanDeactivatedEvent(3, "expired", "admin")
		if deactivated.EventType() != "plan.deactivated" {
			t.Errorf("expected plan.deactivated, got %s", deactivated.EventType())
		}
		if deactivated.Reason() != "expired" {
			t.Errorf("expected reason expired, got %s", deactivated.Reason())
		}
	})

	t.Run("SetID", func(t *testing.T) {
		p := makeValidPlan()
		p.SetID(99)
		if p.ID != 99 {
			t.Errorf("expected ID 99, got %d", p.ID)
		}
	})

	t.Run("String representation", func(t *testing.T) {
		m, _ := NewMoney(123, "IRR")
		if m.String() != "123 IRR" {
			t.Errorf("expected '123 IRR', got %s", m.String())
		}
	})

	t.Run("Deactivate sets DeletedAt and DeletedBy", func(t *testing.T) {
		p := makeValidPlan()
		admin := "admin-456"
		err := p.Deactivate("reason", admin)
		require.NoError(t, err)

		assert.False(t, p.IsActive)
		assert.NotNil(t, p.DeletedAt)
		assert.Equal(t, admin, p.DeletedBy)
		assert.NotZero(t, p.UpdatedAt)
		assert.Equal(t, admin, p.UpdatedBy)

		// Pull events to verify event was added
		events := p.PullEvents()
		require.Len(t, events, 1)
		deactivated, ok := events[0].(*PlanDeactivated)
		require.True(t, ok)
		assert.Equal(t, "reason", deactivated.Reason())
		assert.Equal(t, admin, deactivated.AdminID())
	})

	t.Run("Restore reactivates a deactivated plan", func(t *testing.T) {
		p := makeValidPlan()
		// Deactivate first
		err := p.Deactivate("reason", "admin")
		require.NoError(t, err)
		// Clear the deactivation event
		_ = p.PullEvents()

		// Restore
		admin := "admin-789"
		err = p.Restore(admin)
		require.NoError(t, err)

		assert.True(t, p.IsActive)
		assert.Nil(t, p.DeletedAt)
		assert.Empty(t, p.DeletedBy)
		assert.NotZero(t, p.UpdatedAt)
		assert.Equal(t, admin, p.UpdatedBy)

		// Verify event – only the restore event remains
		events := p.PullEvents()
		require.Len(t, events, 1)
		restored, ok := events[0].(*PlanRestored)
		require.True(t, ok)
		assert.Equal(t, admin, restored.AdminID())
	})

	t.Run("Restore fails when plan is already active", func(t *testing.T) {
		p := makeValidPlan()
		err := p.Restore("admin")
		assert.ErrorIs(t, err, ErrPlanIsActive)
	})

	t.Run("Deactivate twice fails", func(t *testing.T) {
		p := makeValidPlan()
		err := p.Deactivate("first", "admin")
		require.NoError(t, err)

		err = p.Deactivate("second", "admin")
		assert.ErrorIs(t, err, ErrPlanAlreadyDeactivated)
	})
}

func TestValidateRoles(t *testing.T) {
	t.Run("valid roles", func(t *testing.T) {
		err := ValidateRoles([]string{"customer", "seller_real"})
		if err != nil {
			t.Errorf("expected no error, got %v", err)
		}
	})

	t.Run("empty roles", func(t *testing.T) {
		err := ValidateRoles([]string{})
		if err != ErrNoRoleSelected {
			t.Errorf("expected ErrNoRoleSelected, got %v", err)
		}
	})

	t.Run("invalid role", func(t *testing.T) {
		err := ValidateRoles([]string{"invalid_role"})
		if err == nil {
			t.Error("expected error for invalid role")
		}
		// Check that it wraps ErrInvalidRole
		if !errors.Is(err, ErrInvalidRole) {
			t.Errorf("expected wrapped ErrInvalidRole, got %v", err)
		}
	})

	t.Run("all valid roles", func(t *testing.T) {
		allRoles := []string{"customer", "seller_real", "seller_corp"}
		err := ValidateRoles(allRoles)
		if err != nil {
			t.Errorf("expected no error, got %v", err)
		}
	})

	t.Run("mix of valid and invalid", func(t *testing.T) {
		err := ValidateRoles([]string{"customer", "admin"})
		if err == nil {
			t.Error("expected error for invalid role")
		}
		if !errors.Is(err, ErrInvalidRole) {
			t.Errorf("expected wrapped ErrInvalidRole, got %v", err)
		}
	})
}
