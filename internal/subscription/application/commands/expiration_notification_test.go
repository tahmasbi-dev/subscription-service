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

func TestExpirationNotificationHandler_Run(t *testing.T) {
	// Helper to create a valid subscription.
	createTestSub := func(userID string, planID int64, endDate time.Time, autoRenew bool, status domain.SubscriptionStatus) *domain.Subscription {
		sub, _ := domain.NewSubscription(userID, planID, autoRenew)
		sub.SetID("sub-" + userID) // unique ID per user
		sub.Status = status
		sub.StartDate = endDate.Add(-30 * 24 * time.Hour)
		sub.EndDate = endDate
		sub.AutoRenewEnabled = autoRenew
		sub.PaymentAmount = 1000
		return sub
	}

	// Helper to create a PlanView.
	createPlanView := func(id int64, title string, discount int) *infrastructure.PlanView {
		return &infrastructure.PlanView{
			ID:              id,
			Title:           title,
			PriceAmount:     1000,
			IsActive:        true,
			RenewalDiscount: discount,
		}
	}

	t.Run("success – processes all days and invalidates cache", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)

		testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
		ctx := context.Background()
		now := time.Now()
		plan := createPlanView(1, "Premium Plan", 10)

		days := []int{7, 3, 1, 0}
		for _, d := range days {
			endDate := now.Add(time.Duration(d) * 24 * time.Hour)
			sub := createTestSub("user-"+string(rune('a'+d)), 1, endDate, false, domain.StatusActive)

			mockSubRepo.EXPECT().
				ListExpiringInDays(ctx, d).
				Return([]*domain.Subscription{sub}, nil)
		}

		mockPlanReader.EXPECT().
			GetByID(ctx, int64(1)).
			Return(plan, nil).
			Times(4)

		mockTx := mocks.NewMockTx(ctrl)
		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil).
			Times(4)

		mockSubRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			DoAndReturn(func(_ context.Context, _ pgx.Tx, s *domain.Subscription) (*domain.Subscription, error) {
				if s.Status == domain.StatusExpired {
					assert.Equal(t, domain.StatusExpired, s.Status)
				} else {
					assert.Equal(t, domain.StatusActive, s.Status)
				}
				return s, nil
			}).
			Times(4)

		mockEventPub.EXPECT().
			PublishSubscriptionEvents(ctx, mockTx, gomock.Any()).
			DoAndReturn(func(_ context.Context, _ pgx.Tx, events ...domain.DomainEvent) error {
				assert.Len(t, events, 1)
				return nil
			}).
			Times(4)

		mockTx.EXPECT().Commit(ctx).Return(nil).Times(4)
		mockTx.EXPECT().Rollback(ctx).Return(nil).AnyTimes()

		// Cache invalidation: 4 subscriptions * (2 Deletes + 1 DeletePattern)
		mockCache.EXPECT().
			Delete(gomock.Any(), gomock.Any()).
			Return(nil).
			Times(8)
		mockCache.EXPECT().
			DeletePattern(gomock.Any(), cache.KeyPatternAdminListAll).
			Return(nil).
			Times(4)

		handler := NewExpirationNotificationHandler(mockSubRepo, mockPlanReader, mockEventPub, mockTxStarter, mockCache, testLogger)
		err := handler.Run(ctx)
		require.NoError(t, err)
	})

	t.Run("success – cache invalidation fails, but operation succeeds", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)

		testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
		ctx := context.Background()
		now := time.Now()
		plan := createPlanView(1, "Premium Plan", 10)

		// Only process day 7 for simplicity.
		endDate := now.Add(7 * 24 * time.Hour)
		sub := createTestSub("user-cache-fail", 1, endDate, false, domain.StatusActive)

		mockSubRepo.EXPECT().
			ListExpiringInDays(ctx, 7).
			Return([]*domain.Subscription{sub}, nil)
		mockSubRepo.EXPECT().
			ListExpiringInDays(ctx, 3).
			Return([]*domain.Subscription{}, nil)
		mockSubRepo.EXPECT().
			ListExpiringInDays(ctx, 1).
			Return([]*domain.Subscription{}, nil)
		mockSubRepo.EXPECT().
			ListExpiringInDays(ctx, 0).
			Return([]*domain.Subscription{}, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(plan, nil)

		mockTx := mocks.NewMockTx(ctrl)
		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockSubRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			Return(sub, nil)

		mockEventPub.EXPECT().
			PublishSubscriptionEvents(ctx, mockTx, gomock.Any()).
			Return(nil)

		mockTx.EXPECT().Commit(ctx).Return(nil)
		mockTx.EXPECT().Rollback(ctx).Return(nil).AnyTimes()

		// Cache invalidation fails – allow with AnyTimes.
		mockCache.EXPECT().
			Delete(gomock.Any(), gomock.Any()).
			Return(errors.New("cache error")).AnyTimes()
		mockCache.EXPECT().
			DeletePattern(gomock.Any(), gomock.Any()).
			Return(errors.New("cache error")).AnyTimes()

		handler := NewExpirationNotificationHandler(mockSubRepo, mockPlanReader, mockEventPub, mockTxStarter, mockCache, testLogger)
		err := handler.Run(ctx)
		require.NoError(t, err)
	})

	t.Run("skips reminders when auto-renew enabled (no cache calls)", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)

		testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
		ctx := context.Background()
		now := time.Now()
		endDate := now.Add(7 * 24 * time.Hour)
		sub := createTestSub("user-auto", 1, endDate, true, domain.StatusActive)

		mockSubRepo.EXPECT().
			ListExpiringInDays(ctx, 7).
			Return([]*domain.Subscription{sub}, nil)
		mockSubRepo.EXPECT().
			ListExpiringInDays(ctx, 3).
			Return([]*domain.Subscription{}, nil)
		mockSubRepo.EXPECT().
			ListExpiringInDays(ctx, 1).
			Return([]*domain.Subscription{}, nil)
		mockSubRepo.EXPECT().
			ListExpiringInDays(ctx, 0).
			Return([]*domain.Subscription{}, nil)

		// No cache calls expected.

		handler := NewExpirationNotificationHandler(mockSubRepo, mockPlanReader, mockEventPub, mockTxStarter, mockCache, testLogger)
		err := handler.Run(ctx)
		require.NoError(t, err)
	})

	t.Run("skips when plan not found (no cache calls)", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)

		testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
		ctx := context.Background()
		now := time.Now()
		endDate := now.Add(7 * 24 * time.Hour)
		sub := createTestSub("user-plan-missing", 99, endDate, false, domain.StatusActive)

		mockSubRepo.EXPECT().
			ListExpiringInDays(ctx, 7).
			Return([]*domain.Subscription{sub}, nil)
		mockSubRepo.EXPECT().
			ListExpiringInDays(ctx, 3).
			Return([]*domain.Subscription{}, nil)
		mockSubRepo.EXPECT().
			ListExpiringInDays(ctx, 1).
			Return([]*domain.Subscription{}, nil)
		mockSubRepo.EXPECT().
			ListExpiringInDays(ctx, 0).
			Return([]*domain.Subscription{}, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(nil, domain.ErrPlanNotFound)

		// No cache calls expected.

		handler := NewExpirationNotificationHandler(mockSubRepo, mockPlanReader, mockEventPub, mockTxStarter, mockCache, testLogger)
		err := handler.Run(ctx)
		require.NoError(t, err)
	})

	t.Run("continues on ListExpiringInDays error (only successful days invalidate cache)", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)

		testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
		ctx := context.Background()
		now := time.Now()

		// Day 7 fails.
		mockSubRepo.EXPECT().
			ListExpiringInDays(ctx, 7).
			Return(nil, errors.New("db error"))

		// Day 3 succeeds.
		plan := createPlanView(1, "Plan", 0)
		sub := createTestSub("user-3", 1, now.Add(3*24*time.Hour), false, domain.StatusActive)
		mockSubRepo.EXPECT().
			ListExpiringInDays(ctx, 3).
			Return([]*domain.Subscription{sub}, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(plan, nil)

		mockTx := mocks.NewMockTx(ctrl)
		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockSubRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			Return(sub, nil)

		mockEventPub.EXPECT().
			PublishSubscriptionEvents(ctx, mockTx, gomock.Any()).
			Return(nil)

		mockTx.EXPECT().Commit(ctx).Return(nil)
		mockTx.EXPECT().Rollback(ctx).Return(nil).AnyTimes()

		mockSubRepo.EXPECT().
			ListExpiringInDays(ctx, 1).
			Return([]*domain.Subscription{}, nil)
		mockSubRepo.EXPECT().
			ListExpiringInDays(ctx, 0).
			Return([]*domain.Subscription{}, nil)

		// Cache invalidation expected for the one successful subscription.
		mockCache.EXPECT().
			Delete(gomock.Any(), gomock.Any()).
			Return(nil).Times(2) // user status key + admin get key
		mockCache.EXPECT().
			DeletePattern(gomock.Any(), cache.KeyPatternAdminListAll).
			Return(nil)

		handler := NewExpirationNotificationHandler(mockSubRepo, mockPlanReader, mockEventPub, mockTxStarter, mockCache, testLogger)
		err := handler.Run(ctx)
		require.NoError(t, err)
	})

	t.Run("continues on save error (no cache calls)", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)

		testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
		ctx := context.Background()
		now := time.Now()
		endDate := now.Add(7 * 24 * time.Hour)
		sub := createTestSub("user-save-fail", 1, endDate, false, domain.StatusActive)
		plan := createPlanView(1, "Plan", 0)

		mockSubRepo.EXPECT().
			ListExpiringInDays(ctx, 7).
			Return([]*domain.Subscription{sub}, nil)
		mockSubRepo.EXPECT().
			ListExpiringInDays(ctx, 3).
			Return([]*domain.Subscription{}, nil)
		mockSubRepo.EXPECT().
			ListExpiringInDays(ctx, 1).
			Return([]*domain.Subscription{}, nil)
		mockSubRepo.EXPECT().
			ListExpiringInDays(ctx, 0).
			Return([]*domain.Subscription{}, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(plan, nil)

		mockTx := mocks.NewMockTx(ctrl)
		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockSubRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			Return(nil, errors.New("save error"))

		mockTx.EXPECT().Rollback(ctx).Return(nil)

		// No cache calls expected (save failed).

		handler := NewExpirationNotificationHandler(mockSubRepo, mockPlanReader, mockEventPub, mockTxStarter, mockCache, testLogger)
		err := handler.Run(ctx)
		require.NoError(t, err)
	})

	t.Run("continues on PublishSubscriptionEvents error (no cache calls)", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)

		testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
		ctx := context.Background()
		now := time.Now()
		endDate := now.Add(7 * 24 * time.Hour)
		sub := createTestSub("user-pub-fail", 1, endDate, false, domain.StatusActive)
		plan := createPlanView(1, "Plan", 0)

		mockSubRepo.EXPECT().
			ListExpiringInDays(ctx, 7).
			Return([]*domain.Subscription{sub}, nil)
		mockSubRepo.EXPECT().
			ListExpiringInDays(ctx, 3).
			Return([]*domain.Subscription{}, nil)
		mockSubRepo.EXPECT().
			ListExpiringInDays(ctx, 1).
			Return([]*domain.Subscription{}, nil)
		mockSubRepo.EXPECT().
			ListExpiringInDays(ctx, 0).
			Return([]*domain.Subscription{}, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(plan, nil)

		mockTx := mocks.NewMockTx(ctrl)
		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockSubRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			Return(sub, nil)

		mockEventPub.EXPECT().
			PublishSubscriptionEvents(ctx, mockTx, gomock.Any()).
			Return(errors.New("publish error"))

		// Commit is not called because Publish fails -> Rollback happens.
		mockTx.EXPECT().Rollback(ctx).Return(nil).AnyTimes()

		// No cache calls expected (publish failed).

		handler := NewExpirationNotificationHandler(mockSubRepo, mockPlanReader, mockEventPub, mockTxStarter, mockCache, testLogger)
		err := handler.Run(ctx)
		require.NoError(t, err)
	})

	t.Run("handles empty lists gracefully (no cache calls)", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)

		testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
		ctx := context.Background()

		for _, d := range []int{7, 3, 1, 0} {
			mockSubRepo.EXPECT().
				ListExpiringInDays(ctx, d).
				Return([]*domain.Subscription{}, nil)
		}

		// No cache calls expected.

		handler := NewExpirationNotificationHandler(mockSubRepo, mockPlanReader, mockEventPub, mockTxStarter, mockCache, testLogger)
		err := handler.Run(ctx)
		require.NoError(t, err)
	})
}
