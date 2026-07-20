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

func TestGetPlanByTitleHandler_Handle(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))

	ctx := context.Background()

	// Helper: create a domain plan with realistic data.
	createDomainPlan := func(title string) *domain.Plan {
		money, _ := domain.NewMoney(10000, "IRR")
		discount, _ := domain.NewDiscountPercent(10)
		plan, _ := domain.NewPlan(
			title,
			domain.PlanTypeMonthly,
			money,
			[]string{"customer"},
			discount,
			true,
			"description",
			"admin-123",
		)
		plan.SetID(42)
		return plan
	}

	t.Run("successfully returns plan when found", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewGetPlanByTitleHandler(mockRepo, testLogger)

		title := "Test Plan"
		cmd := GetPlanByTitleCommand{Title: title}
		expectedPlan := createDomainPlan(title)

		// The handler lowercases the title before calling repo.GetByTitle.
		mockRepo.EXPECT().
			GetByTitle(ctx, "test plan"). // lowercase!
			Return(expectedPlan, nil)

		result, err := handler.Handle(ctx, cmd)
		require.NoError(t, err)
		assert.NotNil(t, result)
		assert.Equal(t, expectedPlan.ID, result.ID)
		assert.Equal(t, expectedPlan.Title, result.Title)
		assert.Equal(t, expectedPlan.Price.Amount(), result.PriceAmount)
		assert.Equal(t, expectedPlan.Type.String(), result.Type)
	})

	t.Run("returns ErrPlanNotFound when title does not exist", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewGetPlanByTitleHandler(mockRepo, testLogger)

		cmd := GetPlanByTitleCommand{Title: "NonExistent"}
		mockRepo.EXPECT().
			GetByTitle(ctx, "nonexistent"). // lowercase!
			Return(nil, domain.ErrPlanNotFound)

		result, err := handler.Handle(ctx, cmd)
		require.ErrorIs(t, err, domain.ErrPlanNotFound)
		assert.Nil(t, result)
	})

	t.Run("returns repository error", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewGetPlanByTitleHandler(mockRepo, testLogger)

		cmd := GetPlanByTitleCommand{Title: "Any"}
		mockRepo.EXPECT().
			GetByTitle(ctx, "any"). // lowercase!
			Return(nil, errors.New("database connection lost"))

		result, err := handler.Handle(ctx, cmd)
		require.Error(t, err)
		assert.Nil(t, result)
		assert.Contains(t, err.Error(), "database connection lost")
	})

	// Additional test to verify that trimming and lowercasing works.
	t.Run("trims and lowercases the title before query", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewGetPlanByTitleHandler(mockRepo, testLogger)

		// Title with spaces and uppercase.
		cmd := GetPlanByTitleCommand{Title: "  Premium Plan  "}
		mockRepo.EXPECT().
			GetByTitle(ctx, "premium plan"). // trimmed and lowercased
			Return(&domain.Plan{ID: 100}, nil)

		result, err := handler.Handle(ctx, cmd)
		require.NoError(t, err)
		assert.NotNil(t, result)
	})
}
