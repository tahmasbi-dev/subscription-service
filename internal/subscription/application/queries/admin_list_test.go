package queries

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"subscription-service/internal/common/cache"
	cacheMocks "subscription-service/internal/common/mocks"
	"subscription-service/internal/subscription/application"
	"subscription-service/internal/subscription/application/mocks"
	"subscription-service/internal/subscription/domain"
)

func TestAdminListSubscriptionsHandler_Handle(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockCache := cacheMocks.NewMockCache(ctrl)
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

	// Helper: build a cached list response.
	buildCachedListResponse := func(itemsCount int, total int64, page, limit int) string {
		items := make([]*application.AdminSubscriptionResponse, itemsCount)
		for i := 0; i < itemsCount; i++ {
			items[i] = &application.AdminSubscriptionResponse{
				ID:     "uuid-" + string(rune('a'+i)),
				UserID: "user-123",
				PlanID: 1,
				Status: "active",
			}
		}
		resp := &application.AdminListSubscriptionsResponse{
			Items:      items,
			TotalCount: int(total),
			Page:       page,
			PageSize:   limit,
		}
		b, _ := json.Marshal(resp)
		return string(b)
	}

	// Helper: build a cache key for a given query.
	buildKey := func(query AdminListSubscriptionsQuery) string {
		return cache.BuildAdminListKey(query.UserID, query.Status, query.PlanID, query.Page, query.Limit)
	}

	t.Run("cache hit – returns cached response", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewAdminListSubscriptionsHandler(mockRepo, mockCache, testLogger)

		cmd := AdminListSubscriptionsQuery{
			UserID: "",
			Status: "",
			PlanID: 0,
			Page:   1,
			Limit:  20,
		}
		key := buildKey(cmd)
		cachedJSON := buildCachedListResponse(3, 3, 1, 20)

		mockCache.EXPECT().
			Get(ctx, key).
			Return(cachedJSON, nil)

		// No repo call expected.

		resp, err := handler.Handle(ctx, cmd)
		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Len(t, resp.Items, 3)
		assert.Equal(t, 3, resp.TotalCount)
		assert.Equal(t, 1, resp.Page)
		assert.Equal(t, 20, resp.PageSize)
	})

	t.Run("cache miss – fetches from repo and stores in cache", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewAdminListSubscriptionsHandler(mockRepo, mockCache, testLogger)

		expectedSubs := createSubscriptions(3)
		expectedTotal := int64(3)

		cmd := AdminListSubscriptionsQuery{
			UserID: "",
			Status: "",
			PlanID: 0,
			Page:   1,
			Limit:  20,
		}
		key := buildKey(cmd)
		filters := domain.ListFilters{
			UserID: "",
			Status: "",
			PlanID: 0,
			Offset: 0,
			Limit:  20,
		}

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", nil)

		mockRepo.EXPECT().
			ListSubscriptions(ctx, filters).
			Return(expectedSubs, expectedTotal, nil)

		mockCache.EXPECT().
			Set(ctx, key, gomock.Any(), cache.TTLAdminList).
			Return(nil)

		resp, err := handler.Handle(ctx, cmd)
		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Len(t, resp.Items, 3)
		assert.Equal(t, int(expectedTotal), resp.TotalCount)
	})

	t.Run("cache get error – falls back to repo and caches", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewAdminListSubscriptionsHandler(mockRepo, mockCache, testLogger)

		expectedSubs := createSubscriptions(2)
		expectedTotal := int64(2)

		cmd := AdminListSubscriptionsQuery{
			UserID: "",
			Status: "active",
			PlanID: 0,
			Page:   1,
			Limit:  20,
		}
		key := buildKey(cmd)
		filters := domain.ListFilters{
			UserID: "",
			Status: domain.StatusActive,
			PlanID: 0,
			Offset: 0,
			Limit:  20,
		}

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", errors.New("redis error"))

		mockRepo.EXPECT().
			ListSubscriptions(ctx, filters).
			Return(expectedSubs, expectedTotal, nil)

		mockCache.EXPECT().
			Set(ctx, key, gomock.Any(), cache.TTLAdminList).
			Return(nil)

		resp, err := handler.Handle(ctx, cmd)
		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Len(t, resp.Items, 2)
	})

	t.Run("cache set fails – still returns response", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewAdminListSubscriptionsHandler(mockRepo, mockCache, testLogger)

		expectedSubs := createSubscriptions(1)
		expectedTotal := int64(1)

		cmd := AdminListSubscriptionsQuery{
			UserID: "user-456",
			Status: "",
			PlanID: 0,
			Page:   1,
			Limit:  20,
		}
		key := buildKey(cmd)
		filters := domain.ListFilters{
			UserID: "user-456",
			Status: "",
			PlanID: 0,
			Offset: 0,
			Limit:  20,
		}

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", nil)

		mockRepo.EXPECT().
			ListSubscriptions(ctx, filters).
			Return(expectedSubs, expectedTotal, nil)

		mockCache.EXPECT().
			Set(ctx, key, gomock.Any(), cache.TTLAdminList).
			Return(errors.New("cache set error"))

		resp, err := handler.Handle(ctx, cmd)
		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Len(t, resp.Items, 1)
	})

	t.Run("success – no filters returns all", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewAdminListSubscriptionsHandler(mockRepo, mockCache, testLogger)

		expectedSubs := createSubscriptions(3)
		expectedTotal := int64(3)

		cmd := AdminListSubscriptionsQuery{
			UserID: "",
			Status: "",
			PlanID: 0,
			Page:   1,
			Limit:  20,
		}
		key := buildKey(cmd)
		filters := domain.ListFilters{
			UserID: "",
			Status: "",
			PlanID: 0,
			Offset: 0,
			Limit:  20,
		}

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", nil)

		mockRepo.EXPECT().
			ListSubscriptions(ctx, filters).
			Return(expectedSubs, expectedTotal, nil)

		mockCache.EXPECT().
			Set(ctx, key, gomock.Any(), cache.TTLAdminList).
			Return(nil)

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
		handler := NewAdminListSubscriptionsHandler(mockRepo, mockCache, testLogger)

		expectedSubs := createSubscriptions(2)
		expectedTotal := int64(2)

		cmd := AdminListSubscriptionsQuery{
			UserID: "",
			Status: "active",
			PlanID: 0,
			Page:   1,
			Limit:  20,
		}
		key := buildKey(cmd)
		filters := domain.ListFilters{
			UserID: "",
			Status: domain.StatusActive,
			PlanID: 0,
			Offset: 0,
			Limit:  20,
		}

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", nil)

		mockRepo.EXPECT().
			ListSubscriptions(ctx, filters).
			Return(expectedSubs, expectedTotal, nil)

		mockCache.EXPECT().
			Set(ctx, key, gomock.Any(), cache.TTLAdminList).
			Return(nil)

		resp, err := handler.Handle(ctx, cmd)
		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Len(t, resp.Items, 2)
		assert.Equal(t, int(expectedTotal), resp.TotalCount)
	})

	t.Run("success – with user_id filter", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewAdminListSubscriptionsHandler(mockRepo, mockCache, testLogger)

		expectedSubs := createSubscriptions(1)
		expectedTotal := int64(1)

		cmd := AdminListSubscriptionsQuery{
			UserID: "user-456",
			Status: "",
			PlanID: 0,
			Page:   1,
			Limit:  20,
		}
		key := buildKey(cmd)
		filters := domain.ListFilters{
			UserID: "user-456",
			Status: "",
			PlanID: 0,
			Offset: 0,
			Limit:  20,
		}

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", nil)

		mockRepo.EXPECT().
			ListSubscriptions(ctx, filters).
			Return(expectedSubs, expectedTotal, nil)

		mockCache.EXPECT().
			Set(ctx, key, gomock.Any(), cache.TTLAdminList).
			Return(nil)

		resp, err := handler.Handle(ctx, cmd)
		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Len(t, resp.Items, 1)
		assert.Equal(t, int(expectedTotal), resp.TotalCount)
	})

	t.Run("success – with plan_id filter", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewAdminListSubscriptionsHandler(mockRepo, mockCache, testLogger)

		expectedSubs := createSubscriptions(2)
		expectedTotal := int64(2)

		cmd := AdminListSubscriptionsQuery{
			UserID: "",
			Status: "",
			PlanID: 5,
			Page:   1,
			Limit:  20,
		}
		key := buildKey(cmd)
		filters := domain.ListFilters{
			UserID: "",
			Status: "",
			PlanID: 5,
			Offset: 0,
			Limit:  20,
		}

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", nil)

		mockRepo.EXPECT().
			ListSubscriptions(ctx, filters).
			Return(expectedSubs, expectedTotal, nil)

		mockCache.EXPECT().
			Set(ctx, key, gomock.Any(), cache.TTLAdminList).
			Return(nil)

		resp, err := handler.Handle(ctx, cmd)
		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Len(t, resp.Items, 2)
		assert.Equal(t, int(expectedTotal), resp.TotalCount)
	})

	t.Run("success – pagination offset calculated correctly", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewAdminListSubscriptionsHandler(mockRepo, mockCache, testLogger)

		expectedSubs := createSubscriptions(2)
		expectedTotal := int64(10)

		cmd := AdminListSubscriptionsQuery{
			Page:  3,
			Limit: 5,
		}
		key := buildKey(cmd)
		filters := domain.ListFilters{
			UserID: "",
			Status: "",
			PlanID: 0,
			Offset: 10,
			Limit:  5,
		}

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", nil)

		mockRepo.EXPECT().
			ListSubscriptions(ctx, filters).
			Return(expectedSubs, expectedTotal, nil)

		mockCache.EXPECT().
			Set(ctx, key, gomock.Any(), cache.TTLAdminList).
			Return(nil)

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
		handler := NewAdminListSubscriptionsHandler(mockRepo, mockCache, testLogger)

		cmd := AdminListSubscriptionsQuery{
			Status: "invalid_status",
			Page:   1,
			Limit:  20,
		}
		key := buildKey(cmd)

		// Cache.Get is always called first.
		mockCache.EXPECT().
			Get(ctx, key).
			Return("", nil)

		// No repo call, no cache.Set.

		resp, err := handler.Handle(ctx, cmd)
		require.Error(t, err)
		assert.ErrorIs(t, err, domain.ErrInvalidSubscriptionStatus)
		assert.Nil(t, resp)
	})

	t.Run("error – repository ListSubscriptions fails", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewAdminListSubscriptionsHandler(mockRepo, mockCache, testLogger)

		cmd := AdminListSubscriptionsQuery{
			Page:  1,
			Limit: 20,
		}
		key := buildKey(cmd)
		filters := domain.ListFilters{
			UserID: "",
			Status: "",
			PlanID: 0,
			Offset: 0,
			Limit:  20,
		}
		repoErr := errors.New("database error")

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", nil)

		mockRepo.EXPECT().
			ListSubscriptions(ctx, filters).
			Return(nil, int64(0), repoErr)

		// No cache.Set.

		resp, err := handler.Handle(ctx, cmd)
		require.ErrorIs(t, err, repoErr)
		assert.Nil(t, resp)
	})
}
