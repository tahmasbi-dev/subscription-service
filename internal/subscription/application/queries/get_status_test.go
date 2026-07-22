package queries

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"subscription-service/internal/common/cache"
	cacheMocks "subscription-service/internal/common/mocks"
	planDomain "subscription-service/internal/plan/domain"
	"subscription-service/internal/subscription/application"
	"subscription-service/internal/subscription/application/mocks"
	"subscription-service/internal/subscription/domain"
	"subscription-service/internal/subscription/infrastructure"
)

func TestGetSubscriptionStatusHandler_Handle(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockCache := cacheMocks.NewMockCache(ctrl)
	testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx := context.Background()

	// Helper to create a domain subscription for testing.
	createTestSub := func(userID string, planID int64, status domain.SubscriptionStatus, startDate, endDate time.Time) *domain.Subscription {
		sub, _ := domain.NewSubscription(userID, 1, true)
		sub.SetID("sub-uuid")
		sub.PlanID = planID
		sub.Status = status
		sub.StartDate = startDate
		sub.EndDate = endDate
		sub.PaymentAmount = 1000
		sub.AutoRenewEnabled = true
		sub.RenewalCount = 1
		sub.LastRenewalDate = time.Now().Add(-30 * 24 * time.Hour)
		sub.DiscountApplied = 10
		return sub
	}

	// Helper to create a PlanView.
	createPlanView := func(id int64, title string) *infrastructure.PlanView {
		return &infrastructure.PlanView{
			ID:    id,
			Title: title,
		}
	}

	// Base query.
	cmd := GetUserSubscriptionStatusQuery{
		UserID: "user-123",
	}
	key := cache.BuildUserStatusKey(cmd.UserID)

	// Helper to build a cached response.
	buildCachedResponse := func(view *application.SubscriptionStatusResponse) string {
		b, _ := json.Marshal(view)
		return string(b)
	}

	t.Run("cache hit – returns cached response", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)

		// Prepare a cached response.
		cachedView := &application.SubscriptionStatusResponse{
			HasSubscription:  true,
			ID:               "cached-uuid",
			PlanID:           1,
			PlanTitle:        "Cached Plan",
			Status:           "active",
			StartDate:        time.Now().Add(-10 * 24 * time.Hour).Format(time.RFC3339),
			EndDate:          time.Now().Add(5 * 24 * time.Hour).Format(time.RFC3339),
			AutoRenewEnabled: true,
			RenewalCount:     2,
			PaymentAmount:    2000,
			IsActive:         true,
		}
		cachedJSON := buildCachedResponse(cachedView)

		mockCache.EXPECT().
			Get(ctx, key).
			Return(cachedJSON, nil)

		// No repo or plan reader calls expected.

		handler := NewGetSubscriptionStatusHandler(mockRepo, mockPlanReader, mockCache, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, cachedView.ID, resp.ID)
		assert.Equal(t, cachedView.PlanTitle, resp.PlanTitle)
		assert.Equal(t, cachedView.Status, resp.Status)
	})

	t.Run("cache miss – fetches from repo and stores in cache", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)

		now := time.Now()
		startDate := now.Add(-10 * 24 * time.Hour)
		endDate := now.Add(5 * 24 * time.Hour)
		sub := createTestSub("user-123", 1, domain.StatusActive, startDate, endDate)
		plan := createPlanView(1, "Premium Plan")

		// Expect cache miss.
		mockCache.EXPECT().
			Get(ctx, key).
			Return("", nil)

		mockRepo.EXPECT().
			GetLatestByUserID(ctx, cmd.UserID).
			Return(sub, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(plan, nil)

		// Expect cache set with TTL.
		mockCache.EXPECT().
			Set(ctx, key, gomock.Any(), cache.TTLStatus).
			Return(nil)

		handler := NewGetSubscriptionStatusHandler(mockRepo, mockPlanReader, mockCache, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, sub.ID, resp.ID)
		assert.Equal(t, "Premium Plan", resp.PlanTitle)
	})

	t.Run("cache get error – falls back to repo and caches", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)

		now := time.Now()
		startDate := now.Add(-10 * 24 * time.Hour)
		endDate := now.Add(5 * 24 * time.Hour)
		sub := createTestSub("user-123", 1, domain.StatusActive, startDate, endDate)
		plan := createPlanView(1, "Premium Plan")

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", errors.New("redis connection error"))

		mockRepo.EXPECT().
			GetLatestByUserID(ctx, cmd.UserID).
			Return(sub, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(plan, nil)

		mockCache.EXPECT().
			Set(ctx, key, gomock.Any(), cache.TTLStatus).
			Return(nil)

		handler := NewGetSubscriptionStatusHandler(mockRepo, mockPlanReader, mockCache, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, sub.ID, resp.ID)
	})

	t.Run("cache set fails – handler still returns response", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)

		now := time.Now()
		startDate := now.Add(-10 * 24 * time.Hour)
		endDate := now.Add(5 * 24 * time.Hour)
		sub := createTestSub("user-123", 1, domain.StatusActive, startDate, endDate)
		plan := createPlanView(1, "Premium Plan")

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", nil)

		mockRepo.EXPECT().
			GetLatestByUserID(ctx, cmd.UserID).
			Return(sub, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(plan, nil)

		// Set fails.
		mockCache.EXPECT().
			Set(ctx, key, gomock.Any(), cache.TTLStatus).
			Return(errors.New("cache set error"))

		handler := NewGetSubscriptionStatusHandler(mockRepo, mockPlanReader, mockCache, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, sub.ID, resp.ID)
	})

	t.Run("success – active subscription with plan found (cache miss)", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)

		now := time.Now()
		startDate := now.Add(-10 * 24 * time.Hour)
		endDate := now.Add(5 * 24 * time.Hour)
		sub := createTestSub("user-123", 1, domain.StatusActive, startDate, endDate)
		plan := createPlanView(1, "Premium Plan")

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", nil)

		mockRepo.EXPECT().
			GetLatestByUserID(ctx, cmd.UserID).
			Return(sub, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(plan, nil)

		mockCache.EXPECT().
			Set(ctx, key, gomock.Any(), cache.TTLStatus).
			Return(nil)

		handler := NewGetSubscriptionStatusHandler(mockRepo, mockPlanReader, mockCache, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, true, resp.HasSubscription)
		assert.Equal(t, sub.ID, resp.ID)
		assert.Equal(t, "Premium Plan", resp.PlanTitle)
	})

	t.Run("success – expired subscription", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)

		now := time.Now()
		startDate := now.Add(-30 * 24 * time.Hour)
		endDate := now.Add(-1 * 24 * time.Hour)
		sub := createTestSub("user-123", 1, domain.StatusExpired, startDate, endDate)

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", nil)

		mockRepo.EXPECT().
			GetLatestByUserID(ctx, cmd.UserID).
			Return(sub, nil)

		plan := createPlanView(1, "Expired Plan")
		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(plan, nil)

		mockCache.EXPECT().
			Set(ctx, key, gomock.Any(), cache.TTLStatus).
			Return(nil)

		handler := NewGetSubscriptionStatusHandler(mockRepo, mockPlanReader, mockCache, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, true, resp.HasSubscription)
		assert.Equal(t, "expired", resp.Status)
		assert.True(t, resp.IsExpired)
	})

	t.Run("success – cancelled subscription", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)

		now := time.Now()
		startDate := now.Add(-30 * 24 * time.Hour)
		endDate := now.Add(10 * 24 * time.Hour)
		sub := createTestSub("user-123", 1, domain.StatusCancelled, startDate, endDate)
		cancelledAt := now.Add(-2 * 24 * time.Hour)
		sub.CancelledAt = &cancelledAt

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", nil)

		mockRepo.EXPECT().
			GetLatestByUserID(ctx, cmd.UserID).
			Return(sub, nil)

		plan := createPlanView(1, "Cancelled Plan")
		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(plan, nil)

		mockCache.EXPECT().
			Set(ctx, key, gomock.Any(), cache.TTLStatus).
			Return(nil)

		handler := NewGetSubscriptionStatusHandler(mockRepo, mockPlanReader, mockCache, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, true, resp.HasSubscription)
		assert.Equal(t, "cancelled", resp.Status)
		assert.True(t, resp.IsCancelled)
	})

	t.Run("success – no subscription", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", nil)

		mockRepo.EXPECT().
			GetLatestByUserID(ctx, cmd.UserID).
			Return(nil, nil)

		// No plan reader call.
		// No cache set (because view is nil? Actually we return a view with HasSubscription=false, but the handler still calls Set? Let's check the code: it calls Set after building the view, even if sub is nil? Actually, if sub==nil, it returns early before Set. So no Set expectation.)
		// So we should NOT expect Set.

		handler := NewGetSubscriptionStatusHandler(mockRepo, mockPlanReader, mockCache, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, false, resp.HasSubscription)
		assert.Equal(t, "No active subscription", resp.Message)
	})

	t.Run("error – repository returns error", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)

		dbErr := errors.New("database connection lost")
		mockCache.EXPECT().
			Get(ctx, key).
			Return("", nil)

		mockRepo.EXPECT().
			GetLatestByUserID(ctx, cmd.UserID).
			Return(nil, dbErr)

		// No Set expected.

		handler := NewGetSubscriptionStatusHandler(mockRepo, mockPlanReader, mockCache, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.ErrorIs(t, err, dbErr)
		assert.Nil(t, resp)
	})

	t.Run("error – plan reader returns error (other than not found)", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)

		now := time.Now()
		startDate := now.Add(-10 * 24 * time.Hour)
		endDate := now.Add(5 * 24 * time.Hour)
		sub := createTestSub("user-123", 1, domain.StatusActive, startDate, endDate)

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", nil)

		mockRepo.EXPECT().
			GetLatestByUserID(ctx, cmd.UserID).
			Return(sub, nil)

		planErr := errors.New("plan service unavailable")
		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(nil, planErr)

		// Should still cache even if plan title fails? The code sets PlanTitle="" and continues, so it will cache.
		mockCache.EXPECT().
			Set(ctx, key, gomock.Any(), cache.TTLStatus).
			Return(nil)

		handler := NewGetSubscriptionStatusHandler(mockRepo, mockPlanReader, mockCache, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, "", resp.PlanTitle)
	})

	t.Run("success – plan not found (returns empty plan title)", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)

		now := time.Now()
		startDate := now.Add(-10 * 24 * time.Hour)
		endDate := now.Add(5 * 24 * time.Hour)
		sub := createTestSub("user-123", 99, domain.StatusActive, startDate, endDate)

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", nil)

		mockRepo.EXPECT().
			GetLatestByUserID(ctx, cmd.UserID).
			Return(sub, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(nil, planDomain.ErrPlanNotFound)

		mockCache.EXPECT().
			Set(ctx, key, gomock.Any(), cache.TTLStatus).
			Return(nil)

		handler := NewGetSubscriptionStatusHandler(mockRepo, mockPlanReader, mockCache, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, "", resp.PlanTitle)
	})

	t.Run("success – plan_id is 0 (skip plan fetch)", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)

		now := time.Now()
		startDate := now.Add(-10 * 24 * time.Hour)
		endDate := now.Add(5 * 24 * time.Hour)
		sub := createTestSub("user-123", 0, domain.StatusActive, startDate, endDate)

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", nil)

		mockRepo.EXPECT().
			GetLatestByUserID(ctx, cmd.UserID).
			Return(sub, nil)

		// No plan reader call.
		mockCache.EXPECT().
			Set(ctx, key, gomock.Any(), cache.TTLStatus).
			Return(nil)

		handler := NewGetSubscriptionStatusHandler(mockRepo, mockPlanReader, mockCache, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, "", resp.PlanTitle)
	})
}
