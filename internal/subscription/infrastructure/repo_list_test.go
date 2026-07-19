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

func TestSubscriptionRepo_ListByStatusAndEndDate(t *testing.T) {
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

	// Helper: create a subscription with a specific status and end date.
	createSubWithStatusAndEndDate := func(userID string, planID int64, status subDomain.SubscriptionStatus, endDate time.Time) *subDomain.Subscription {
		// Create a pending subscription.
		sub, err := subDomain.NewSubscription(userID, planID, true)
		require.NoError(t, err)
		// Manually set status and dates (bypass domain validation for testing)
		sub.Status = status
		sub.StartDate = endDate.Add(-30 * 24 * time.Hour) // ensure start < end
		sub.EndDate = endDate
		sub.PaymentAmount = 10000
		sub.DiscountApplied = 0
		sub.CreatedAt = time.Now().UTC()
		sub.UpdatedAt = time.Now().UTC()
		return sub
	}

	planID := createPlan("Test Plan")

	t.Run("returns matching subscriptions for given status and end date", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		now := time.Now().UTC().Truncate(time.Second)
		endDate1 := now.Add(10 * 24 * time.Hour).UTC()
		endDate2 := now.Add(20 * 24 * time.Hour).UTC()

		sub1 := createSubWithStatusAndEndDate("user1", planID, subDomain.StatusActive, endDate1)
		sub2 := createSubWithStatusAndEndDate("user2", planID, subDomain.StatusActive, endDate1)
		sub3 := createSubWithStatusAndEndDate("user3", planID, subDomain.StatusActive, endDate2)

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

		subs, err := subRepo.ListByStatusAndEndDate(ctx, subDomain.StatusActive, endDate1)
		require.NoError(t, err)
		assert.Len(t, subs, 2)
		for _, sub := range subs {
			// Use Equal to compare times (ignores timezone)
			assert.True(t, sub.EndDate.Equal(endDate1), "expected end date %v, got %v", endDate1, sub.EndDate)
		}
	})

	t.Run("returns matching subscriptions for expired status", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		now := time.Now().UTC().Truncate(time.Second)
		endDate := now.Add(-10 * 24 * time.Hour).UTC()

		sub := createSubWithStatusAndEndDate("user-expired", planID, subDomain.StatusExpired, endDate)
		sub.Status = subDomain.StatusExpired

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)
		_, err = subRepo.Save(ctx, tx, sub)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))

		subs, err := subRepo.ListByStatusAndEndDate(ctx, subDomain.StatusExpired, endDate)
		require.NoError(t, err)
		assert.Len(t, subs, 1)
		assert.True(t, subs[0].EndDate.Equal(endDate))
	})

	t.Run("returns subscriptions ordered by id ascending", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		now := time.Now().UTC().Truncate(time.Second)
		endDate := now.Add(10 * 24 * time.Hour).UTC()

		subs := []*subDomain.Subscription{
			createSubWithStatusAndEndDate("user-order1", planID, subDomain.StatusActive, endDate),
			createSubWithStatusAndEndDate("user-order2", planID, subDomain.StatusActive, endDate),
			createSubWithStatusAndEndDate("user-order3", planID, subDomain.StatusActive, endDate),
		}

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)
		var saved []*subDomain.Subscription
		for _, sub := range subs {
			s, err := subRepo.Save(ctx, tx, sub)
			require.NoError(t, err)
			saved = append(saved, s)
		}
		require.NoError(t, tx.Commit(ctx))

		result, err := subRepo.ListByStatusAndEndDate(ctx, subDomain.StatusActive, endDate)
		require.NoError(t, err)
		assert.Len(t, result, 3)

		// Check that IDs are in ascending order (lexicographically for UUIDs).
		for i := 1; i < len(result); i++ {
			// Compare string representations
			assert.Less(t, result[i-1].ID, result[i].ID, "IDs should be in ascending order")
		}
	})

	t.Run("returns empty slice when no subscriptions match", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		now := time.Now().UTC().Truncate(time.Second)
		endDate := now.Add(10 * 24 * time.Hour).UTC()

		subs, err := subRepo.ListByStatusAndEndDate(ctx, subDomain.StatusActive, endDate)
		require.NoError(t, err)
		assert.Empty(t, subs)
	})

	t.Run("ignores subscriptions with different status", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		now := time.Now().UTC().Truncate(time.Second)
		endDate := now.Add(10 * 24 * time.Hour).UTC()

		sub := createSubWithStatusAndEndDate("user-pending", planID, subDomain.StatusPending, endDate)

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)
		_, err = subRepo.Save(ctx, tx, sub)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))

		subs, err := subRepo.ListByStatusAndEndDate(ctx, subDomain.StatusActive, endDate)
		require.NoError(t, err)
		assert.Empty(t, subs)
	})

	t.Run("ignores soft-deleted subscriptions", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		now := time.Now().UTC().Truncate(time.Second)
		endDate := now.Add(10 * 24 * time.Hour).UTC()

		sub := createSubWithStatusAndEndDate("user-deleted", planID, subDomain.StatusActive, endDate)

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)
		saved, err := subRepo.Save(ctx, tx, sub)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))

		_, err = pool.Exec(ctx, "UPDATE subscription SET deleted_at = NOW() WHERE id = $1", postgres.ToPgUUID(saved.ID))
		require.NoError(t, err)

		subs, err := subRepo.ListByStatusAndEndDate(ctx, subDomain.StatusActive, endDate)
		require.NoError(t, err)
		assert.Empty(t, subs)
	})

	t.Run("returns error on database connection failure", func(t *testing.T) {
		ctxCancel, cancel := context.WithCancel(ctx)
		cancel()

		_, err := subRepo.ListByStatusAndEndDate(ctxCancel, subDomain.StatusActive, time.Now())
		require.Error(t, err)
	})
}

