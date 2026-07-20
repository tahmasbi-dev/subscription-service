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
	"subscription-service/internal/subscription/infrastructure"
)

func TestAdminGetSubscriptionHandler_Handle(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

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

	t.Run("success – returns subscription and plan", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)

		sub := createDomainSub()
		cmd := AdminGetSubscriptionCommand{
			SubscriptionID: sub.ID,
		}

		mockRepo.EXPECT().
			GetByID(ctx, cmd.SubscriptionID).
			Return(sub, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(validPlanView, nil)

		handler := NewAdminGetSubscriptionHandler(mockPlanReader, mockRepo, testLogger)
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

		cmd := AdminGetSubscriptionCommand{
			SubscriptionID: "550e8400-e29b-41d4-a716-446655440001",
		}

		mockRepo.EXPECT().
			GetByID(ctx, cmd.SubscriptionID).
			Return(nil, domain.ErrSubscriptionNotFound)

		handler := NewAdminGetSubscriptionHandler(mockPlanReader, mockRepo, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.ErrorIs(t, err, domain.ErrSubscriptionNotFound)
		assert.Nil(t, resp)
	})

	t.Run("error – repository GetByID fails with generic error", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)

		cmd := AdminGetSubscriptionCommand{
			SubscriptionID: "550e8400-e29b-41d4-a716-446655440002",
		}

		dbErr := errors.New("database connection lost")
		mockRepo.EXPECT().
			GetByID(ctx, cmd.SubscriptionID).
			Return(nil, dbErr)

		handler := NewAdminGetSubscriptionHandler(mockPlanReader, mockRepo, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.Error(t, err)
		assert.ErrorIs(t, err, dbErr)
		assert.Nil(t, resp)
	})

	t.Run("error – plan not found after subscription found", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)

		sub := createDomainSub()
		cmd := AdminGetSubscriptionCommand{
			SubscriptionID: sub.ID,
		}

		mockRepo.EXPECT().
			GetByID(ctx, cmd.SubscriptionID).
			Return(sub, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(nil, domain.ErrPlanNotFound)

		handler := NewAdminGetSubscriptionHandler(mockPlanReader, mockRepo, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.ErrorIs(t, err, domain.ErrPlanNotFound)
		assert.Nil(t, resp)
	})

	t.Run("error – plan reader fails with generic error", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)

		sub := createDomainSub()
		cmd := AdminGetSubscriptionCommand{
			SubscriptionID: sub.ID,
		}

		mockRepo.EXPECT().
			GetByID(ctx, cmd.SubscriptionID).
			Return(sub, nil)

		planErr := errors.New("plan service unavailable")
		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(nil, planErr)

		handler := NewAdminGetSubscriptionHandler(mockPlanReader, mockRepo, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.Error(t, err)
		assert.ErrorIs(t, err, planErr)
		assert.Nil(t, resp)
	})
}
