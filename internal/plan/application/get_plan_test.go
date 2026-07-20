package application

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"subscription-service/internal/plan/application/mocks"
	"subscription-service/internal/plan/domain"
)

func TestGetPlanHandler_Handle(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))

	ctx := context.Background()

	// Helper: create a domain plan with realistic data.
	createDomainPlan := func(title string) *domain.Plan {
		money, _ := domain.NewMoney(15000, "IRR")
		discount, _ := domain.NewDiscountPercent(15)
		plan, _ := domain.NewPlan(
			title,
			domain.PlanTypeYearly,
			money,
			[]string{"customer", "seller_real"},
			discount,
			true,
			"Premium access",
			"admin-123",
		)
		plan.SetID(42)
		// Plan.CreatedAt and UpdatedAt are set by the domain constructor.
		return plan
	}

	t.Run("successfully returns plan when found", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewGetPlanHandler(mockRepo, testLogger)

		plan := createDomainPlan("Test Plan")
		cmd := GetPlanCommand{ID: plan.ID}

		mockRepo.EXPECT().
			GetByID(ctx, cmd.ID).
			Return(plan, nil)

		result, err := handler.Handle(ctx, cmd)
		require.NoError(t, err)
		assert.NotNil(t, result)

		// Assert that the response matches the domain plan.
		assert.Equal(t, plan.ID, result.ID)
		assert.Equal(t, plan.Title, result.Title)
		assert.Equal(t, plan.Type.String(), result.Type)
		assert.Equal(t, plan.Price.Amount(), result.PriceAmount)
		assert.Equal(t, plan.Price.Currency(), result.Currency)
		assert.Equal(t, plan.AllowedRoles, result.AllowedRoles)
		assert.Equal(t, plan.RenewalDiscount.Int(), result.RenewalDiscount)
		assert.Equal(t, plan.AutoRenewDefault, result.AutoRenewDefault)
		assert.Equal(t, plan.Description, result.Description)
		assert.Equal(t, plan.IsActive, result.IsActive)
		assert.Equal(t, plan.CreatedAt.Format("2006-01-02T15:04:05Z07:00"), result.CreatedAt)
		assert.Equal(t, plan.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"), result.UpdatedAt)
	})

	t.Run("returns ErrPlanNotFound when plan does not exist", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewGetPlanHandler(mockRepo, testLogger)

		cmd := GetPlanCommand{ID: 999}
		mockRepo.EXPECT().
			GetByID(ctx, cmd.ID).
			Return(nil, domain.ErrPlanNotFound)

		result, err := handler.Handle(ctx, cmd)
		require.ErrorIs(t, err, domain.ErrPlanNotFound)
		assert.Nil(t, result)
	})

	t.Run("returns repository error", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewGetPlanHandler(mockRepo, testLogger)

		cmd := GetPlanCommand{ID: 1}
		mockRepo.EXPECT().
			GetByID(ctx, cmd.ID).
			Return(nil, errors.New("database connection lost"))

		result, err := handler.Handle(ctx, cmd)
		require.Error(t, err)
		assert.Nil(t, result)
		assert.Contains(t, err.Error(), "database connection lost")
	})
}
