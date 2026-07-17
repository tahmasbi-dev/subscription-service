// internal/plan/infrastructure/repo_ListAll_test.go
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

func TestPlanRepository_ListAll(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	pool, _ := testutil.SetupPostgres(t)

	queries := postgres.New(pool)
	repo := NewPlanRepository(queries)

	ctx := context.Background()

	// Helper to save a plan with a valid UUID for createdBy.
	savePlan := func(title string, planType domain.PlanType, price int64, roles []string, discount int, description string) *domain.Plan {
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

	t.Run("returns all plans", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE plan RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		p1 := savePlan("Plan One", domain.PlanTypeMonthly, 10000, []string{"customer"}, 5, "desc1")
		p2 := savePlan("Plan Two", domain.PlanTypeYearly, 20000, []string{"seller_real"}, 10, "desc2")

		plans, err := repo.ListAll(ctx)
		require.NoError(t, err)
		assert.Len(t, plans, 2)

		var found1, found2 bool
		for _, p := range plans {
			if p.ID == p1.ID {
				found1 = true
				assert.Equal(t, p1.Title, p.Title)
				assert.Equal(t, p1.Type, p.Type)
				assert.Equal(t, p1.Price.Amount(), p.Price.Amount())
				assert.Equal(t, p1.AllowedRoles, p.AllowedRoles)
				assert.Equal(t, p1.RenewalDiscount.Int(), p.RenewalDiscount.Int())
				assert.Equal(t, p1.Description, p.Description)
				assert.Equal(t, p1.CreatedBy, p.CreatedBy)
				assert.True(t, p.IsActive)
			}
			if p.ID == p2.ID {
				found2 = true
				assert.Equal(t, p2.Title, p.Title)
				assert.Equal(t, p2.Type, p.Type)
			}
		}
		assert.True(t, found1, "Plan One not found")
		assert.True(t, found2, "Plan Two not found")
	})

	t.Run("returns empty slice when no plans exist", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE plan RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		plans, err := repo.ListAll(ctx)
		require.NoError(t, err)
		assert.NotNil(t, plans)
		assert.Len(t, plans, 0)
	})

	t.Run("handles empty description", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE plan RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		p := savePlan("Empty Desc Plan", domain.PlanTypeMonthly, 5000, []string{"customer"}, 0, "")

		plans, err := repo.ListAll(ctx)
		require.NoError(t, err)

		var found bool
		for _, plan := range plans {
			if plan.ID == p.ID {
				found = true
				assert.Equal(t, "", plan.Description)
				break
			}
		}
		assert.True(t, found, "Plan with empty description not found")
	})

	t.Run("returns error on database failure", func(t *testing.T) {
		ctxCancel, cancel := context.WithCancel(ctx)
		cancel()

		plans, err := repo.ListAll(ctxCancel)
		require.Error(t, err)
		assert.Nil(t, plans)
		assert.ErrorIs(t, err, postgres.ErrUnknown)
	})

	t.Run("ListAll excludes soft-deleted plans", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE plan RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		p1 := savePlan("Active Plan", domain.PlanTypeMonthly, 1000, []string{"customer"}, 0, "desc")
		p2 := savePlan("Plan to Delete", domain.PlanTypeMonthly, 2000, []string{"customer"}, 0, "desc")

		admin := "admin"
		err = p2.Deactivate("no need", admin)
		require.NoError(t, err)

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)

		_, err = repo.Save(ctx, tx, p2)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))

		plans, err := repo.ListAll(ctx)
		require.NoError(t, err)
		assert.Len(t, plans, 1)
		assert.Equal(t, p1.ID, plans[0].ID)
	})
}
