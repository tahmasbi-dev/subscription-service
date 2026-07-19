package infrastructure

import (
	"context"
	"subscription-service/internal/infrastructure/postgres"
	planDomain "subscription-service/internal/plan/domain"
	planInfra "subscription-service/internal/plan/infrastructure"
	subDomain "subscription-service/internal/subscription/domain"
	"subscription-service/pkg/testutil"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSubscriptionRepo_GetByID(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	ctx := context.Background()
	pool, cleanup := testutil.SetupPostgres(t)
	defer cleanup()

	queries := postgres.New(pool)
	planRepo := planInfra.NewPlanRepository(queries)
	subRepo := NewSubscriptionRepo(queries)

	// Helper: create a plan so we have a valid plan_id for foreign key.
	createPlan := func(title string) int64 {
		price, _ := planDomain.NewMoney(1000, "IRR")
		discount, _ := planDomain.NewDiscountPercent(5)
		roles := []string{"customer"}
		plan, err := planDomain.NewPlan(title, planDomain.PlanTypeMonthly, price, roles, discount, true, "desc", uuid.NewString())
		require.NoError(t, err)

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)

		saved, err := planRepo.Save(ctx, tx, plan)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))
		return saved.ID
	}

	// Helper: create a pending subscription.
	createPendingSub := func(userID string, planID int64, autoRenew bool) *subDomain.Subscription {
		sub, err := subDomain.NewSubscription(userID, planID, autoRenew)
		require.NoError(t, err)
		return sub
	}

	// Helper: save a subscription.
	saveSub := func(sub *subDomain.Subscription) *subDomain.Subscription {
		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)

		saved, err := subRepo.Save(ctx, tx, sub)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))
		return saved
	}

	// Insert a plan for tests.
	planID := createPlan("Test Plan")

	t.Run("returns subscription when found", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		sub := createPendingSub("user-getbyid", planID, true)
		saved := saveSub(sub)

		retrieved, err := subRepo.GetByID(ctx, saved.ID)
		require.NoError(t, err)

		assert.Equal(t, saved.ID, retrieved.ID)
		assert.Equal(t, saved.UserID, retrieved.UserID)
		assert.Equal(t, saved.PlanID, retrieved.PlanID)
		assert.Equal(t, saved.Status, retrieved.Status)
		assert.Equal(t, saved.AutoRenewEnabled, retrieved.AutoRenewEnabled)
		assert.Equal(t, saved.RenewalCount, retrieved.RenewalCount)
		assert.Equal(t, saved.PaymentAmount, retrieved.PaymentAmount)
		assert.Equal(t, saved.DiscountApplied, retrieved.DiscountApplied)
		assert.Equal(t, saved.CreatedAt, retrieved.CreatedAt)
		assert.Equal(t, saved.UpdatedAt, retrieved.UpdatedAt)
		assert.Nil(t, retrieved.CancelledAt)
	})

	t.Run("returns error when not found", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		nonExistentID := uuid.New().String()
		_, err = subRepo.GetByID(ctx, nonExistentID)
		require.Error(t, err)
		assert.ErrorIs(t, err, subDomain.ErrSubscriptionNotFound)
	})

	t.Run("returns error for invalid UUID format", func(t *testing.T) {
		_, err := subRepo.GetByID(ctx, "not-a-valid-uuid")
		require.Error(t, err)
		assert.ErrorContains(t, err, subDomain.ErrSubscriptionNotFound.Error())
	})

	t.Run("handles database connection failure", func(t *testing.T) {
		ctxCancel, cancel := context.WithCancel(ctx)
		cancel()

		_, err := subRepo.GetByID(ctxCancel, uuid.New().String())
		require.Error(t, err)
	})
}

func TestSubscriptionRepo_GetActiveByUserID(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	ctx := context.Background()
	pool, cleanup := testutil.SetupPostgres(t)
	defer cleanup()

	queries := postgres.New(pool)
	planRepo := planInfra.NewPlanRepository(queries)
	subRepo := NewSubscriptionRepo(queries)

	// Helper: create a plan.
	createPlan := func(title string) int64 {
		price, _ := planDomain.NewMoney(1000, "IRR")
		discount, _ := planDomain.NewDiscountPercent(5)
		roles := []string{"customer"}
		plan, err := planDomain.NewPlan(title, planDomain.PlanTypeMonthly, price, roles, discount, true, "desc", uuid.NewString())
		require.NoError(t, err)

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)

		saved, err := planRepo.Save(ctx, tx, plan)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))
		return saved.ID
	}

	planID := createPlan("Test Plan")

	// Helper: create and save an active subscription.
	createAndSaveActiveSub := func(userID string, autoRenew bool, durationDays int) *subDomain.Subscription {
		sub, err := subDomain.NewSubscription(userID, planID, autoRenew)
		require.NoError(t, err)
		duration, err := subDomain.NewDuration(durationDays)
		require.NoError(t, err)
		err = sub.Activate(duration, 10000)
		require.NoError(t, err)

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)

		saved, err := subRepo.Save(ctx, tx, sub)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))
		return saved
	}

	t.Run("returns active subscription for user", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		userID := "active-user-1"
		expected := createAndSaveActiveSub(userID, true, 30)

		sub, err := subRepo.GetActiveByUserID(ctx, userID)
		require.NoError(t, err)
		assert.NotNil(t, sub)
		assert.Equal(t, expected.ID, sub.ID)
		assert.Equal(t, subDomain.StatusActive, sub.Status)
		assert.Equal(t, userID, sub.UserID)
	})

	t.Run("returns nil if user has no active subscription", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		userID := "no-active-user"
		// Insert a pending subscription (not active).
		pendingSub, err := subDomain.NewSubscription(userID, planID, false)
		require.NoError(t, err)
		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		_, err = subRepo.Save(ctx, tx, pendingSub)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))

		sub, err := subRepo.GetActiveByUserID(ctx, userID)
		require.NoError(t, err)
		assert.Nil(t, sub)
	})

	t.Run("returns nil if user has cancelled subscription only", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		userID := "cancelled-user"
		// Create active then cancel.
		sub := createAndSaveActiveSub(userID, false, 30)
		err = sub.Cancel()
		require.NoError(t, err)
		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		_, err = subRepo.Save(ctx, tx, sub)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))

		sub, err = subRepo.GetActiveByUserID(ctx, userID)
		require.NoError(t, err)
		assert.Nil(t, sub)
	})

	t.Run("returns nil for non-existent user", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		sub, err := subRepo.GetActiveByUserID(ctx, "non-existent")
		require.NoError(t, err)
		assert.Nil(t, sub)
	})

	t.Run("correctly handles multiple subscriptions (only one active per user)", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		userID := "multi-sub-user"
		// Insert active.
		active := createAndSaveActiveSub(userID, true, 30)
		// Insert a pending subscription (should not be returned).
		pending, err := subDomain.NewSubscription(userID, planID, false)
		require.NoError(t, err)
		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		_, err = subRepo.Save(ctx, tx, pending)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))

		sub, err := subRepo.GetActiveByUserID(ctx, userID)
		require.NoError(t, err)
		assert.NotNil(t, sub)
		assert.Equal(t, active.ID, sub.ID)
		assert.Equal(t, subDomain.StatusActive, sub.Status)
	})
}
