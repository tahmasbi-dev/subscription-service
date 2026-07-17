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
