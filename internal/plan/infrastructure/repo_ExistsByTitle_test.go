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

func TestPlanRepository_ExistsByTitle(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	pool, cleanup := testutil.SetupPostgres(t)
	defer cleanup()

	queries := postgres.New(pool)
	repo := NewPlanRepository(queries)
	ctx := context.Background()

	// Helper to save a plan.
	savePlan := func(title string, planType domain.PlanType, price int64, roles []string, discount int) {
		createdBy := uuid.New().String()
		money, err := domain.NewMoney(price, "IRR")
		require.NoError(t, err)
		disc, err := domain.NewDiscountPercent(discount)
		require.NoError(t, err)
		plan, err := domain.NewPlan(title, planType, money, roles, disc, true, "", createdBy)
		require.NoError(t, err)

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)

		_, err = repo.Save(ctx, tx, plan)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))
	}

	t.Run("returns true when title exists", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE plan RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		savePlan("Existing Title", domain.PlanTypeMonthly, 1000, []string{"customer"}, 5)

		exists, err := repo.ExistsByTitle(ctx, "Existing Title")
		require.NoError(t, err)
		assert.True(t, exists)
	})

	t.Run("returns false when title does not exist", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE plan RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		exists, err := repo.ExistsByTitle(ctx, "NonExistent")
		require.NoError(t, err)
		assert.False(t, exists)
	})

	t.Run("returns error on database failure", func(t *testing.T) {
		ctxCancel, cancel := context.WithCancel(ctx)
		cancel()

		exists, err := repo.ExistsByTitle(ctxCancel, "anything")
		require.Error(t, err)
		assert.False(t, exists)
		assert.ErrorIs(t, err, postgres.ErrUnknown)
	})

	t.Run("handles empty title", func(t *testing.T) {
		exists, err := repo.ExistsByTitle(ctx, "")
		require.NoError(t, err)
		assert.False(t, exists)
	})

	t.Run("title is case-sensitive", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE plan RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		savePlan("CaseSensitive", domain.PlanTypeMonthly, 1000, []string{"customer"}, 5)

		exists, err := repo.ExistsByTitle(ctx, "casesensitive") // different case
		require.NoError(t, err)
		assert.False(t, exists) // PostgreSQL uses case-sensitive equality by default
	})

	t.Run("ExistsByTitle excludes soft-deleted plan", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE plan RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		title := "Unique Title to Delete"
		savePlan(title, domain.PlanTypeMonthly, 1000, []string{"customer"}, 0)

		p, err := repo.GetByTitle(ctx, title)
		require.NoError(t, err)

		admin := "admin"
		err = p.Deactivate("no need", admin)
		require.NoError(t, err)

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)

		_, err = repo.Save(ctx, tx, p)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))

		exists, err := repo.ExistsByTitle(ctx, title)
		require.NoError(t, err)
		assert.False(t, exists)
	})
}
