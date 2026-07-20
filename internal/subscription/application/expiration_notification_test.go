package application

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

	"subscription-service/internal/subscription/application/mocks"
	"subscription-service/internal/subscription/domain"
	"subscription-service/internal/subscription/infrastructure"
)

func TestExpirationNotificationHandler_Run(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx := context.Background()

	// Helper to create a valid subscription.
	createTestSub := func(userID string, planID int64, endDate time.Time, autoRenew bool, status domain.SubscriptionStatus) *domain.Subscription {
		sub, _ := domain.NewSubscription(userID, planID, autoRenew)
		sub.SetID("sub-uuid")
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

	t.Run("success – processes all days", func(t *testing.T) {
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)

		now := time.Now()
		plan := createPlanView(1, "Premium Plan", 10)

		// For each day, create a subscription expiring that day.
		days := []int{7, 3, 1, 0}
		for _, d := range days {
			endDate := now.Add(time.Duration(d) * 24 * time.Hour)
			sub := createTestSub("user-"+string(rune('a'+d)), 1, endDate, false, domain.StatusActive)

			mockSubRepo.EXPECT().
				ListExpiringInDays(ctx, d).
				Return([]*domain.Subscription{sub}, nil)
		}

		// PlanReader.GetByID is called for ALL days (7,3,1,0).
		mockPlanReader.EXPECT().
			GetByID(ctx, int64(1)).
			Return(plan, nil).
			Times(4)

		mockTx := mocks.NewMockTx(ctrl)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil).
			Times(4)

		// Save mock: do NOT pull events (let the handler do that).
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

		// Expect event publishing with 1 event per subscription.
		mockEventPub.EXPECT().
			PublishSubscriptionEvents(ctx, mockTx, gomock.Any()).
			DoAndReturn(func(_ context.Context, _ pgx.Tx, events ...domain.DomainEvent) error {
				assert.Len(t, events, 1)
				// Optionally check event type
				return nil
			}).
			Times(4)

		mockTx.EXPECT().Commit(ctx).Return(nil).Times(4)
		mockTx.EXPECT().Rollback(ctx).Return(nil).AnyTimes()

		handler := NewExpirationNotificationHandler(mockSubRepo, mockPlanReader, mockEventPub, mockTxStarter, testLogger)
		err := handler.Run(ctx)
		require.NoError(t, err)
	})

	t.Run("skips reminders when auto-renew enabled", func(t *testing.T) {
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)

		now := time.Now()
		endDate := now.Add(7 * 24 * time.Hour)
		sub := createTestSub("user-auto", 1, endDate, true, domain.StatusActive)

		// Expect ListExpiringInDays for all days.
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

		// No further calls – no transaction, no plan fetch.

		handler := NewExpirationNotificationHandler(mockSubRepo, mockPlanReader, mockEventPub, mockTxStarter, testLogger)
		err := handler.Run(ctx)
		require.NoError(t, err)
	})
	t.Run("skips when plan not found", func(t *testing.T) {
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)

		now := time.Now()
		endDate := now.Add(7 * 24 * time.Hour)
		sub := createTestSub("user-plan-missing", 99, endDate, false, domain.StatusActive)

		// Expect ListExpiringInDays for all days.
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

		// No save or event publish.

		handler := NewExpirationNotificationHandler(mockSubRepo, mockPlanReader, mockEventPub, mockTxStarter, testLogger)
		err := handler.Run(ctx)
		require.NoError(t, err)
	})

	t.Run("continues on ListExpiringInDays error", func(t *testing.T) {
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)

		mockSubRepo.EXPECT().
			ListExpiringInDays(ctx, 7).
			Return(nil, errors.New("db error"))

		// Should continue to other days. We can test all days by expecting only one error and others success.
		// For simplicity, we'll just test that it continues.
		// We'll also mock other days to succeed.

		now := time.Now()
		plan := createPlanView(1, "Plan", 0)
		sub := createTestSub("user-3", 1, now.Add(3*24*time.Hour), false, domain.StatusActive)

		// Day 3 succeeds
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

		// Day 1, 0 succeed with empty lists
		mockSubRepo.EXPECT().
			ListExpiringInDays(ctx, 1).
			Return([]*domain.Subscription{}, nil)

		mockSubRepo.EXPECT().
			ListExpiringInDays(ctx, 0).
			Return([]*domain.Subscription{}, nil)

		handler := NewExpirationNotificationHandler(mockSubRepo, mockPlanReader, mockEventPub, mockTxStarter, testLogger)
		err := handler.Run(ctx)
		require.NoError(t, err)
	})

	t.Run("continues on save error", func(t *testing.T) {
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		now := time.Now()
		endDate := now.Add(7 * 24 * time.Hour)
		sub := createTestSub("user-save-fail", 1, endDate, false, domain.StatusActive)
		plan := createPlanView(1, "Plan", 0)

		mockSubRepo.EXPECT().
			ListExpiringInDays(ctx, 7).
			Return([]*domain.Subscription{sub}, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(plan, nil)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockSubRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			Return(nil, errors.New("save error"))

		mockTx.EXPECT().Rollback(ctx).Return(nil)

		// Should continue to next days
		mockSubRepo.EXPECT().
			ListExpiringInDays(ctx, 3).
			Return([]*domain.Subscription{}, nil)
		mockSubRepo.EXPECT().
			ListExpiringInDays(ctx, 1).
			Return([]*domain.Subscription{}, nil)
		mockSubRepo.EXPECT().
			ListExpiringInDays(ctx, 0).
			Return([]*domain.Subscription{}, nil)

		handler := NewExpirationNotificationHandler(mockSubRepo, mockPlanReader, mockEventPub, mockTxStarter, testLogger)
		err := handler.Run(ctx)
		require.NoError(t, err)
	})

	t.Run("continues on PublishSubscriptionEvents error", func(t *testing.T) {
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		now := time.Now()
		endDate := now.Add(7 * 24 * time.Hour)
		sub := createTestSub("user-pub-fail", 1, endDate, false, domain.StatusActive)
		plan := createPlanView(1, "Plan", 0)

		mockSubRepo.EXPECT().
			ListExpiringInDays(ctx, 7).
			Return([]*domain.Subscription{sub}, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(plan, nil)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockSubRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			Return(sub, nil)

		mockEventPub.EXPECT().
			PublishSubscriptionEvents(ctx, mockTx, gomock.Any()).
			Return(errors.New("publish error"))

		mockTx.EXPECT().Rollback(ctx).Return(nil)

		// Continue to next days
		mockSubRepo.EXPECT().
			ListExpiringInDays(ctx, 3).
			Return([]*domain.Subscription{}, nil)
		mockSubRepo.EXPECT().
			ListExpiringInDays(ctx, 1).
			Return([]*domain.Subscription{}, nil)
		mockSubRepo.EXPECT().
			ListExpiringInDays(ctx, 0).
			Return([]*domain.Subscription{}, nil)

		handler := NewExpirationNotificationHandler(mockSubRepo, mockPlanReader, mockEventPub, mockTxStarter, testLogger)
		err := handler.Run(ctx)
		require.NoError(t, err)
	})

	t.Run("handles empty lists gracefully", func(t *testing.T) {
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)

		for _, d := range []int{7, 3, 1, 0} {
			mockSubRepo.EXPECT().
				ListExpiringInDays(ctx, d).
				Return([]*domain.Subscription{}, nil)
		}

		handler := NewExpirationNotificationHandler(mockSubRepo, mockPlanReader, mockEventPub, mockTxStarter, testLogger)
		err := handler.Run(ctx)
		require.NoError(t, err)
	})
}
