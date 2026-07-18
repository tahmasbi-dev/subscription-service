package infrastructure

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"subscription-service/internal/infrastructure/postgres"
	planDomain "subscription-service/internal/plan/domain"
	planInfra "subscription-service/internal/plan/infrastructure"
	subDomain "subscription-service/internal/subscription/domain"
	"subscription-service/pkg/testutil"
)

func TestSubscriptionRepo_Save(t *testing.T) {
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

	// Helper: create an active subscription.
	createActiveSub := func(userID string, planID int64, autoRenew bool, durationDays int) *subDomain.Subscription {
		sub := createPendingSub(userID, planID, autoRenew)
		duration, err := subDomain.NewDuration(durationDays)
		require.NoError(t, err)
		err = sub.Activate(duration, 10000)
		require.NoError(t, err)
		return sub
	}

	// Insert a plan for tests.
	planID := createPlan("Test Plan")

	t.Run("insert pending subscription (auto-generate ID)", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		sub := createPendingSub("user-123", planID, true)
		assert.Empty(t, sub.ID)

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)

		saved, err := subRepo.Save(ctx, tx, sub)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))

		assert.NotEmpty(t, saved.ID)
		assert.Equal(t, sub.UserID, saved.UserID)
		assert.Equal(t, sub.PlanID, saved.PlanID)
		assert.Equal(t, subDomain.StatusPending, saved.Status)
		assert.True(t, saved.AutoRenewEnabled)
		assert.Zero(t, saved.RenewalCount)
		assert.Zero(t, saved.PaymentAmount)
		assert.Zero(t, saved.DiscountApplied)
		assert.Nil(t, saved.CancelledAt)
		assert.NotZero(t, saved.CreatedAt)
		assert.NotZero(t, saved.UpdatedAt)

		// Verify via direct query.
		dbSub, err := queries.GetSubscriptionByID(ctx, postgres.ToPgUUID(saved.ID))
		require.NoError(t, err)
		assert.Equal(t, saved.UserID, dbSub.UserID)
		assert.Equal(t, saved.Status.String(), dbSub.Status)
	})

	t.Run("insert pending subscription with explicit ID (upsert)", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		explicitID := uuid.New().String()
		sub := createPendingSub("user-456", planID, false)
		sub.SetID(explicitID)

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)

		saved, err := subRepo.Save(ctx, tx, sub)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))

		assert.Equal(t, explicitID, saved.ID)

		dbSub, err := queries.GetSubscriptionByID(ctx, postgres.ToPgUUID(saved.ID))
		require.NoError(t, err)
		assert.Equal(t, explicitID, dbSub.ID.String())
	})

	t.Run("update existing subscription (activate)", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		// Insert pending.
		sub := createPendingSub("user-update", planID, true)
		tx1, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx1.Rollback(ctx)

		saved, err := subRepo.Save(ctx, tx1, sub)
		require.NoError(t, err)
		require.NoError(t, tx1.Commit(ctx))

		// Activate.
		duration, _ := subDomain.NewDuration(30)
		err = saved.Activate(duration, 20000)
		require.NoError(t, err)

		tx2, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx2.Rollback(ctx)

		updated, err := subRepo.Save(ctx, tx2, saved)
		require.NoError(t, err)
		require.NoError(t, tx2.Commit(ctx))

		assert.Equal(t, saved.ID, updated.ID)
		assert.Equal(t, subDomain.StatusActive, updated.Status)
		assert.Equal(t, int64(20000), updated.PaymentAmount)
		assert.NotZero(t, updated.StartDate)
		assert.NotZero(t, updated.EndDate)

		dbSub, err := queries.GetSubscriptionByID(ctx, postgres.ToPgUUID(saved.ID))
		require.NoError(t, err)
		assert.Equal(t, "active", dbSub.Status)
		assert.Equal(t, int64(20000), dbSub.PaymentAmount.Int64)
	})

	t.Run("renew subscription", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		sub := createActiveSub("user-renew", planID, true, 30)
		tx1, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx1.Rollback(ctx)

		saved, err := subRepo.Save(ctx, tx1, sub)
		require.NoError(t, err)
		require.NoError(t, tx1.Commit(ctx))

		// Renew.
		duration, _ := subDomain.NewDuration(30)
		err = saved.Renew(duration, 12000, 10)
		require.NoError(t, err)

		tx2, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx2.Rollback(ctx)

		updated, err := subRepo.Save(ctx, tx2, saved)
		require.NoError(t, err)
		require.NoError(t, tx2.Commit(ctx))

		assert.Equal(t, 1, updated.RenewalCount)
		assert.Equal(t, int64(12000), updated.PaymentAmount)
		assert.Equal(t, 10, updated.DiscountApplied)
		assert.NotZero(t, updated.LastRenewalDate)

		dbSub, err := queries.GetSubscriptionByID(ctx, postgres.ToPgUUID(saved.ID))
		require.NoError(t, err)
		assert.Equal(t, int32(1), dbSub.RenewalCount)
		assert.Equal(t, int64(12000), dbSub.PaymentAmount.Int64)
		assert.Equal(t, int32(10), dbSub.DiscountApplied)
	})

	t.Run("cancel subscription", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		sub := createActiveSub("user-cancel", planID, true, 30)
		tx1, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx1.Rollback(ctx)

		saved, err := subRepo.Save(ctx, tx1, sub)
		require.NoError(t, err)
		require.NoError(t, tx1.Commit(ctx))

		// Cancel.
		err = saved.Cancel()
		require.NoError(t, err)

		tx2, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx2.Rollback(ctx)

		updated, err := subRepo.Save(ctx, tx2, saved)
		require.NoError(t, err)
		require.NoError(t, tx2.Commit(ctx))

		assert.Equal(t, subDomain.StatusCancelled, updated.Status)
		assert.NotNil(t, updated.CancelledAt)

		dbSub, err := queries.GetSubscriptionByID(ctx, postgres.ToPgUUID(saved.ID))
		require.NoError(t, err)
		assert.Equal(t, "cancelled", dbSub.Status)
		assert.True(t, dbSub.CancelledAt.Valid)
	})

	t.Run("preserve domain events", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		sub := createActiveSub("user-events", planID, true, 30)
		// Do NOT pull events before saving.
		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)

		saved, err := subRepo.Save(ctx, tx, sub)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))

		// After Save, events should be preserved.
		eventsAfter := saved.PullEvents()
		assert.Len(t, eventsAfter, 1, "should have one event (purchased)")
		assert.Equal(t, "subscription.purchased", eventsAfter[0].EventType())
	})
	t.Run("error: invalid UUID format", func(t *testing.T) {
		sub := createPendingSub("user-invalid", planID, true)
		sub.SetID("not-a-uuid")

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)

		_, err = subRepo.Save(ctx, tx, sub)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not-a-uuid")
	})

	t.Run("error: foreign key violation (plan_id not exist)", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		sub := createPendingSub("user-fk", 99999, true) // non-existent plan_id

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)

		_, err = subRepo.Save(ctx, tx, sub)
		require.Error(t, err)
		// Should map to subDomain.ErrPlanInactive or similar.
		assert.ErrorIs(t, err, subDomain.ErrPlanInactive)
	})

	t.Run("error: unique constraint violation (user already has active subscription)", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		userID := "user-unique"

		// Insert first active subscription.
		sub1 := createActiveSub(userID, planID, true, 30)
		tx1, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx1.Rollback(ctx)

		_, err = subRepo.Save(ctx, tx1, sub1)
		require.NoError(t, err)
		require.NoError(t, tx1.Commit(ctx))

		// Try to insert another active subscription for same user.
		sub2 := createActiveSub(userID, planID, false, 30)
		tx2, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx2.Rollback(ctx)

		_, err = subRepo.Save(ctx, tx2, sub2)
		require.Error(t, err)
		assert.ErrorIs(t, err, subDomain.ErrSubscriptionAlreadyActive)
	})

	t.Run("error: database connection failure", func(t *testing.T) {
		sub := createPendingSub("user-conn", planID, true)
		ctxCancel, cancel := context.WithCancel(ctx)
		cancel()

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)

		// Use cancelled context to simulate DB failure.
		_, err = subRepo.Save(ctxCancel, tx, sub)
		require.Error(t, err)
	})
}
