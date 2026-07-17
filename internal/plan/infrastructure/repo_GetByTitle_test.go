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

func TestPlanRepository_GetByTitle(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	pool, _ := testutil.SetupPostgres(t)

	queries := postgres.New(pool)
	repo := NewPlanRepository(queries)
	ctx := context.Background()

	// Helper to save a plan and return the saved domain plan.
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

	t.Run("returns plan when found by title", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE plan RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		expected := savePlan("Unique Title", domain.PlanTypeMonthly, 1000, []string{"customer"}, 5, "description")

		actual, err := repo.GetByTitle(ctx, "Unique Title")
		require.NoError(t, err)
		assert.NotNil(t, actual)
		assert.Equal(t, expected.ID, actual.ID)
		assert.Equal(t, expected.Title, actual.Title)
		assert.Equal(t, expected.Type, actual.Type)
		assert.Equal(t, expected.Price.Amount(), actual.Price.Amount())
		assert.Equal(t, expected.Price.Currency(), actual.Price.Currency())
		assert.Equal(t, expected.AllowedRoles, actual.AllowedRoles)
		assert.Equal(t, expected.RenewalDiscount, actual.RenewalDiscount)
		assert.Equal(t, expected.AutoRenewDefault, actual.AutoRenewDefault)
		assert.Equal(t, expected.Description, actual.Description)
		assert.Equal(t, expected.IsActive, actual.IsActive)
		assert.Equal(t, expected.CreatedBy, actual.CreatedBy)
		assert.WithinDuration(t, expected.CreatedAt, actual.CreatedAt, 0)
		assert.WithinDuration(t, expected.UpdatedAt, actual.UpdatedAt, 0)
	})

	t.Run("returns ErrInvalidInput when title is empty", func(t *testing.T) {
		plan, err := repo.GetByTitle(ctx, "")
		require.Error(t, err)
		assert.Nil(t, plan)
		assert.ErrorIs(t, err, domain.ErrInvalidInput)
	})

	t.Run("returns ErrPlanNotFound when title does not exist", func(t *testing.T) {
		_, err := repo.GetByTitle(ctx, "NonExistentTitle")
		require.Error(t, err)
		assert.ErrorIs(t, err, domain.ErrPlanNotFound)
	})

	t.Run("returns error on database failure", func(t *testing.T) {
		ctxCancel, cancel := context.WithCancel(ctx)
		cancel()

		plan, err := repo.GetByTitle(ctxCancel, "anything")
		require.Error(t, err)
		assert.Nil(t, plan)
		// The error should be wrapped as ErrUnknown because context cancellation is not a PostgreSQL error.
		assert.ErrorIs(t, err, postgres.ErrUnknown)
	})

	t.Run("GetByTitle excludes soft-deleted plan", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE plan RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		title := "Unique Title to Delete"
		p := savePlan(title, domain.PlanTypeMonthly, 1000, []string{"customer"}, 0, "desc")

		admin := "admin"
		err = p.Deactivate("no need", admin)
		require.NoError(t, err)

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)

		_, err = repo.Save(ctx, tx, p)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))

		_, err = repo.GetByTitle(ctx, title)
		require.ErrorIs(t, err, domain.ErrPlanNotFound)
	})
}
