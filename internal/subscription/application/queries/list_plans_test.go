package queries

//go:generate go run go.uber.org/mock/mockgen@latest -source=interfaces.go -destination=mocks/mock_plan_reader.go -package=mocks PlanReader
//go:generate go run go.uber.org/mock/mockgen@latest -destination=mocks/mock_pgx_tx.go -package=mocks github.com/jackc/pgx/v5 Tx
//go:generate go run go.uber.org/mock/mockgen@latest -source=../domain/repository.go -destination=mocks/mock_repository.go -package=mocks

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
	"subscription-service/internal/subscription/infrastructure"
)

func TestListPlansHandler_Handle(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockCache := cacheMocks.NewMockCache(ctrl)
	testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx := context.Background()

	// Sample PlanView instances for assertions.
	planViews := []*infrastructure.PlanView{
		{
			ID:               1,
			Title:            "Basic Plan",
			Type:             "monthly",
			PriceAmount:      1000,
			Currency:         "IRR",
			AllowedRoles:     []string{"customer"},
			RenewalDiscount:  10,
			AutoRenewDefault: true,
			Description:      "Basic monthly plan",
		},
		{
			ID:               2,
			Title:            "Pro Plan",
			Type:             "yearly",
			PriceAmount:      12000,
			Currency:         "IRR",
			AllowedRoles:     []string{"seller"},
			RenewalDiscount:  15,
			AutoRenewDefault: false,
			Description:      "Pro yearly plan",
		},
	}

	// Convert to expected responses using ToPlanResponse.
	expectedResponses := make([]*application.PlanListItemResponse, len(planViews))
	for i, pv := range planViews {
		expectedResponses[i] = application.ToPlanResponse(pv)
	}

	// Helper: build a cached plan list response.
	buildCachedPlanList := func(plans []*infrastructure.PlanView) string {
		resp := make([]*application.PlanListItemResponse, len(plans))
		for i, p := range plans {
			resp[i] = application.ToPlanResponse(p)
		}
		b, _ := json.Marshal(resp)
		return string(b)
	}

	// Helper: build cache key for roles.
	buildKey := func(roles []string) string {
		return cache.BuildPlanListKey(roles)
	}

	t.Run("cache hit – returns cached response", func(t *testing.T) {
		mockReader := mocks.NewMockPlanReader(ctrl)
		handler := NewListPlansHandler(mockReader, mockCache, testLogger)

		roles := []string{"customer", "seller"}
		cmd := ListPlansQuery{Role: roles}
		key := buildKey(roles)
		cachedJSON := buildCachedPlanList(planViews)

		mockCache.EXPECT().
			Get(ctx, key).
			Return(cachedJSON, nil)

		// No reader call expected.

		plans, err := handler.Handle(ctx, cmd)
		require.NoError(t, err)
		assert.Equal(t, expectedResponses, plans)
	})

	t.Run("cache miss – fetches from reader and stores in cache", func(t *testing.T) {
		mockReader := mocks.NewMockPlanReader(ctrl)
		handler := NewListPlansHandler(mockReader, mockCache, testLogger)

		roles := []string{"customer", "seller"}
		cmd := ListPlansQuery{Role: roles}
		key := buildKey(roles)

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", nil)

		mockReader.EXPECT().
			ListByRoles(ctx, roles).
			Return(planViews, nil)

		mockCache.EXPECT().
			Set(ctx, key, gomock.Any(), cache.TTLPlanList).
			Return(nil)

		plans, err := handler.Handle(ctx, cmd)
		require.NoError(t, err)
		assert.Equal(t, expectedResponses, plans)
	})

	t.Run("cache get error – falls back to reader and caches", func(t *testing.T) {
		mockReader := mocks.NewMockPlanReader(ctrl)
		handler := NewListPlansHandler(mockReader, mockCache, testLogger)

		roles := []string{"customer", "seller"}
		cmd := ListPlansQuery{Role: roles}
		key := buildKey(roles)

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", errors.New("redis error"))

		mockReader.EXPECT().
			ListByRoles(ctx, roles).
			Return(planViews, nil)

		mockCache.EXPECT().
			Set(ctx, key, gomock.Any(), cache.TTLPlanList).
			Return(nil)

		plans, err := handler.Handle(ctx, cmd)
		require.NoError(t, err)
		assert.Equal(t, expectedResponses, plans)
	})

	t.Run("cache set fails – still returns response", func(t *testing.T) {
		mockReader := mocks.NewMockPlanReader(ctrl)
		handler := NewListPlansHandler(mockReader, mockCache, testLogger)

		roles := []string{"customer", "seller"}
		cmd := ListPlansQuery{Role: roles}
		key := buildKey(roles)

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", nil)

		mockReader.EXPECT().
			ListByRoles(ctx, roles).
			Return(planViews, nil)

		mockCache.EXPECT().
			Set(ctx, key, gomock.Any(), cache.TTLPlanList).
			Return(errors.New("cache set error"))

		plans, err := handler.Handle(ctx, cmd)
		require.NoError(t, err)
		assert.Equal(t, expectedResponses, plans)
	})

	t.Run("returns nil, nil when no roles provided", func(t *testing.T) {
		mockReader := mocks.NewMockPlanReader(ctrl)
		handler := NewListPlansHandler(mockReader, mockCache, testLogger)

		cmd := ListPlansQuery{Role: []string{}}
		plans, err := handler.Handle(ctx, cmd)

		assert.NoError(t, err)
		assert.Nil(t, plans)
		// No cache or reader calls expected.
	})

	t.Run("returns plans when roles are provided and reader succeeds", func(t *testing.T) {
		mockReader := mocks.NewMockPlanReader(ctrl)
		handler := NewListPlansHandler(mockReader, mockCache, testLogger)

		roles := []string{"customer", "seller"}
		cmd := ListPlansQuery{Role: roles}
		key := buildKey(roles)

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", nil)

		mockReader.EXPECT().
			ListByRoles(ctx, roles).
			Return(planViews, nil)

		mockCache.EXPECT().
			Set(ctx, key, gomock.Any(), cache.TTLPlanList).
			Return(nil)

		plans, err := handler.Handle(ctx, cmd)
		require.NoError(t, err)
		assert.Equal(t, expectedResponses, plans)
	})

	t.Run("returns error when reader fails", func(t *testing.T) {
		mockReader := mocks.NewMockPlanReader(ctrl)
		handler := NewListPlansHandler(mockReader, mockCache, testLogger)

		roles := []string{"customer"}
		cmd := ListPlansQuery{Role: roles}
		key := buildKey(roles)

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", nil)

		expectedErr := errors.New("database connection failed")
		mockReader.EXPECT().
			ListByRoles(ctx, roles).
			Return(nil, expectedErr)

		// No cache.Set expected because of error.

		plans, err := handler.Handle(ctx, cmd)
		assert.ErrorIs(t, err, expectedErr)
		assert.Nil(t, plans)
	})

	t.Run("reader returns empty slice (no plans for roles)", func(t *testing.T) {
		mockReader := mocks.NewMockPlanReader(ctrl)
		handler := NewListPlansHandler(mockReader, mockCache, testLogger)

		roles := []string{"admin"} // no plans for admin
		cmd := ListPlansQuery{Role: roles}
		key := buildKey(roles)

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", nil)

		mockReader.EXPECT().
			ListByRoles(ctx, roles).
			Return([]*infrastructure.PlanView{}, nil)

		// Even empty slice is cached.
		mockCache.EXPECT().
			Set(ctx, key, gomock.Any(), cache.TTLPlanList).
			Return(nil)

		plans, err := handler.Handle(ctx, cmd)
		assert.NoError(t, err)
		assert.Empty(t, plans)
	})
}
