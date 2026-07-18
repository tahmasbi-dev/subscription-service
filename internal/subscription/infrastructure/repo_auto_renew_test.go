package infrastructure

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"subscription-service/internal/infrastructure/postgres"
	planDomain "subscription-service/internal/plan/domain"
	planInfra "subscription-service/internal/plan/infrastructure"
	subDomain "subscription-service/internal/subscription/domain"
	"subscription-service/pkg/testutil"
)

func TestSubscriptionRepo_ListAutoRenewDue(t *testing.T) {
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

	// Helper: create an active subscription with specific end_date and auto_renew setting.
	createSub := func(userID string, planID int64, endDate time.Time, autoRenew bool) *subDomain.Subscription {
		sub, err := subDomain.NewSubscription(userID, planID, autoRenew)
		require.NoError(t, err)
		// Set start date to 30 days before end date.
		startDate := endDate.Add(-30 * 24 * time.Hour)
		sub.StartDate = startDate
		sub.EndDate = endDate
		sub.Status = subDomain.StatusActive
		sub.PaymentAmount = 10000
		sub.AutoRenewEnabled = autoRenew
		sub.UpdatedAt = time.Now().UTC()
		return sub
	}

	planID := createPlan("Test Plan")

	t.Run("returns subscriptions with auto-renew due within 24 hours", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		now := time.Now().UTC()
		// Expires in 1 hour (should be within 24h) -> included.
		endDate1 := now.Add(1 * time.Hour)
		// Expires in 12 hours (within 24h) -> included.
		endDate2 := now.Add(12 * time.Hour)
		// Expires in 25 hours (outside 24h) -> excluded.
		endDate3 := now.Add(25 * time.Hour)
		// Expires in 2 hours but auto-renew disabled -> excluded.
		endDate4 := now.Add(2 * time.Hour)

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)

		sub1 := createSub("user1", planID, endDate1, true)
		sub2 := createSub("user2", planID, endDate2, true)
		sub3 := createSub("user3", planID, endDate3, true)
		sub4 := createSub("user4", planID, endDate4, false)

		_, err = subRepo.Save(ctx, tx, sub1)
		require.NoError(t, err)
		_, err = subRepo.Save(ctx, tx, sub2)
		require.NoError(t, err)
		_, err = subRepo.Save(ctx, tx, sub3)
		require.NoError(t, err)
		_, err = subRepo.Save(ctx, tx, sub4)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))

		subs, err := subRepo.ListAutoRenewDue(ctx)
		require.NoError(t, err)
		assert.Len(t, subs, 2, "should include sub1 and sub2 but not sub3 or sub4")
	})

	t.Run("includes subscriptions that have already expired (end_date <= now)", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		now := time.Now().UTC()
		endDatePast := now.Add(-2 * time.Hour) // already expired

		sub := createSub("user-past", planID, endDatePast, true)

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)
		_, err = subRepo.Save(ctx, tx, sub)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))

		subs, err := subRepo.ListAutoRenewDue(ctx)
		require.NoError(t, err)
		assert.Len(t, subs, 1, "should include expired subscription with auto-renew enabled")
	})

	t.Run("orders by end_date ASC", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		now := time.Now().UTC()
		endDate1 := now.Add(10 * time.Minute)
		endDate2 := now.Add(5 * time.Minute)
		endDate3 := now.Add(1 * time.Hour)

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)

		sub1 := createSub("user-order1", planID, endDate1, true)
		sub2 := createSub("user-order2", planID, endDate2, true)
		sub3 := createSub("user-order3", planID, endDate3, true)

		_, err = subRepo.Save(ctx, tx, sub1)
		require.NoError(t, err)
		_, err = subRepo.Save(ctx, tx, sub2)
		require.NoError(t, err)
		_, err = subRepo.Save(ctx, tx, sub3)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))

		subs, err := subRepo.ListAutoRenewDue(ctx)
		require.NoError(t, err)
		assert.Len(t, subs, 3)
		assert.Equal(t, endDate2.Unix(), subs[0].EndDate.Unix(), "earliest should be first")
		assert.Equal(t, endDate1.Unix(), subs[1].EndDate.Unix(), "second should be next")
		assert.Equal(t, endDate3.Unix(), subs[2].EndDate.Unix(), "latest should be last")
	})

	t.Run("excludes subscriptions with auto-renew disabled", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		now := time.Now().UTC()
		endDate := now.Add(1 * time.Hour)

		sub := createSub("user-no-auto", planID, endDate, false)

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)
		_, err = subRepo.Save(ctx, tx, sub)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))

		subs, err := subRepo.ListAutoRenewDue(ctx)
		require.NoError(t, err)
		assert.Empty(t, subs)
	})

	t.Run("excludes subscriptions with status not active", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		now := time.Now().UTC()
		endDate := now.Add(1 * time.Hour)

		sub := createSub("user-pending", planID, endDate, true)
		sub.Status = subDomain.StatusPending

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)
		_, err = subRepo.Save(ctx, tx, sub)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))

		subs, err := subRepo.ListAutoRenewDue(ctx)
		require.NoError(t, err)
		assert.Empty(t, subs)
	})

	t.Run("excludes soft-deleted subscriptions", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		now := time.Now().UTC()
		endDate := now.Add(1 * time.Hour)

		sub := createSub("user-deleted", planID, endDate, true)

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)
		saved, err := subRepo.Save(ctx, tx, sub)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))

		_, err = pool.Exec(ctx, "UPDATE subscription SET deleted_at = NOW() WHERE id = $1", postgres.ToPgUUID(saved.ID))
		require.NoError(t, err)

		subs, err := subRepo.ListAutoRenewDue(ctx)
		require.NoError(t, err)
		assert.Empty(t, subs)
	})

	t.Run("returns empty slice when no subscriptions match", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		subs, err := subRepo.ListAutoRenewDue(ctx)
		require.NoError(t, err)
		assert.Empty(t, subs)
	})

	t.Run("returns error on database connection failure", func(t *testing.T) {
		ctxCancel, cancel := context.WithCancel(ctx)
		cancel()

		_, err := subRepo.ListAutoRenewDue(ctxCancel)
		require.Error(t, err)
	})
}
