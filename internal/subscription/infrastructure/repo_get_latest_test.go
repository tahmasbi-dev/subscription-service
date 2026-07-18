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

func TestSubscriptionRepo_GetLatestByUserID(t *testing.T) {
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

	planID := createPlan("Test Plan")

	t.Run("returns the latest subscription when multiple exist", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		userID := "user-latest-multiple"
		// Create and save two subscriptions with different IDs (order by id DESC).
		sub1 := createPendingSub(userID, planID, true)
		_ = saveSub(sub1)

		sub2 := createPendingSub(userID, planID, false)
		saved2 := saveSub(sub2)

		// The latest should be the one with the highest ID (since ORDER BY id DESC).
		latest, err := subRepo.GetLatestByUserID(ctx, userID)
		require.NoError(t, err)
		require.NotNil(t, latest)

		// saved2 was saved later, so its ID should be greater.
		assert.Equal(t, saved2.ID, latest.ID)
	})

	t.Run("returns the only subscription for a user", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		userID := "user-latest-single"
		sub := createPendingSub(userID, planID, true)
		saved := saveSub(sub)

		latest, err := subRepo.GetLatestByUserID(ctx, userID)
		require.NoError(t, err)
		require.NotNil(t, latest)
		assert.Equal(t, saved.ID, latest.ID)
		assert.Equal(t, saved.UserID, latest.UserID)
		assert.Equal(t, saved.PlanID, latest.PlanID)
		assert.Equal(t, saved.Status, latest.Status)
	})

	t.Run("returns nil, nil when user has no subscriptions", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		latest, err := subRepo.GetLatestByUserID(ctx, "user-no-sub")
		require.NoError(t, err)
		assert.Nil(t, latest)
	})

	t.Run("ignores soft-deleted subscriptions", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE subscription RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		userID := "user-deleted"
		sub := createPendingSub(userID, planID, true)
		saved := saveSub(sub)

		// Soft-delete the subscription (we need to update deleted_at).
		// We'll directly update the DB to simulate soft-delete.
		_, err = pool.Exec(ctx, "UPDATE subscription SET deleted_at = NOW() WHERE id = $1", postgres.ToPgUUID(saved.ID))
		require.NoError(t, err)

		latest, err := subRepo.GetLatestByUserID(ctx, userID)
		require.NoError(t, err)
		assert.Nil(t, latest)
	})

	t.Run("returns error on database connection failure", func(t *testing.T) {
		ctxCancel, cancel := context.WithCancel(ctx)
		cancel()

		_, err := subRepo.GetLatestByUserID(ctxCancel, "any-user")
		require.Error(t, err)
	})
}
