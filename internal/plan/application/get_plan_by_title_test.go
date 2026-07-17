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

	// Sample domain plan for assertions.
	expectedPlan := &domain.Plan{
		ID:    42,
		Title: "Test Plan",
	}

	t.Run("successfully returns plan when found", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewGetPlanByTitleHandler(mockRepo, testLogger)

		cmd := GetPlanByTitleCommand{Title: "Test Plan"}
		mockRepo.EXPECT().
			GetByTitle(ctx, cmd.Title).
			Return(expectedPlan, nil)

		result, err := handler.Handle(ctx, cmd)
		require.NoError(t, err)
		assert.Equal(t, expectedPlan, result)
	})

	t.Run("returns ErrPlanNotFound when title does not exist", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewGetPlanByTitleHandler(mockRepo, testLogger)

		cmd := GetPlanByTitleCommand{Title: "NonExistent"}
		mockRepo.EXPECT().
			GetByTitle(ctx, cmd.Title).
			Return(nil, domain.ErrPlanNotFound)

		result, err := handler.Handle(ctx, cmd)
		require.Error(t, err)
		assert.Nil(t, result)
		assert.ErrorIs(t, err, domain.ErrPlanNotFound)
	})

	t.Run("returns repository error", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewGetPlanByTitleHandler(mockRepo, testLogger)

		cmd := GetPlanByTitleCommand{Title: "Any"}
		mockRepo.EXPECT().
			GetByTitle(ctx, cmd.Title).
			Return(nil, errors.New("database connection lost"))

		result, err := handler.Handle(ctx, cmd)
		require.Error(t, err)
		assert.Nil(t, result)
		assert.Contains(t, err.Error(), "database connection lost")
	})
}
