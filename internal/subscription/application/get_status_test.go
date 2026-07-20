package application

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	planDomain "subscription-service/internal/plan/domain"
	"subscription-service/internal/subscription/application/mocks"
	"subscription-service/internal/subscription/domain"
	"subscription-service/internal/subscription/infrastructure"
)

func TestGetSubscriptionStatusHandler_Handle(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx := context.Background()

	// Helper to create a domain subscription for testing.
	createTestSub := func(userID string, planID int64, status domain.SubscriptionStatus, startDate, endDate time.Time) *domain.Subscription {
		sub, _ := domain.NewSubscription(userID, 1, true) // dummy planID to bypass validation
		sub.SetID("sub-uuid")
		sub.PlanID = planID // override with desired PlanID (can be 0)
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

	// Base command.
	cmd := GetUserSubscriptionStatusCommand{
		UserID: "user-123",
	}

	t.Run("success – active subscription with plan found", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)

		now := time.Now()
		startDate := now.Add(-10 * 24 * time.Hour)
		endDate := now.Add(5 * 24 * time.Hour)
		sub := createTestSub("user-123", 1, domain.StatusActive, startDate, endDate)
		plan := createPlanView(1, "Premium Plan")

		mockRepo.EXPECT().
			GetLatestByUserID(ctx, cmd.UserID).
			Return(sub, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(plan, nil)

		handler := NewGetSubscriptionStatusHandler(mockRepo, mockPlanReader, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, true, resp.HasSubscription)
		assert.Equal(t, sub.ID, resp.ID)
		assert.Equal(t, sub.PlanID, resp.PlanID)
		assert.Equal(t, "active", resp.Status)
		assert.Equal(t, "Premium Plan", resp.PlanTitle)
		assert.Equal(t, int64(1000), resp.PaymentAmount)
		assert.Equal(t, 10, resp.DiscountApplied)
		assert.Equal(t, true, resp.AutoRenewEnabled)
		assert.Equal(t, 1, resp.RenewalCount)
		assert.Equal(t, true, resp.IsActive)
		assert.Equal(t, false, resp.IsExpired)
		assert.Equal(t, false, resp.IsCancelled)
		assert.GreaterOrEqual(t, resp.DaysRemaining, 4)
		assert.LessOrEqual(t, resp.DaysRemaining, 5)
	})

	t.Run("success – expired subscription", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)

		now := time.Now()
		startDate := now.Add(-30 * 24 * time.Hour)
		endDate := now.Add(-1 * 24 * time.Hour)
		sub := createTestSub("user-123", 1, domain.StatusExpired, startDate, endDate)

		mockRepo.EXPECT().
			GetLatestByUserID(ctx, cmd.UserID).
			Return(sub, nil)

		plan := createPlanView(1, "Expired Plan")
		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(plan, nil)

		handler := NewGetSubscriptionStatusHandler(mockRepo, mockPlanReader, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, true, resp.HasSubscription)
		assert.Equal(t, sub.ID, resp.ID)
		assert.Equal(t, "expired", resp.Status)
		assert.Equal(t, false, resp.IsActive)
		assert.Equal(t, true, resp.IsExpired)
		assert.Equal(t, false, resp.IsCancelled)
		assert.Equal(t, "اشتراک شما منقضی شده است. لطفاً برای استفاده مجدد از امکانات ویژه، اشتراک خود را تمدید کنید.", resp.Message)
		assert.Equal(t, 0, resp.DaysRemaining)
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

		mockRepo.EXPECT().
			GetLatestByUserID(ctx, cmd.UserID).
			Return(sub, nil)

		plan := createPlanView(1, "Cancelled Plan")
		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(plan, nil)

		handler := NewGetSubscriptionStatusHandler(mockRepo, mockPlanReader, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, true, resp.HasSubscription)
		assert.Equal(t, "cancelled", resp.Status)
		assert.Equal(t, false, resp.IsActive)
		assert.Equal(t, false, resp.IsExpired)
		assert.Equal(t, true, resp.IsCancelled)
		assert.Equal(t, "اشتراک شما لغو شده است.", resp.Message)
		assert.Equal(t, 0, resp.DaysRemaining)
	})

	t.Run("success – no subscription (repo returns nil)", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)

		mockRepo.EXPECT().
			GetLatestByUserID(ctx, cmd.UserID).
			Return(nil, nil)

		handler := NewGetSubscriptionStatusHandler(mockRepo, mockPlanReader, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, false, resp.HasSubscription)
		assert.Equal(t, "No active subscription", resp.Message)
		assert.Empty(t, resp.ID)
		assert.Equal(t, int64(0), resp.PlanID)
		assert.Empty(t, resp.PlanTitle)
		assert.Empty(t, resp.Status)
		assert.Equal(t, 0, resp.DaysRemaining)
		assert.Equal(t, false, resp.IsActive)
		assert.Equal(t, false, resp.IsExpired)
		assert.Equal(t, false, resp.IsCancelled)
	})

	t.Run("error – repository returns error", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)

		dbErr := errors.New("database connection lost")
		mockRepo.EXPECT().
			GetLatestByUserID(ctx, cmd.UserID).
			Return(nil, dbErr)

		handler := NewGetSubscriptionStatusHandler(mockRepo, mockPlanReader, testLogger)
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

		mockRepo.EXPECT().
			GetLatestByUserID(ctx, cmd.UserID).
			Return(sub, nil)

		planErr := errors.New("plan service unavailable")
		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(nil, planErr)

		handler := NewGetSubscriptionStatusHandler(mockRepo, mockPlanReader, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, true, resp.HasSubscription)
		assert.Equal(t, "", resp.PlanTitle)
	})

	t.Run("success – plan not found (returns empty plan title)", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)

		now := time.Now()
		startDate := now.Add(-10 * 24 * time.Hour)
		endDate := now.Add(5 * 24 * time.Hour)
		sub := createTestSub("user-123", 99, domain.StatusActive, startDate, endDate)

		mockRepo.EXPECT().
			GetLatestByUserID(ctx, cmd.UserID).
			Return(sub, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(nil, planDomain.ErrPlanNotFound)

		handler := NewGetSubscriptionStatusHandler(mockRepo, mockPlanReader, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, true, resp.HasSubscription)
		assert.Equal(t, "", resp.PlanTitle)
	})

	t.Run("success – plan_id is 0 (skip plan fetch)", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)

		now := time.Now()
		startDate := now.Add(-10 * 24 * time.Hour)
		endDate := now.Add(5 * 24 * time.Hour)
		sub := createTestSub("user-123", 0, domain.StatusActive, startDate, endDate)

		mockRepo.EXPECT().
			GetLatestByUserID(ctx, cmd.UserID).
			Return(sub, nil)

		mockPlanReader.EXPECT().GetByID(gomock.Any(), gomock.Any()).Times(0)

		handler := NewGetSubscriptionStatusHandler(mockRepo, mockPlanReader, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, true, resp.HasSubscription)
		assert.Equal(t, "", resp.PlanTitle)
	})
}