func TestSubscriptionRepo_ListSubscriptions(t *testing.T) {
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

	// Create a plan.
	planID := createPlan("Test Plan")

	t.Run("no filters returns all subscriptions", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		// Insert 3 subscriptions with different users/statuses.
		users := []string{"user-a", "user-b", "user-c"}
		for i, u := range users {
			var sub *subDomain.Subscription
			if i == 0 {
				sub = createActiveSub(u, planID, true, 30) // active
			} else if i == 1 {
				sub = createPendingSub(u, planID, false) // pending
			} else {
				sub = createActiveSub(u, planID, false, 30)
				sub.Cancel() // cancel
				// Need to set cancelled_at manually? domain does it.
				_ = sub.Cancel()
			}
			tx, err := pool.Begin(ctx)
			require.NoError(t, err)
			_, err = subRepo.Save(ctx, tx, sub)
			require.NoError(t, err)
			require.NoError(t, tx.Commit(ctx))
		}

		filters := subDomain.ListFilters{
			Limit:  10,
			Offset: 0,
		}
		subs, total, err := subRepo.ListSubscriptions(ctx, filters)
		require.NoError(t, err)
		assert.Equal(t, int64(3), total)
		assert.Len(t, subs, 3)
	})

	t.Run("filter by user_id", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		user1 := "user-filter1"
		user2 := "user-filter2"

		sub1 := createActiveSub(user1, planID, true, 30) // active
		sub2 := createPendingSub(user1, planID, false)   // pending – not active
		sub3 := createActiveSub(user2, planID, true, 30) // active, different user

		for _, sub := range []*subDomain.Subscription{sub1, sub2, sub3} {
			tx, err := pool.Begin(ctx)
			require.NoError(t, err)
			_, err = subRepo.Save(ctx, tx, sub)
			require.NoError(t, err)
			require.NoError(t, tx.Commit(ctx))
		}

		filters := subDomain.ListFilters{
			UserID: user1,
			Limit:  10,
			Offset: 0,
		}
		subs, total, err := subRepo.ListSubscriptions(ctx, filters)
		require.NoError(t, err)
		assert.Equal(t, int64(2), total)
		assert.Len(t, subs, 2)
		for _, s := range subs {
			assert.Equal(t, user1, s.UserID)
		}
	})

	t.Run("filter by status", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		// Insert active, pending, cancelled.
		subActive := createActiveSub("status-active", planID, true, 30)
		subPending := createPendingSub("status-pending", planID, false)
		subCancelled := createActiveSub("status-cancelled", planID, false, 30)
		_ = subCancelled.Cancel()

		for _, sub := range []*subDomain.Subscription{subActive, subPending, subCancelled} {
			tx, err := pool.Begin(ctx)
			require.NoError(t, err)
			_, err = subRepo.Save(ctx, tx, sub)
			require.NoError(t, err)
			require.NoError(t, tx.Commit(ctx))
		}

		filters := subDomain.ListFilters{
			Status: subDomain.StatusActive,
			Limit:  10,
			Offset: 0,
		}
		subs, total, err := subRepo.ListSubscriptions(ctx, filters)
		require.NoError(t, err)
		assert.Equal(t, int64(1), total)
		assert.Len(t, subs, 1)
		assert.Equal(t, subDomain.StatusActive, subs[0].Status)
	})

	t.Run("filter by plan_id", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		// Create two plans.
		plan1 := createPlan("Plan A")
		plan2 := createPlan("Plan B")

		sub1 := createActiveSub("plan-user1", plan1, true, 30)
		sub2 := createActiveSub("plan-user2", plan1, false, 30)
		sub3 := createActiveSub("plan-user3", plan2, true, 30)

		for _, sub := range []*subDomain.Subscription{sub1, sub2, sub3} {
			tx, err := pool.Begin(ctx)
			require.NoError(t, err)
			_, err = subRepo.Save(ctx, tx, sub)
			require.NoError(t, err)
			require.NoError(t, tx.Commit(ctx))
		}

		filters := subDomain.ListFilters{
			PlanID: plan1,
			Limit:  10,
			Offset: 0,
		}
		subs, total, err := subRepo.ListSubscriptions(ctx, filters)
		require.NoError(t, err)
		assert.Equal(t, int64(2), total)
		assert.Len(t, subs, 2)
		for _, s := range subs {
			assert.Equal(t, plan1, s.PlanID)
		}
	})

	t.Run("pagination with positive limit", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		sub := createActiveSub("user-zero", planID, true, 30)
		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		_, err = subRepo.Save(ctx, tx, sub)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))

		filters := subDomain.ListFilters{Limit: 1, Offset: 0}
		subs, total, err := subRepo.ListSubscriptions(ctx, filters)
		require.NoError(t, err)
		assert.Equal(t, int64(1), total)
		assert.Len(t, subs, 1)
	})

	t.Run("empty result", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		filters := subDomain.ListFilters{
			UserID: "non-existent",
			Limit:  10,
			Offset: 0,
		}
		subs, total, err := subRepo.ListSubscriptions(ctx, filters)
		require.NoError(t, err)
		assert.Equal(t, int64(0), total)
		assert.Empty(t, subs)
	})

}
