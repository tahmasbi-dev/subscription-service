package infrastructure

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"subscription-service/internal/infrastructure/postgres"
	"subscription-service/internal/plan/domain"
	"subscription-service/pkg/testutil"
)

func TestPlanRepository_ListByRoles(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	pool, cleanup := testutil.SetupPostgres(t)
	defer cleanup()

	queries := postgres.New(pool)
	repo := NewPlanRepository(queries)
	ctx := context.Background()

	// Helper to save an active plan.
	saveActivePlan := func(title string, planType domain.PlanType, price int64, roles []string, discount int, description string) *domain.Plan {
		createdBy := uuid.New().String()
		money, err := domain.NewMoney(price, "IRR")
		require.NoError(t, err)
		disc, err := domain.NewDiscountPercent(discount)
		require.NoError(t, err)
		plan, err := domain.NewPlan(title, planType, money, roles, disc, true, description, createdBy)
		require.NoError(t, err)

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)

		saved, err := repo.Save(ctx, tx, plan)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))
		return saved
	}

	// Helper to save an inactive plan.
	saveInactivePlan := func(title string, planType domain.PlanType, price int64, roles []string, discount int, description string) *domain.Plan {
		createdBy := uuid.New().String()
		money, err := domain.NewMoney(price, "IRR")
		require.NoError(t, err)
		disc, err := domain.NewDiscountPercent(discount)
		require.NoError(t, err)
		plan, err := domain.NewPlan(title, planType, money, roles, disc, true, description, createdBy)
		require.NoError(t, err)
		plan.IsActive = false // override to inactive

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)

		saved, err := repo.Save(ctx, tx, plan)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))
		return saved
	}

	t.Run("returns plans matching a single role", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE plan RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		p1 := saveActivePlan("Plan1", domain.PlanTypeMonthly, 1000, []string{"customer"}, 0, "")
		_ = saveActivePlan("Plan2", domain.PlanTypeYearly, 2000, []string{"seller_real"}, 0, "")
		_ = saveActivePlan("Plan3", domain.PlanTypeMonthly, 3000, []string{"seller_corp"}, 0, "")

		plans, err := repo.ListByRoles(ctx, []string{"customer"})
		require.NoError(t, err)
		assert.Len(t, plans, 1)
		assert.Equal(t, p1.ID, plans[0].ID)
	})

	t.Run("returns plans matching any of multiple roles", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE plan RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		p1 := saveActivePlan("Plan1", domain.PlanTypeMonthly, 1000, []string{"customer"}, 0, "")
		p2 := saveActivePlan("Plan2", domain.PlanTypeYearly, 2000, []string{"seller_real"}, 0, "")
		_ = saveActivePlan("Plan3", domain.PlanTypeMonthly, 3000, []string{"seller_corp"}, 0, "")

		plans, err := repo.ListByRoles(ctx, []string{"customer", "seller_real"})
		require.NoError(t, err)
		assert.Len(t, plans, 2)

		ids := []int64{plans[0].ID, plans[1].ID}
		assert.Contains(t, ids, p1.ID)
		assert.Contains(t, ids, p2.ID)
	})

	t.Run("returns empty slice when no roles match", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE plan RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		saveActivePlan("Plan1", domain.PlanTypeMonthly, 1000, []string{"customer"}, 0, "")

		plans, err := repo.ListByRoles(ctx, []string{"admin"})
		require.NoError(t, err)
		assert.Empty(t, plans)
	})

	t.Run("only returns active plans", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE plan RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		active := saveActivePlan("Active", domain.PlanTypeMonthly, 1000, []string{"customer"}, 0, "")
		_ = saveInactivePlan("Inactive", domain.PlanTypeMonthly, 2000, []string{"customer"}, 0, "")

		plans, err := repo.ListByRoles(ctx, []string{"customer"})
		require.NoError(t, err)
		assert.Len(t, plans, 1)
		assert.Equal(t, active.ID, plans[0].ID)
	})

	t.Run("returns empty slice when roles slice is empty", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE plan RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		saveActivePlan("Plan1", domain.PlanTypeMonthly, 1000, []string{"customer"}, 0, "")

		plans, err := repo.ListByRoles(ctx, []string{})
		require.NoError(t, err)
		assert.Empty(t, plans)
	})

	t.Run("returns error on database failure", func(t *testing.T) {
		ctxCancel, cancel := context.WithCancel(ctx)
		cancel()

		plans, err := repo.ListByRoles(ctxCancel, []string{"customer"})
		require.Error(t, err)
		assert.Nil(t, plans)
		assert.ErrorIs(t, err, postgres.ErrUnknown)
	})
}
