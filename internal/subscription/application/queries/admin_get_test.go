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
	"subscription-service/internal/subscription/infrastructure"
)

func TestAdminGetSubscriptionHandler_Handle(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockCache := cacheMocks.NewMockCache(ctrl)
	testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx := context.Background()

	// Helper: create a valid PlanView.
	validPlanView := &infrastructure.PlanView{
		ID:               1,
		Title:            "Premium Plan",
		Type:             "yearly",
		PriceAmount:      10000,
		Currency:         "IRR",
		AllowedRoles:     []string{"customer"},
		RenewalDiscount:  10,
		AutoRenewDefault: true,
		Description:      "Best plan",
		IsActive:         true,
	}

	// Helper: create a valid domain subscription.
	createDomainSub := func() *domain.Subscription {
		sub, _ := domain.NewSubscription("user-123", 1, true)
		sub.SetID("550e8400-e29b-41d4-a716-446655440000")
		sub.Status = domain.StatusActive
		sub.PaymentAmount = 10000
		sub.DiscountApplied = 0
		return sub
	}

	// Helper: build a cached admin response.
	buildCachedAdminResponse := func(sub *domain.Subscription, planTitle string) string {
		resp := application.ToAdminSubscriptionResponse(sub)
		resp.PlanTitle = planTitle
		b, _ := json.Marshal(resp)
		return string(b)
	}

	t.Run("cache hit – returns cached response", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)

		sub := createDomainSub()
		cmd := GetSubscriptionByIDQuery{
			SubscriptionID: sub.ID,
		}
		key := cache.BuildAdminGetKey(cmd.SubscriptionID)
		cachedJSON := buildCachedAdminResponse(sub, "Premium Plan")

		mockCache.EXPECT().
			Get(ctx, key).
			Return(cachedJSON, nil)

		// No repo or plan reader calls expected.

		handler := NewAdminGetSubscriptionHandler(mockPlanReader, mockCache, mockRepo, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, sub.ID, resp.ID)
		assert.Equal(t, "Premium Plan", resp.PlanTitle)
		assert.Equal(t, sub.UserID, resp.UserID)
	})

	t.Run("cache miss – fetches from repo and stores in cache", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)

		sub := createDomainSub()
		cmd := GetSubscriptionByIDQuery{
			SubscriptionID: sub.ID,
		}
		key := cache.BuildAdminGetKey(cmd.SubscriptionID)

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", nil)

		mockRepo.EXPECT().
			GetByID(ctx, cmd.SubscriptionID).
			Return(sub, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(validPlanView, nil)

		mockCache.EXPECT().
			Set(ctx, key, gomock.Any(), cache.TTLAdminGet).
			Return(nil)

		handler := NewAdminGetSubscriptionHandler(mockPlanReader, mockCache, mockRepo, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, sub.ID, resp.ID)
		assert.Equal(t, validPlanView.Title, resp.PlanTitle)
	})

	t.Run("cache get error – falls back to repo and caches", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)

		sub := createDomainSub()
		cmd := GetSubscriptionByIDQuery{
			SubscriptionID: sub.ID,
		}
		key := cache.BuildAdminGetKey(cmd.SubscriptionID)

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", errors.New("redis connection error"))

		mockRepo.EXPECT().
			GetByID(ctx, cmd.SubscriptionID).
			Return(sub, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(validPlanView, nil)

		mockCache.EXPECT().
			Set(ctx, key, gomock.Any(), cache.TTLAdminGet).
			Return(nil)

		handler := NewAdminGetSubscriptionHandler(mockPlanReader, mockCache, mockRepo, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, sub.ID, resp.ID)
	})

	t.Run("cache set fails – still returns response", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)

		sub := createDomainSub()
		cmd := GetSubscriptionByIDQuery{
			SubscriptionID: sub.ID,
		}
		key := cache.BuildAdminGetKey(cmd.SubscriptionID)

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", nil)

		mockRepo.EXPECT().
			GetByID(ctx, cmd.SubscriptionID).
			Return(sub, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(validPlanView, nil)

		mockCache.EXPECT().
			Set(ctx, key, gomock.Any(), cache.TTLAdminGet).
			Return(errors.New("cache set error"))

		handler := NewAdminGetSubscriptionHandler(mockPlanReader, mockCache, mockRepo, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, sub.ID, resp.ID)
	})

	t.Run("success – returns subscription and plan", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)

		sub := createDomainSub()
		cmd := GetSubscriptionByIDQuery{
			SubscriptionID: sub.ID,
		}
		key := cache.BuildAdminGetKey(cmd.SubscriptionID)

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", nil)

		mockRepo.EXPECT().
			GetByID(ctx, cmd.SubscriptionID).
			Return(sub, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(validPlanView, nil)

		mockCache.EXPECT().
			Set(ctx, key, gomock.Any(), cache.TTLAdminGet).
			Return(nil)

		handler := NewAdminGetSubscriptionHandler(mockPlanReader, mockCache, mockRepo, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, sub.ID, resp.ID)
		assert.Equal(t, sub.UserID, resp.UserID)
		assert.Equal(t, sub.PlanID, resp.PlanID)
		assert.Equal(t, sub.Status.String(), resp.Status)
		assert.Equal(t, validPlanView.Title, resp.PlanTitle)
		assert.Equal(t, sub.PaymentAmount, resp.PaymentAmount)
	})

	t.Run("error – subscription not found", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)

		cmd := GetSubscriptionByIDQuery{
			SubscriptionID: "550e8400-e29b-41d4-a716-446655440001",
		}
		key := cache.BuildAdminGetKey(cmd.SubscriptionID)

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", nil)

		mockRepo.EXPECT().
			GetByID(ctx, cmd.SubscriptionID).
			Return(nil, domain.ErrSubscriptionNotFound)

		// No Set expected because we return early.

		handler := NewAdminGetSubscriptionHandler(mockPlanReader, mockCache, mockRepo, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.ErrorIs(t, err, domain.ErrSubscriptionNotFound)
		assert.Nil(t, resp)
	})

	t.Run("error – repository GetByID fails with generic error", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)

		cmd := GetSubscriptionByIDQuery{
			SubscriptionID: "550e8400-e29b-41d4-a716-446655440002",
		}
		key := cache.BuildAdminGetKey(cmd.SubscriptionID)

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", nil)

		dbErr := errors.New("database connection lost")
		mockRepo.EXPECT().
			GetByID(ctx, cmd.SubscriptionID).
			Return(nil, dbErr)

		handler := NewAdminGetSubscriptionHandler(mockPlanReader, mockCache, mockRepo, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.Error(t, err)
		assert.ErrorIs(t, err, dbErr)
		assert.Nil(t, resp)
	})

	t.Run("error – plan not found after subscription found", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)

		sub := createDomainSub()
		cmd := GetSubscriptionByIDQuery{
			SubscriptionID: sub.ID,
		}
		key := cache.BuildAdminGetKey(cmd.SubscriptionID)

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", nil)

		mockRepo.EXPECT().
			GetByID(ctx, cmd.SubscriptionID).
			Return(sub, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(nil, domain.ErrPlanNotFound)

		// No Set expected because we return early on error.

		handler := NewAdminGetSubscriptionHandler(mockPlanReader, mockCache, mockRepo, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.ErrorIs(t, err, domain.ErrPlanNotFound)
		assert.Nil(t, resp)
	})

	t.Run("error – plan reader fails with generic error", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)

		sub := createDomainSub()
		cmd := GetSubscriptionByIDQuery{
			SubscriptionID: sub.ID,
		}
		key := cache.BuildAdminGetKey(cmd.SubscriptionID)

		mockCache.EXPECT().
			Get(ctx, key).
			Return("", nil)

		mockRepo.EXPECT().
			GetByID(ctx, cmd.SubscriptionID).
			Return(sub, nil)

		planErr := errors.New("plan service unavailable")
		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(nil, planErr)

		handler := NewAdminGetSubscriptionHandler(mockPlanReader, mockCache, mockRepo, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.Error(t, err)
		assert.ErrorIs(t, err, planErr)
		assert.Nil(t, resp)
	})
}
