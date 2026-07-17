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

func TestListPlansHandler_Handle(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))

	ctx := context.Background()

	// Prepare some dummy domain plans for assertions.
	plans := []*domain.Plan{
		{ID: 1, Title: "Plan A"},
		{ID: 2, Title: "Plan B"},
	}

	t.Run("returns all plans when no role provided", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewListPlansHandler(mockRepo, testLogger)

		cmd := ListPlansCommand{Role: nil} // Role is []string; empty slice
		mockRepo.EXPECT().
			ListAll(ctx).
			Return(plans, nil)

		result, err := handler.Handle(ctx, cmd)
		require.NoError(t, err)
		assert.Equal(t, plans, result)
	})

	t.Run("returns filtered plans when role provided", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewListPlansHandler(mockRepo, testLogger)

		role := []string{"customer"}
		cmd := ListPlansCommand{Role: role}
		mockRepo.EXPECT().
			ListByRoles(ctx, role).
			Return(plans, nil)

		result, err := handler.Handle(ctx, cmd)
		require.NoError(t, err)
		assert.Equal(t, plans, result)
	})

	t.Run("returns error when ListAll fails", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewListPlansHandler(mockRepo, testLogger)

		cmd := ListPlansCommand{Role: nil}
		mockRepo.EXPECT().
			ListAll(ctx).
			Return(nil, errors.New("db error"))

		result, err := handler.Handle(ctx, cmd)
		require.Error(t, err)
		assert.Nil(t, result)
		assert.Contains(t, err.Error(), "db error")
	})

	t.Run("returns error when ListByRoles fails", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewListPlansHandler(mockRepo, testLogger)

		role := []string{"customer"}
		cmd := ListPlansCommand{Role: role}
		mockRepo.EXPECT().
			ListByRoles(ctx, role).
			Return(nil, errors.New("permission denied"))

		result, err := handler.Handle(ctx, cmd)
		require.Error(t, err)
		assert.Nil(t, result)
		assert.Contains(t, err.Error(), "permission denied")
	})
}
