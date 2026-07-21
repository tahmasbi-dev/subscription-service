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

// createValidPlan Helper to create a valid domain plan
func createValidPlan(t *testing.T, title string) *domain.Plan {
	price, _ := domain.NewMoney(10000, "IRR")
	discount, _ := domain.NewDiscountPercent(10)
	roles := []string{"customer", "seller_real"}
	adminID, _ := uuid.NewUUID()

	plan, err := domain.NewPlan(title, domain.PlanTypeMonthly, price, roles, discount, true, "description", adminID.String())
	require.NoError(t, err)
	return plan
}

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

func TestPlanRepository_Restore(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	pool, cleanup := testutil.SetupPostgres(t)
	defer cleanup()

	queries := postgres.New(pool)
	repo := NewPlanRepository(queries)
	ctx := context.Background()

	// Helper: create and save a plan, return its ID and domain object.
	createPlan := func(title string) *domain.Plan {
		createdBy := uuid.New().String()
		money, _ := domain.NewMoney(1000, "IRR")
		discount, _ := domain.NewDiscountPercent(5)
		plan, err := domain.NewPlan(title, domain.PlanTypeMonthly, money, []string{"customer"}, discount, true, "", createdBy)
		require.NoError(t, err)

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)

		saved, err := repo.Save(ctx, tx, plan)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))
		return saved
	}

	// Helper: soft‑delete a plan directly in DB (for testing).
	softDeletePlan := func(id int64, deletedBy string) {
		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)

		_, err = tx.Exec(ctx, "UPDATE plan SET deleted_at = NOW(), deleted_by = $1 WHERE id = $2", deletedBy, id)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))
	}

	t.Run("successfully restores a soft-deleted plan", func(t *testing.T) {
		// 1. Create a plan
		plan := createPlan("Restore Me")
		id := plan.ID

		// 2. Soft‑delete it
		admin := "deleter"
		softDeletePlan(id, admin)

		// 3. Restore it
		err := repo.Restore(ctx, id)
		require.NoError(t, err)

		// 4. Verify it's restored (deleted_at NULL, deleted_by empty)
		var deletedAt pgtype.Timestamptz
		var deletedBy pgtype.Text
		err = pool.QueryRow(ctx, "SELECT deleted_at, deleted_by FROM plan WHERE id = $1", id).Scan(&deletedAt, &deletedBy)
		require.NoError(t, err)
		assert.False(t, deletedAt.Valid) // NULL
		assert.False(t, deletedBy.Valid) // NULL (empty string in domain)

		// 5. Also verify that GetByID returns it now (since it's no longer soft‑deleted)
		restored, err := repo.GetByID(ctx, id)
		require.NoError(t, err)
		assert.Equal(t, plan.Title, restored.Title)
	})

	t.Run("returns ErrPlanNotFound when restoring an already active plan", func(t *testing.T) {
		plan := createPlan("Already Active")
		id := plan.ID

		// The plan is active, no deleted_at set.
		err := repo.Restore(ctx, id)
		require.ErrorIs(t, err, domain.ErrPlanNotFound)
	})

	t.Run("returns ErrPlanNotFound when plan does not exist", func(t *testing.T) {
		err := repo.Restore(ctx, 99999)
		require.ErrorIs(t, err, domain.ErrPlanNotFound)
	})

	t.Run("returns error on database failure", func(t *testing.T) {
		ctxCancel, cancel := context.WithCancel(ctx)
		cancel()

		err := repo.Restore(ctxCancel, 1)
		require.Error(t, err)
		assert.ErrorIs(t, err, postgres.ErrUnknown)
	})
}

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

func TestPlanRepository_GetByID(t *testing.T) {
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

	t.Run("returns plan when found by ID", func(t *testing.T) {
		// Clean table.
		_, err := pool.Exec(ctx, "TRUNCATE TABLE plan RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		// Save a plan.
		expected := savePlan("Test Plan", domain.PlanTypeMonthly, 5000, []string{"customer"}, 10, "description")

		// Get by ID.
		actual, err := repo.GetByID(ctx, expected.ID)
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

	t.Run("returns ErrPlanNotFound when plan does not exist", func(t *testing.T) {
		_, err := repo.GetByID(ctx, 99999) // ID that doesn't exist
		require.Error(t, err)
		assert.ErrorIs(t, err, domain.ErrPlanNotFound)
	})

	t.Run("returns error on database failure", func(t *testing.T) {
		ctxCancel, cancel := context.WithCancel(ctx)
		cancel()

		plan, err := repo.GetByID(ctxCancel, 1)
		require.Error(t, err)
		assert.Nil(t, plan)
		// The error should be wrapped as ErrUnknown because context cancellation is not a PostgreSQL error.
		assert.ErrorIs(t, err, postgres.ErrUnknown)
	})

	t.Run("GetByID excludes soft-deleted plan", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE plan RESTART IDENTITY CASCADE")
		require.NoError(t, err)

		p := savePlan("Delete Me", domain.PlanTypeMonthly, 1000, []string{"customer"}, 0, "desc")

		admin := "admin"
		err = p.Deactivate("no need", admin)
		require.NoError(t, err)

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)

		_, err = repo.Save(ctx, tx, p)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))

		_, err = repo.GetByID(ctx, p.ID)
		require.ErrorIs(t, err, domain.ErrPlanNotFound)
	})
}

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
