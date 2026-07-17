package infrastructure

import (
	"subscription-service/internal/infrastructure/postgres"
	"subscription-service/internal/plan/domain"
	"subscription-service/pkg/testutil"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func setupQueries(t *testing.T) *postgres.Queries {
	pool, _ := testutil.SetupPostgres(t)
	queries := postgres.New(pool)
	return queries
}

func setupPlanRepo(queries *postgres.Queries) *PlanRepository {
	repo := NewPlanRepository(queries)
	return repo
}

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
