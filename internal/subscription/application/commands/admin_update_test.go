package commands

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"subscription-service/internal/common/cache"
	cacheMocks "subscription-service/internal/common/mocks"
	"subscription-service/internal/subscription/application/mocks"
	"subscription-service/internal/subscription/domain"
	"subscription-service/internal/subscription/infrastructure"
)

func TestAdminUpdateSubscriptionHandler_Handle(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockCache := cacheMocks.NewMockCache(ctrl)
	testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx := context.Background()

	// Helper: create a valid subscription.
	createDomainSub := func() *domain.Subscription {
		sub, _ := domain.NewSubscription("user-123", 1, true)
		sub.SetID("550e8400-e29b-41d4-a716-446655440000")
		sub.Status = domain.StatusActive
		sub.PaymentAmount = 10000
		sub.DiscountApplied = 0
		sub.StartDate = time.Now().Add(-10 * 24 * time.Hour)
		sub.EndDate = time.Now().Add(20 * 24 * time.Hour)
		sub.AutoRenewEnabled = true
		return sub
	}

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

	validCmd := AdminUpdateSubscriptionCommand{
		AdminID:        "admin-456",
		SubscriptionID: "550e8400-e29b-41d4-a716-446655440000",
	}

	// Helper: set up common expectations for a successful update (including cache invalidation).
	setupSuccessMocks := func(
		mockRepo *mocks.MockRepository,
		mockTxStarter *mocks.MockTransactionStarter,
		mockTx *mocks.MockTx,
		mockEventPub *mocks.MockEventPublisher,
		mockPlanReader *mocks.MockPlanReader,
		sub *domain.Subscription,
		expectedPlanID int64,
	) {
		mockRepo.EXPECT().
			GetByID(ctx, validCmd.SubscriptionID).
			Return(sub, nil)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			DoAndReturn(func(_ context.Context, _ pgx.Tx, s *domain.Subscription) (*domain.Subscription, error) {
				return s, nil
			})

		mockEventPub.EXPECT().
			PublishSubscriptionEvents(ctx, mockTx, gomock.Any()).
			Return(nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, expectedPlanID).
			Return(validPlanView, nil)

		mockTx.EXPECT().Commit(ctx).Return(nil)
		mockTx.EXPECT().Rollback(ctx).Return(nil).AnyTimes()

		// Cache invalidation expectations.
		mockCache.EXPECT().
			Delete(gomock.Any(), cache.BuildUserStatusKey(sub.UserID)).
			Return(nil)
		mockCache.EXPECT().
			Delete(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, key string) error {
				assert.Contains(t, key, cache.KeyPrefixAdminGet)
				return nil
			})
		mockCache.EXPECT().
			DeletePattern(gomock.Any(), cache.KeyPatternAdminListAll).
			Return(nil)
	}

	t.Run("success – update plan only", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)

		sub := createDomainSub()
		cmd := validCmd
		newPlanID := int64(2)
		cmd.PlanID = &newPlanID

		setupSuccessMocks(mockRepo, mockTxStarter, mockTx, mockEventPub, mockPlanReader, sub, newPlanID)

		handler := NewAdminUpdateSubscriptionHandler(mockPlanReader, mockRepo, testLogger, mockEventPub, mockTxStarter, mockCache)
		updatedSub, err := handler.Handle(ctx, cmd)

		require.NoError(t, err)
		assert.Equal(t, newPlanID, updatedSub.PlanID)
		assert.Equal(t, validPlanView.Title, updatedSub.PlanTitle)
	})

	t.Run("success – update dates only", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)

		sub := createDomainSub()
		cmd := validCmd
		newStart := time.Now().Add(-5 * 24 * time.Hour)
		newEnd := time.Now().Add(25 * 24 * time.Hour)
		cmd.StartDate = &newStart
		cmd.EndDate = &newEnd

		setupSuccessMocks(mockRepo, mockTxStarter, mockTx, mockEventPub, mockPlanReader, sub, sub.PlanID)

		handler := NewAdminUpdateSubscriptionHandler(mockPlanReader, mockRepo, testLogger, mockEventPub, mockTxStarter, mockCache)
		updatedSub, err := handler.Handle(ctx, cmd)

		require.NoError(t, err)
		assert.Equal(t, newStart, updatedSub.StartDate)
		assert.Equal(t, newEnd, updatedSub.EndDate)
	})

	t.Run("success – update payment and discount", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)

		sub := createDomainSub()
		cmd := validCmd
		newAmount := int64(20000)
		newDiscount := 15
		cmd.PaymentAmount = &newAmount
		cmd.DiscountApplied = &newDiscount

		setupSuccessMocks(mockRepo, mockTxStarter, mockTx, mockEventPub, mockPlanReader, sub, sub.PlanID)

		handler := NewAdminUpdateSubscriptionHandler(mockPlanReader, mockRepo, testLogger, mockEventPub, mockTxStarter, mockCache)
		updatedSub, err := handler.Handle(ctx, cmd)

		require.NoError(t, err)
		assert.Equal(t, newAmount, updatedSub.PaymentAmount)
		assert.Equal(t, newDiscount, updatedSub.DiscountApplied)
	})

	t.Run("success – update auto-renew", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)

		sub := createDomainSub()
		cmd := validCmd
		newAutoRenew := false
		cmd.AutoRenew = &newAutoRenew

		setupSuccessMocks(mockRepo, mockTxStarter, mockTx, mockEventPub, mockPlanReader, sub, sub.PlanID)

		handler := NewAdminUpdateSubscriptionHandler(mockPlanReader, mockRepo, testLogger, mockEventPub, mockTxStarter, mockCache)
		updatedSub, err := handler.Handle(ctx, cmd)

		require.NoError(t, err)
		assert.Equal(t, newAutoRenew, updatedSub.AutoRenewEnabled)
	})

	t.Run("success – update all fields", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)

		sub := createDomainSub()
		cmd := validCmd
		newPlanID := int64(3)
		newStart := time.Now().Add(-3 * 24 * time.Hour)
		newEnd := time.Now().Add(30 * 24 * time.Hour)
		newAmount := int64(25000)
		newDiscount := 20
		newAutoRenew := false
		cmd.PlanID = &newPlanID
		cmd.StartDate = &newStart
		cmd.EndDate = &newEnd
		cmd.PaymentAmount = &newAmount
		cmd.DiscountApplied = &newDiscount
		cmd.AutoRenew = &newAutoRenew

		setupSuccessMocks(mockRepo, mockTxStarter, mockTx, mockEventPub, mockPlanReader, sub, newPlanID)

		handler := NewAdminUpdateSubscriptionHandler(mockPlanReader, mockRepo, testLogger, mockEventPub, mockTxStarter, mockCache)
		updatedSub, err := handler.Handle(ctx, cmd)

		require.NoError(t, err)
		assert.Equal(t, newPlanID, updatedSub.PlanID)
		assert.Equal(t, newStart, updatedSub.StartDate)
		assert.Equal(t, newEnd, updatedSub.EndDate)
		assert.Equal(t, newAmount, updatedSub.PaymentAmount)
		assert.Equal(t, newDiscount, updatedSub.DiscountApplied)
		assert.Equal(t, newAutoRenew, updatedSub.AutoRenewEnabled)
	})

	t.Run("success – cache invalidation fails, but operation succeeds", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)

		sub := createDomainSub()
		cmd := validCmd
		newPlanID := int64(2)
		cmd.PlanID = &newPlanID

		mockRepo.EXPECT().
			GetByID(ctx, validCmd.SubscriptionID).
			Return(sub, nil)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			Return(sub, nil)

		mockEventPub.EXPECT().
			PublishSubscriptionEvents(ctx, mockTx, gomock.Any()).
			Return(nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, newPlanID).
			Return(validPlanView, nil)

		mockTx.EXPECT().Commit(ctx).Return(nil)
		mockTx.EXPECT().Rollback(ctx).Return(nil).AnyTimes()

		// Cache invalidation errors – we allow with AnyTimes.
		mockCache.EXPECT().
			Delete(gomock.Any(), gomock.Any()).
			Return(errors.New("cache error")).AnyTimes()
		mockCache.EXPECT().
			DeletePattern(gomock.Any(), gomock.Any()).
			Return(errors.New("cache error")).AnyTimes()

		handler := NewAdminUpdateSubscriptionHandler(mockPlanReader, mockRepo, testLogger, mockEventPub, mockTxStarter, mockCache)
		updatedSub, err := handler.Handle(ctx, cmd)

		require.NoError(t, err)
		assert.Equal(t, newPlanID, updatedSub.PlanID)
	})
	
	t.Run("error – planReader.GetByID fails after save", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)

		sub := createDomainSub()
		cmd := validCmd
		newPlanID := int64(2)
		cmd.PlanID = &newPlanID

		mockRepo.EXPECT().
			GetByID(ctx, validCmd.SubscriptionID).
			Return(sub, nil)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			Return(sub, nil)

		mockEventPub.EXPECT().
			PublishSubscriptionEvents(ctx, mockTx, gomock.Any()).
			Return(nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, newPlanID).
			Return(nil, errors.New("plan not found"))

		mockTx.EXPECT().Rollback(ctx).Return(nil)

		handler := NewAdminUpdateSubscriptionHandler(mockPlanReader, mockRepo, testLogger, mockEventPub, mockTxStarter, mockCache)
		updatedSub, err := handler.Handle(ctx, cmd)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "plan not found")
		assert.Nil(t, updatedSub)
	})
}
