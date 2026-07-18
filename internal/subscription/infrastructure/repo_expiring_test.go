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

func TestSubscriptionRepo_ListExpiringInDays(t *testing.T) {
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

	// Helper: create an active subscription with a specific end date (UTC).
	createActiveSubWithEndDate := func(userID string, planID int64, endDate time.Time) *subDomain.Subscription {
		sub, err := subDomain.NewSubscription(userID, planID, true)
		require.NoError(t, err)
		// Set start date to 30 days before end date to satisfy end > start.
		startDate := endDate.Add(-30 * 24 * time.Hour)
		sub.StartDate = startDate
		sub.EndDate = endDate
		sub.Status = subDomain.StatusActive
		sub.PaymentAmount = 10000
		sub.UpdatedAt = time.Now().UTC()
		return sub
	}

	planID := createPlan("Test Plan")

	t.Run("returns subscriptions expiring in exactly the given number of days", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		// Use UTC for all comparisons.
		now := time.Now().UTC()
		today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		endDateToday := today
		endDateTomorrow := today.Add(24 * time.Hour)
		endDateDayAfter := today.Add(48 * time.Hour)

		sub1 := createActiveSubWithEndDate("user1", planID, endDateToday)
		sub2 := createActiveSubWithEndDate("user2", planID, endDateTomorrow)
		sub3 := createActiveSubWithEndDate("user3", planID, endDateDayAfter)

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)
		_, err = subRepo.Save(ctx, tx, sub1)
		require.NoError(t, err)
		_, err = subRepo.Save(ctx, tx, sub2)
		require.NoError(t, err)
		_, err = subRepo.Save(ctx, tx, sub3)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))

		// Test days = 1 (tomorrow)
		subs, err := subRepo.ListExpiringInDays(ctx, 1)
		require.NoError(t, err)
		assert.Len(t, subs, 1)
		assert.True(t, subs[0].EndDate.Equal(endDateTomorrow), "endDate mismatch for days=1")

		// Test days = 0 (today)
		subs, err = subRepo.ListExpiringInDays(ctx, 0)
		require.NoError(t, err)
		assert.Len(t, subs, 1)
		assert.True(t, subs[0].EndDate.Equal(endDateToday), "endDate mismatch for days=0")

		// Test days = 2 (day after tomorrow)
		subs, err = subRepo.ListExpiringInDays(ctx, 2)
		require.NoError(t, err)
		assert.Len(t, subs, 1)
		assert.True(t, subs[0].EndDate.Equal(endDateDayAfter), "endDate mismatch for days=2")
	})

	t.Run("orders by end_date ascending within same day", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		now := time.Now().UTC()
		today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		// Create 3 subscriptions expiring today with different times.
		endDate1 := today.Add(1 * time.Hour)
		endDate2 := today.Add(2 * time.Hour)
		endDate3 := today.Add(3 * time.Hour)

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)
		sub1 := createActiveSubWithEndDate("user-order1", planID, endDate1)
		sub2 := createActiveSubWithEndDate("user-order2", planID, endDate2)
		sub3 := createActiveSubWithEndDate("user-order3", planID, endDate3)
		_, err = subRepo.Save(ctx, tx, sub1)
		require.NoError(t, err)
		_, err = subRepo.Save(ctx, tx, sub2)
		require.NoError(t, err)
		_, err = subRepo.Save(ctx, tx, sub3)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))

		subs, err := subRepo.ListExpiringInDays(ctx, 0)
		require.NoError(t, err)
		assert.Len(t, subs, 3)
		assert.True(t, subs[0].EndDate.Equal(endDate1), "first endDate mismatch")
		assert.True(t, subs[1].EndDate.Equal(endDate2), "second endDate mismatch")
		assert.True(t, subs[2].EndDate.Equal(endDate3), "third endDate mismatch")
	})

	t.Run("ignores subscriptions with different status", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		now := time.Now().UTC()
		tomorrow := now.Add(24 * time.Hour).Truncate(24 * time.Hour)
		sub := createActiveSubWithEndDate("user-pending", planID, tomorrow)
		sub.Status = subDomain.StatusPending

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)
		_, err = subRepo.Save(ctx, tx, sub)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))

		subs, err := subRepo.ListExpiringInDays(ctx, 1)
		require.NoError(t, err)
		assert.Empty(t, subs)
	})

	t.Run("ignores soft-deleted subscriptions", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		now := time.Now().UTC()
		tomorrow := now.Add(24 * time.Hour).Truncate(24 * time.Hour)
		sub := createActiveSubWithEndDate("user-deleted", planID, tomorrow)

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)
		saved, err := subRepo.Save(ctx, tx, sub)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))

		_, err = pool.Exec(ctx, "UPDATE subscription SET deleted_at = NOW() WHERE id = $1", postgres.ToPgUUID(saved.ID))
		require.NoError(t, err)

		subs, err := subRepo.ListExpiringInDays(ctx, 1)
		require.NoError(t, err)
		assert.Empty(t, subs)
	})

	t.Run("returns empty slice when no subscriptions match", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		subs, err := subRepo.ListExpiringInDays(ctx, 5)
		require.NoError(t, err)
		assert.Empty(t, subs)
	})

	t.Run("returns empty for negative days", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		subs, err := subRepo.ListExpiringInDays(ctx, -1)
		require.NoError(t, err)
		assert.Empty(t, subs)
	})

	t.Run("returns empty for large days", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		subs, err := subRepo.ListExpiringInDays(ctx, 999)
		require.NoError(t, err)
		assert.Empty(t, subs)
	})

	t.Run("returns error on database connection failure", func(t *testing.T) {
		ctxCancel, cancel := context.WithCancel(ctx)
		cancel()

		_, err := subRepo.ListExpiringInDays(ctxCancel, 5)
		require.Error(t, err)
	})
}
