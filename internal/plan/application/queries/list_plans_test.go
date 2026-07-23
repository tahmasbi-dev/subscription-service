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
	"subscription-service/internal/plan/application"
	"subscription-service/internal/plan/application/mocks"
	"subscription-service/internal/plan/domain"
)

func TestListPlansHandler_Handle(t *testing.T) {
	// Helper: create a domain plan with realistic data.
	createDomainPlan := func(id int64, title string) *domain.Plan {
		money, _ := domain.NewMoney(10000, "IRR")
		discount, _ := domain.NewDiscountPercent(10)
		plan, _ := domain.NewPlan(
			title,
			domain.PlanTypeMonthly,
			money,
			[]string{"customer"},
			discount,
			true,
			"test description",
			"admin-123",
		)
		plan.SetID(id)
		return plan
	}

	// Helper: convert domain plans to expected responses.
	toExpectedResponse := func(p *domain.Plan) *application.PlanResponse {
		return application.ToPlanResponse(p)
	}

	t.Run("cache hit – returns cached plans", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
		ctx := context.Background()

		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewListPlansHandler(mockRepo, mockCache, testLogger)

		cmd := ListPlansQuery{Role: nil}
		key := cache.BuildPlanListKey(cmd.Role)

		domainPlans := []*domain.Plan{
			createDomainPlan(1, "Plan A"),
			createDomainPlan(2, "Plan B"),
		}
		expectedResponses := make([]*application.PlanResponse, len(domainPlans))
		for i, p := range domainPlans {
			expectedResponses[i] = toExpectedResponse(p)
		}
		cachedData, _ := json.Marshal(expectedResponses)

		mockCache.EXPECT().
			Get(ctx, key).
			Return(string(cachedData), nil)

		// No repo call expected.
		result, err := handler.Handle(ctx, cmd)
		require.NoError(t, err)
		assert.Len(t, result, len(expectedResponses))
		for i, got := range result {
			assert.Equal(t, expectedResponses[i].ID, got.ID)
			assert.Equal(t, expectedResponses[i].Title, got.Title)
		}
	})

	t.Run("cache miss – fetches from repo and sets cache", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
		ctx := context.Background()

		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewListPlansHandler(mockRepo, mockCache, testLogger)

		cmd := ListPlansQuery{Role: nil}
		key := cache.BuildPlanListKey(cmd.Role)

		domainPlans := []*domain.Plan{
			createDomainPlan(1, "Plan A"),
			createDomainPlan(2, "Plan B"),
		}
		expectedResponses := make([]*application.PlanResponse, len(domainPlans))
		for i, p := range domainPlans {
			expectedResponses[i] = toExpectedResponse(p)
		}

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", nil) // cache miss

		mockRepo.EXPECT().
			ListAll(ctx).
			Return(domainPlans, nil)

		mockCache.EXPECT().
			Set(ctx, key, expectedResponses, cache.TTLPlanList).
			Return(nil)

		result, err := handler.Handle(ctx, cmd)
		require.NoError(t, err)
		assert.Len(t, result, len(expectedResponses))
		for i, got := range result {
			assert.Equal(t, expectedResponses[i].ID, got.ID)
			assert.Equal(t, expectedResponses[i].Title, got.Title)
		}
	})

	t.Run("cache get error – falls back to repo and sets cache", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
		ctx := context.Background()

		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewListPlansHandler(mockRepo, mockCache, testLogger)

		cmd := ListPlansQuery{Role: []string{"customer"}}
		key := cache.BuildPlanListKey(cmd.Role)

		domainPlans := []*domain.Plan{
			createDomainPlan(1, "Plan A"),
		}
		expectedResponses := make([]*application.PlanResponse, len(domainPlans))
		for i, p := range domainPlans {
			expectedResponses[i] = toExpectedResponse(p)
		}

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", errors.New("redis connection failed"))

		mockRepo.EXPECT().
			ListByRoles(ctx, cmd.Role).
			Return(domainPlans, nil)

		mockCache.EXPECT().
			Set(ctx, key, expectedResponses, cache.TTLPlanList).
			Return(nil)

		result, err := handler.Handle(ctx, cmd)
		require.NoError(t, err)
		assert.Len(t, result, len(expectedResponses))
		assert.Equal(t, expectedResponses[0].ID, result[0].ID)
	})

	t.Run("cache set fails – operation still succeeds", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
		ctx := context.Background()

		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewListPlansHandler(mockRepo, mockCache, testLogger)

		cmd := ListPlansQuery{Role: nil}
		key := cache.BuildPlanListKey(cmd.Role)

		domainPlans := []*domain.Plan{
			createDomainPlan(1, "Plan A"),
		}
		expectedResponses := make([]*application.PlanResponse, len(domainPlans))
		for i, p := range domainPlans {
			expectedResponses[i] = toExpectedResponse(p)
		}

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", nil) // miss

		mockRepo.EXPECT().
			ListAll(ctx).
			Return(domainPlans, nil)

		mockCache.EXPECT().
			Set(ctx, key, expectedResponses, cache.TTLPlanList).
			Return(errors.New("cache set failed"))

		result, err := handler.Handle(ctx, cmd)
		require.NoError(t, err)
		assert.Len(t, result, 1)
	})

	t.Run("cache hit with malformed JSON – falls back to repo", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
		ctx := context.Background()

		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewListPlansHandler(mockRepo, mockCache, testLogger)

		cmd := ListPlansQuery{Role: nil}
		key := cache.BuildPlanListKey(cmd.Role)

		domainPlans := []*domain.Plan{
			createDomainPlan(1, "Plan A"),
		}
		expectedResponses := make([]*application.PlanResponse, len(domainPlans))
		for i, p := range domainPlans {
			expectedResponses[i] = toExpectedResponse(p)
		}

		mockCache.EXPECT().
			Get(ctx, key).
			Return("invalid json", nil) // malformed

		mockRepo.EXPECT().
			ListAll(ctx).
			Return(domainPlans, nil)

		mockCache.EXPECT().
			Set(ctx, key, expectedResponses, cache.TTLPlanList).
			Return(nil)

		result, err := handler.Handle(ctx, cmd)
		require.NoError(t, err)
		assert.Len(t, result, 1)
	})

	t.Run("returns all plans when no role provided (cache miss)", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
		ctx := context.Background()

		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewListPlansHandler(mockRepo, mockCache, testLogger)

		cmd := ListPlansQuery{Role: nil}
		key := cache.BuildPlanListKey(cmd.Role)

		domainPlans := []*domain.Plan{
			createDomainPlan(1, "Plan A"),
			createDomainPlan(2, "Plan B"),
		}
		expectedResponses := make([]*application.PlanResponse, len(domainPlans))
		for i, p := range domainPlans {
			expectedResponses[i] = toExpectedResponse(p)
		}

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", nil)

		mockRepo.EXPECT().
			ListAll(ctx).
			Return(domainPlans, nil)

		mockCache.EXPECT().
			Set(ctx, key, expectedResponses, cache.TTLPlanList).
			Return(nil)

		result, err := handler.Handle(ctx, cmd)
		require.NoError(t, err)
		assert.Len(t, result, len(expectedResponses))
		for i, got := range result {
			assert.Equal(t, expectedResponses[i].ID, got.ID)
			assert.Equal(t, expectedResponses[i].Title, got.Title)
		}
	})

	t.Run("returns filtered plans when role provided (cache miss)", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
		ctx := context.Background()

		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewListPlansHandler(mockRepo, mockCache, testLogger)

		role := []string{"customer"}
		cmd := ListPlansQuery{Role: role}
		key := cache.BuildPlanListKey(cmd.Role)

		domainPlans := []*domain.Plan{
			createDomainPlan(1, "Plan A"),
			createDomainPlan(2, "Plan B"),
		}
		expectedResponses := make([]*application.PlanResponse, len(domainPlans))
		for i, p := range domainPlans {
			expectedResponses[i] = toExpectedResponse(p)
		}

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", nil)

		mockRepo.EXPECT().
			ListByRoles(ctx, role).
			Return(domainPlans, nil)

		mockCache.EXPECT().
			Set(ctx, key, expectedResponses, cache.TTLPlanList).
			Return(nil)

		result, err := handler.Handle(ctx, cmd)
		require.NoError(t, err)
		assert.Len(t, result, len(expectedResponses))
		for i, got := range result {
			assert.Equal(t, expectedResponses[i].ID, got.ID)
			assert.Equal(t, expectedResponses[i].Title, got.Title)
		}
	})

	t.Run("returns error when ListAll fails (cache miss, no set)", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
		ctx := context.Background()

		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewListPlansHandler(mockRepo, mockCache, testLogger)

		cmd := ListPlansQuery{Role: nil}
		key := cache.BuildPlanListKey(cmd.Role)

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", nil)

		mockRepo.EXPECT().
			ListAll(ctx).
			Return(nil, errors.New("db error"))

		// No Set expected because repo failed.

		result, err := handler.Handle(ctx, cmd)
		require.Error(t, err)
		assert.Nil(t, result)
		assert.Contains(t, err.Error(), "db error")
	})

	t.Run("returns error when ListByRoles fails (cache miss, no set)", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
		ctx := context.Background()

		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewListPlansHandler(mockRepo, mockCache, testLogger)

		role := []string{"customer"}
		cmd := ListPlansQuery{Role: role}
		key := cache.BuildPlanListKey(cmd.Role)

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", nil)

		mockRepo.EXPECT().
			ListByRoles(ctx, role).
			Return(nil, errors.New("permission denied"))

		// No Set expected.

		result, err := handler.Handle(ctx, cmd)
		require.Error(t, err)
		assert.Nil(t, result)
		assert.Contains(t, err.Error(), "permission denied")
	})
}
