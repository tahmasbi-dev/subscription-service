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

	"subscription-service/internal/subscription/application/mocks"
	"subscription-service/internal/subscription/domain"
)

func TestAdminListSubscriptionsHandler_Handle(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx := context.Background()

	// Helper: create a slice of subscriptions for mock return.
	createSubscriptions := func(count int) []*domain.Subscription {
		subs := make([]*domain.Subscription, count)
		for i := 0; i < count; i++ {
			sub, _ := domain.NewSubscription("user-123", 1, true)
			sub.SetID("uuid-" + string(rune('a'+i)))
			sub.Status = domain.StatusActive
			sub.PaymentAmount = 1000
			subs[i] = sub
		}
		return subs
	}

	t.Run("success – no filters returns all", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewAdminListSubscriptionsHandler(mockRepo, testLogger)

		expectedSubs := createSubscriptions(3)
		expectedTotal := int64(3)

		cmd := AdminListSubscriptionsCommand{
			UserID: "",
			Status: "",
			PlanID: 0,
			Page:   1,
			Limit:  20,
		}
		filters := domain.ListFilters{
			UserID: "",
			Status: "",
			PlanID: 0,
			Offset: 0,
			Limit:  20,
		}

		mockRepo.EXPECT().
			ListSubscriptions(ctx, filters).
			Return(expectedSubs, expectedTotal, nil)

		resp, err := handler.Handle(ctx, cmd)

		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Len(t, resp.Items, 3)
		assert.Equal(t, int(expectedTotal), resp.TotalCount)
		assert.Equal(t, 1, resp.Page)
		assert.Equal(t, 20, resp.PageSize)
	})

	t.Run("success – with status filter", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewAdminListSubscriptionsHandler(mockRepo, testLogger)

		expectedSubs := createSubscriptions(2)
		expectedTotal := int64(2)

		cmd := AdminListSubscriptionsCommand{
			UserID: "",
			Status: "active",
			PlanID: 0,
			Page:   1,
			Limit:  20,
		}
		filters := domain.ListFilters{
			UserID: "",
			Status: domain.StatusActive,
			PlanID: 0,
			Offset: 0,
			Limit:  20,
		}

		mockRepo.EXPECT().
			ListSubscriptions(ctx, filters).
			Return(expectedSubs, expectedTotal, nil)

		resp, err := handler.Handle(ctx, cmd)

		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Len(t, resp.Items, 2)
		assert.Equal(t, int(expectedTotal), resp.TotalCount)
	})

	t.Run("success – with user_id filter", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewAdminListSubscriptionsHandler(mockRepo, testLogger)

		expectedSubs := createSubscriptions(1)
		expectedTotal := int64(1)

		cmd := AdminListSubscriptionsCommand{
			UserID: "user-456",
			Status: "",
			PlanID: 0,
			Page:   1,
			Limit:  20,
		}
		filters := domain.ListFilters{
			UserID: "user-456",
			Status: "",
			PlanID: 0,
			Offset: 0,
			Limit:  20,
		}

		mockRepo.EXPECT().
			ListSubscriptions(ctx, filters).
			Return(expectedSubs, expectedTotal, nil)

		resp, err := handler.Handle(ctx, cmd)

		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Len(t, resp.Items, 1)
		assert.Equal(t, int(expectedTotal), resp.TotalCount)
	})

	t.Run("success – with plan_id filter", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewAdminListSubscriptionsHandler(mockRepo, testLogger)

		expectedSubs := createSubscriptions(2)
		expectedTotal := int64(2)

		cmd := AdminListSubscriptionsCommand{
			UserID: "",
			Status: "",
			PlanID: 5,
			Page:   1,
			Limit:  20,
		}
		filters := domain.ListFilters{
			UserID: "",
			Status: "",
			PlanID: 5,
			Offset: 0,
			Limit:  20,
		}

		mockRepo.EXPECT().
			ListSubscriptions(ctx, filters).
			Return(expectedSubs, expectedTotal, nil)

		resp, err := handler.Handle(ctx, cmd)

		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Len(t, resp.Items, 2)
		assert.Equal(t, int(expectedTotal), resp.TotalCount)
	})

	t.Run("success – pagination offset calculated correctly", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewAdminListSubscriptionsHandler(mockRepo, testLogger)

		expectedSubs := createSubscriptions(2)
		expectedTotal := int64(10)

		cmd := AdminListSubscriptionsCommand{
			Page:  3,
			Limit: 5,
		}
		filters := domain.ListFilters{
			UserID: "",
			Status: "",
			PlanID: 0,
			Offset: 10, // (3-1)*5 = 10
			Limit:  5,
		}

		mockRepo.EXPECT().
			ListSubscriptions(ctx, filters).
			Return(expectedSubs, expectedTotal, nil)

		resp, err := handler.Handle(ctx, cmd)

		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Len(t, resp.Items, 2)
		assert.Equal(t, int(expectedTotal), resp.TotalCount)
		assert.Equal(t, 3, resp.Page)
		assert.Equal(t, 5, resp.PageSize)
	})

	t.Run("error – invalid status filter", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewAdminListSubscriptionsHandler(mockRepo, testLogger)

		cmd := AdminListSubscriptionsCommand{
			Status: "invalid_status",
			Page:   1,
			Limit:  20,
		}

		resp, err := handler.Handle(ctx, cmd)

		require.Error(t, err)
		assert.ErrorIs(t, err, domain.ErrInvalidSubscriptionStatus)
		assert.Nil(t, resp)
	})

	t.Run("error – repository ListSubscriptions fails", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewAdminListSubscriptionsHandler(mockRepo, testLogger)

		cmd := AdminListSubscriptionsCommand{
			Page:  1,
			Limit: 20,
		}
		filters := domain.ListFilters{
			UserID: "",
			Status: "",
			PlanID: 0,
			Offset: 0,
			Limit:  20,
		}
		repoErr := errors.New("database error")

		mockRepo.EXPECT().
			ListSubscriptions(ctx, filters).
			Return(nil, int64(0), repoErr)

		resp, err := handler.Handle(ctx, cmd)

		require.ErrorIs(t, err, repoErr)
		assert.Nil(t, resp)
	})
}
