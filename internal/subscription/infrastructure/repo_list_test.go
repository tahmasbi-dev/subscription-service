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
