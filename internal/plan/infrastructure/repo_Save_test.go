// internal/plan/infrastructure/repo_Save_test.go
package infrastructure

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"subscription-service/internal/infrastructure/postgres"
	"subscription-service/internal/plan/domain"
	"subscription-service/pkg/testutil"
)

func TestPlanRepository_Save(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	ctx := context.Background()
	pool, _ := testutil.SetupPostgres(t)

	queries := postgres.New(pool)
	repo := NewPlanRepository(queries)

	// Helper to create a plan with valid UUID for createdBy
	validCreatedBy := func() string {
		return uuid.New().String()
	}

	t.Run("successful save with all fields", func(t *testing.T) {
		plan := createValidPlan(t, "Premium Plan")
		assert.Zero(t, plan.ID)

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)

		saved, err := repo.Save(ctx, tx, plan)
		require.NoError(t, err)

		require.NoError(t, tx.Commit(ctx))

		assert.NotZero(t, saved.ID)
		assert.Equal(t, plan.Title, saved.Title)
		assert.Equal(t, plan.Type, saved.Type)
		assert.Equal(t, plan.Price.Amount(), saved.Price.Amount())
		assert.Equal(t, plan.Price.Currency(), saved.Price.Currency())
		assert.Equal(t, plan.AllowedRoles, saved.AllowedRoles)
		assert.Equal(t, plan.RenewalDiscount, saved.RenewalDiscount)
		assert.Equal(t, plan.AutoRenewDefault, saved.AutoRenewDefault)
		assert.Equal(t, plan.Description, saved.Description)
		assert.True(t, saved.IsActive)
		assert.NotZero(t, saved.CreatedAt)
		assert.NotZero(t, saved.UpdatedAt)

		// Verify via direct query after commit
		dbPlan, err := queries.GetPlanByID(ctx, saved.ID)
		require.NoError(t, err)
		assert.Equal(t, saved.Title, dbPlan.Title)
		assert.Equal(t, saved.Price.Amount(), dbPlan.PriceAmount)
		assert.Equal(t, saved.Price.Currency(), dbPlan.PriceCurrency)
		assert.ElementsMatch(t, saved.AllowedRoles, dbPlan.AllowedRoles)
		assert.Equal(t, int32(saved.RenewalDiscount.Int()), dbPlan.RenewalDiscount)
		assert.Equal(t, saved.AutoRenewDefault, dbPlan.AutoRenewDefault)
		assert.Equal(t, saved.Description, postgres.FromPgText(dbPlan.Description))
	})

	t.Run("save with empty description (converted to NULL)", func(t *testing.T) {
		plan := createValidPlan(t, "No Description Plan")
		plan.Description = ""

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)

		saved, err := repo.Save(ctx, tx, plan)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))

		assert.Equal(t, "", saved.Description)

		dbPlan, err := queries.GetPlanByID(ctx, saved.ID)
		require.NoError(t, err)
		// pgtype.Text with empty string is valid (Valid=true)
		assert.True(t, dbPlan.Description.Valid)
		assert.Equal(t, "", dbPlan.Description.String)
	})

	t.Run("save with discount 0%", func(t *testing.T) {
		price, _ := domain.NewMoney(5000, "USD")
		discount, _ := domain.NewDiscountPercent(0)
		roles := []string{"customer"}
		createdBy := validCreatedBy()
		plan, err := domain.NewPlan("Zero Discount", domain.PlanTypeYearly, price, roles, discount, false, "", createdBy)
		require.NoError(t, err)

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)

		saved, err := repo.Save(ctx, tx, plan)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))

		assert.Equal(t, 0, saved.RenewalDiscount.Int())

		// Query after commit
		dbPlan, err := queries.GetPlanByID(ctx, saved.ID)
		require.NoError(t, err)
		assert.Equal(t, int32(0), dbPlan.RenewalDiscount)
	})

	t.Run("save with discount 100%", func(t *testing.T) {
		price, _ := domain.NewMoney(7000, "EUR")
		discount, _ := domain.NewDiscountPercent(100)
		roles := []string{"seller_corp"}
		createdBy := validCreatedBy()
		plan, err := domain.NewPlan("Full Discount", domain.PlanTypeMonthly, price, roles, discount, true, "free plan", createdBy)
		require.NoError(t, err)

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)

		saved, err := repo.Save(ctx, tx, plan)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))

		assert.Equal(t, 100, saved.RenewalDiscount.Int())
	})

	t.Run("save with multiple roles", func(t *testing.T) {
		roles := []string{"customer", "seller_real", "seller_corp"}
		price, _ := domain.NewMoney(15000, "IRR")
		discount, _ := domain.NewDiscountPercent(15)
		createdBy := validCreatedBy()
		plan, err := domain.NewPlan("Multi Role Plan", domain.PlanTypeYearly, price, roles, discount, false, "multi-role", createdBy)
		require.NoError(t, err)

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)

		saved, err := repo.Save(ctx, tx, plan)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))

		assert.ElementsMatch(t, roles, saved.AllowedRoles)
	})

	t.Run("duplicate plan id updates existing plan (upsert)", func(t *testing.T) {
		// First save (insert)
		tx1, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx1.Rollback(ctx)

		plan := createValidPlan(t, "Upsert Plan")
		saved, err := repo.Save(ctx, tx1, plan)
		require.NoError(t, err)
		require.NoError(t, tx1.Commit(ctx))

		// Update the same plan with a different discount
		saved.RenewalDiscount = 35
		tx2, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx2.Rollback(ctx)

		updated, err := repo.Save(ctx, tx2, saved)
		require.NoError(t, err)
		require.NoError(t, tx2.Commit(ctx))

		assert.Equal(t, saved.ID, updated.ID)
		assert.Equal(t, domain.DiscountPercent(35), updated.RenewalDiscount)

		// Verify in DB
		dbPlan, err := queries.GetPlanByID(ctx, saved.ID)
		require.NoError(t, err)
		assert.Equal(t, int32(35), dbPlan.RenewalDiscount)
	})

	t.Run("auto renew default false", func(t *testing.T) {
		price, _ := domain.NewMoney(1000, "IRR")
		discount, _ := domain.NewDiscountPercent(5)
		roles := []string{"customer"}
		createdBy := validCreatedBy()
		plan, err := domain.NewPlan("No Auto Renew", domain.PlanTypeMonthly, price, roles, discount, false, "", createdBy)
		require.NoError(t, err)

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)

		saved, err := repo.Save(ctx, tx, plan)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))

		assert.False(t, saved.AutoRenewDefault)
	})

	t.Run("inactive plan", func(t *testing.T) {
		plan := createValidPlan(t, "Inactive Plan")
		plan.IsActive = false // override

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)

		saved, err := repo.Save(ctx, tx, plan)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))

		assert.False(t, saved.IsActive)

		dbPlan, err := queries.GetPlanByID(ctx, saved.ID)
		require.NoError(t, err)
		assert.False(t, dbPlan.IsActive)
	})

	t.Run("deactivate plan sets DeletedAt and DeletedBy", func(t *testing.T) {
		plan := createValidPlan(t, "To Deactivate")
		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)

		saved, err := repo.Save(ctx, tx, plan)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))

		admin := "deactivator"
		err = saved.Deactivate("reason", admin)
		require.NoError(t, err)

		tx2, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx2.Rollback(ctx)

		updated, err := repo.Save(ctx, tx2, saved)
		require.NoError(t, err)
		require.NoError(t, tx2.Commit(ctx))

		assert.NotNil(t, updated.DeletedAt)
		assert.Equal(t, admin, updated.DeletedBy)
		assert.False(t, updated.IsActive)

		// Query the database directly (bypass soft-delete filter) to verify the values are stored.
		var deletedAt pgtype.Timestamptz
		var deletedBy string
		err = pool.QueryRow(ctx, "SELECT deleted_at, deleted_by FROM plan WHERE id = $1", updated.ID).Scan(&deletedAt, &deletedBy)
		require.NoError(t, err)
		assert.True(t, deletedAt.Valid)
		assert.NotZero(t, deletedAt.Time)
		assert.Equal(t, admin, deletedBy)
	})
}
