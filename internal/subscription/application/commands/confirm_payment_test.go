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

func TestConfirmPaymentHandler_Handle(t *testing.T) {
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

	// Helper: create a valid pending subscription.
	createPendingSub := func(t *testing.T, userID string, planID int64, txID string) *domain.Subscription {
		sub, err := domain.NewSubscription(userID, planID, true)
		require.NoError(t, err)
		sub.SetID("sub-uuid")
		sub.SetPaymentTransactionID(txID)
		return sub
	}

	// Helper: create an active subscription (already activated).
	createActiveSub := func(t *testing.T, userID string, planID int64, autoRenew bool) *domain.Subscription {
		sub, err := domain.NewSubscription(userID, planID, autoRenew)
		require.NoError(t, err)
		sub.SetID("sub-uuid")
		sub.SetPaymentTransactionID("tx-456")
		// Activate manually via domain method.
		duration := validPlanView.GetDurationForPlan()
		err = sub.Activate(duration, 10000)
		require.NoError(t, err)
		// Set the EndDate to be within discount window for most tests.
		sub.EndDate = time.Now().Add(5 * 24 * time.Hour)
		return sub
	}

	// Base command.
	cmd := ConfirmPaymentCommand{
		SubscriptionID: "sub-uuid",
		TransactionID:  "tx-456",
		Amount:         10000,
	}

	// Helper to set cache invalidation expectations for a subscription.
	setCacheInvalidationExpectations := func(userID, subID string) {
		mockCache.EXPECT().
			Delete(gomock.Any(), cache.BuildUserStatusKey(userID)).
			Return(nil)
		mockCache.EXPECT().
			Delete(gomock.Any(), cache.BuildAdminGetKey(subID)).
			Return(nil)
		mockCache.EXPECT().
			DeletePattern(gomock.Any(), cache.KeyPatternAdminListAll).
			Return(nil)
	}

	t.Run("success – activate pending subscription and invalidates cache", func(t *testing.T) {
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)

		sub := createPendingSub(t, "user-123", 1, "tx-456")

		mockSubRepo.EXPECT().
			GetByID(ctx, cmd.SubscriptionID).
			Return(sub, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(validPlanView, nil)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockSubRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			DoAndReturn(func(_ context.Context, _ pgx.Tx, s *domain.Subscription) (*domain.Subscription, error) {
				assert.Equal(t, domain.StatusActive, s.Status)
				assert.Equal(t, int64(10000), s.PaymentAmount)
				assert.NotZero(t, s.StartDate)
				assert.NotZero(t, s.EndDate)
				return s, nil
			})

		mockEventPub.EXPECT().
			PublishSubscriptionEvents(ctx, mockTx, gomock.Any()).
			DoAndReturn(func(_ context.Context, _ pgx.Tx, events ...domain.DomainEvent) error {
				assert.Len(t, events, 1)
				assert.Equal(t, "subscription.purchased", events[0].EventType())
				return nil
			})

		mockTx.EXPECT().Commit(ctx).Return(nil)
		mockTx.EXPECT().Rollback(ctx).Return(nil).AnyTimes()

		setCacheInvalidationExpectations(sub.UserID, sub.ID)

		handler := NewConfirmPaymentHandler(
			mockSubRepo,
			mockPlanReader,
			mockTxStarter,
			mockEventPub,
			mockCache,
			testLogger,
		)

		err := handler.Handle(ctx, cmd)
		require.NoError(t, err)
	})

	t.Run("success – renew active subscription with discount and invalidates cache", func(t *testing.T) {
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)

		sub := createActiveSub(t, "user-123", 1, true)
		// Ensure it's in the discount window (5 days).
		sub.EndDate = time.Now().Add(5 * 24 * time.Hour)

		// Clear the activation event before renewal
		_ = sub.PullEvents()

		mockSubRepo.EXPECT().
			GetByID(ctx, cmd.SubscriptionID).
			Return(sub, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(validPlanView, nil)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockSubRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			DoAndReturn(func(_ context.Context, _ pgx.Tx, s *domain.Subscription) (*domain.Subscription, error) {
				assert.Equal(t, 1, s.RenewalCount)
				assert.Equal(t, 10, s.DiscountApplied)
				assert.Equal(t, int64(10000), s.PaymentAmount)
				return s, nil
			})

		mockEventPub.EXPECT().
			PublishSubscriptionEvents(ctx, mockTx, gomock.Any()).
			DoAndReturn(func(_ context.Context, _ pgx.Tx, events ...domain.DomainEvent) error {
				require.Len(t, events, 1)
				assert.Equal(t, "subscription.renewed", events[0].EventType())
				return nil
			})

		mockTx.EXPECT().Commit(ctx).Return(nil)
		mockTx.EXPECT().Rollback(ctx).Return(nil).AnyTimes()

		setCacheInvalidationExpectations(sub.UserID, sub.ID)

		handler := NewConfirmPaymentHandler(
			mockSubRepo,
			mockPlanReader,
			mockTxStarter,
			mockEventPub,
			mockCache,
			testLogger,
		)

		err := handler.Handle(ctx, cmd)
		require.NoError(t, err)
	})

	t.Run("success – renew active subscription without discount (outside window) and invalidates cache", func(t *testing.T) {
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)

		sub := createActiveSub(t, "user-123", 1, true)
		// Outside discount window (10 days away).
		sub.EndDate = time.Now().Add(10 * 24 * time.Hour)
		_ = sub.PullEvents()

		mockSubRepo.EXPECT().
			GetByID(ctx, cmd.SubscriptionID).
			Return(sub, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(validPlanView, nil)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockSubRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			DoAndReturn(func(_ context.Context, _ pgx.Tx, s *domain.Subscription) (*domain.Subscription, error) {
				assert.Equal(t, 0, s.DiscountApplied)
				return s, nil
			})

		mockEventPub.EXPECT().
			PublishSubscriptionEvents(ctx, mockTx, gomock.Any()).
			Return(nil)

		mockTx.EXPECT().Commit(ctx).Return(nil)
		mockTx.EXPECT().Rollback(ctx).Return(nil).AnyTimes()

		setCacheInvalidationExpectations(sub.UserID, sub.ID)

		handler := NewConfirmPaymentHandler(
			mockSubRepo,
			mockPlanReader,
			mockTxStarter,
			mockEventPub,
			mockCache,
			testLogger,
		)

		err := handler.Handle(ctx, cmd)
		require.NoError(t, err)
	})

	t.Run("success – cache invalidation fails, but operation succeeds", func(t *testing.T) {
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)

		sub := createPendingSub(t, "user-123", 1, "tx-456")

		mockSubRepo.EXPECT().
			GetByID(ctx, cmd.SubscriptionID).
			Return(sub, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(validPlanView, nil)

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

		handler := NewConfirmPaymentHandler(
			mockSubRepo,
			mockPlanReader,
			mockTxStarter,
			mockEventPub,
			mockCache,
			testLogger,
		)

		err := handler.Handle(ctx, cmd)
		require.NoError(t, err)
	})

	// ---- Error paths (no cache calls expected) ----

	t.Run("error – subscription not found", func(t *testing.T) {
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)

		mockSubRepo.EXPECT().
			GetByID(ctx, cmd.SubscriptionID).
			Return(nil, domain.ErrSubscriptionNotFound)

		handler := NewConfirmPaymentHandler(
			mockSubRepo,
			mockPlanReader,
			mockTxStarter,
			mockEventPub,
			mockCache,
			testLogger,
		)

		err := handler.Handle(ctx, cmd)
		require.ErrorIs(t, err, domain.ErrSubscriptionNotFound)
	})

	t.Run("error – plan not found during activation", func(t *testing.T) {
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)

		sub := createPendingSub(t, "user-123", 1, "tx-456")
		mockSubRepo.EXPECT().
			GetByID(ctx, cmd.SubscriptionID).
			Return(sub, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(nil, nil)

		handler := NewConfirmPaymentHandler(
			mockSubRepo,
			mockPlanReader,
			mockTxStarter,
			mockEventPub,
			mockCache,
			testLogger,
		)

		err := handler.Handle(ctx, cmd)
		require.ErrorIs(t, err, domain.ErrPlanNotFound)
	})

	t.Run("error – activation fails (invalid amount)", func(t *testing.T) {
		invalidCmd := cmd
		invalidCmd.Amount = 0

		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)

		sub := createPendingSub(t, "user-123", 1, "tx-456")
		mockSubRepo.EXPECT().
			GetByID(ctx, invalidCmd.SubscriptionID).
			Return(sub, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(validPlanView, nil)

		handler := NewConfirmPaymentHandler(
			mockSubRepo,
			mockPlanReader,
			mockTxStarter,
			mockEventPub,
			mockCache,
			testLogger,
		)

		err := handler.Handle(ctx, invalidCmd)
		require.ErrorIs(t, err, domain.ErrPaymentAmountRequired)
	})

	t.Run("error – renewal fails (domain error)", func(t *testing.T) {
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)

		sub := createActiveSub(t, "user-123", 1, true)
		// Make end date in the past to cause renewal error.
		sub.EndDate = time.Now().Add(-1 * time.Hour)

		mockSubRepo.EXPECT().
			GetByID(ctx, cmd.SubscriptionID).
			Return(sub, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(validPlanView, nil)

		handler := NewConfirmPaymentHandler(
			mockSubRepo,
			mockPlanReader,
			mockTxStarter,
			mockEventPub,
			mockCache,
			testLogger,
		)

		err := handler.Handle(ctx, cmd)
		require.ErrorIs(t, err, domain.ErrCannotRenewExpired)
	})

	t.Run("error – unexpected status", func(t *testing.T) {
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)

		sub := createPendingSub(t, "user-123", 1, "tx-456")
		sub.Status = domain.StatusCancelled // unexpected

		mockSubRepo.EXPECT().
			GetByID(ctx, cmd.SubscriptionID).
			Return(sub, nil)

		handler := NewConfirmPaymentHandler(
			mockSubRepo,
			mockPlanReader,
			mockTxStarter,
			mockEventPub,
			mockCache,
			testLogger,
		)

		err := handler.Handle(ctx, cmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unexpected status")
	})

	t.Run("error – BeginTx fails", func(t *testing.T) {
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)

		sub := createPendingSub(t, "user-123", 1, "tx-456")
		mockSubRepo.EXPECT().
			GetByID(ctx, cmd.SubscriptionID).
			Return(sub, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(validPlanView, nil)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(nil, errors.New("connection failed"))

		handler := NewConfirmPaymentHandler(
			mockSubRepo,
			mockPlanReader,
			mockTxStarter,
			mockEventPub,
			mockCache,
			testLogger,
		)

		err := handler.Handle(ctx, cmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "connection failed")
	})

	t.Run("error – Save fails", func(t *testing.T) {
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)

		sub := createPendingSub(t, "user-123", 1, "tx-456")
		mockSubRepo.EXPECT().
			GetByID(ctx, cmd.SubscriptionID).
			Return(sub, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(validPlanView, nil)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockSubRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			Return(nil, errors.New("db error"))

		mockTx.EXPECT().Rollback(ctx).Return(nil)

		handler := NewConfirmPaymentHandler(
			mockSubRepo,
			mockPlanReader,
			mockTxStarter,
			mockEventPub,
			mockCache,
			testLogger,
		)

		err := handler.Handle(ctx, cmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "db error")
	})

	t.Run("error – PublishSubscriptionEvents fails", func(t *testing.T) {
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)

		sub := createPendingSub(t, "user-123", 1, "tx-456")
		mockSubRepo.EXPECT().
			GetByID(ctx, cmd.SubscriptionID).
			Return(sub, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(validPlanView, nil)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockSubRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			Return(sub, nil)

		mockEventPub.EXPECT().
			PublishSubscriptionEvents(ctx, mockTx, gomock.Any()).
			Return(errors.New("outbox save failed"))

		mockTx.EXPECT().Rollback(ctx).Return(nil)

		handler := NewConfirmPaymentHandler(
			mockSubRepo,
			mockPlanReader,
			mockTxStarter,
			mockEventPub,
			mockCache,
			testLogger,
		)

		err := handler.Handle(ctx, cmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "outbox save failed")
	})

	t.Run("error – Commit fails", func(t *testing.T) {
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)

		sub := createPendingSub(t, "user-123", 1, "tx-456")
		mockSubRepo.EXPECT().
			GetByID(ctx, cmd.SubscriptionID).
			Return(sub, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, sub.PlanID).
			Return(validPlanView, nil)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockSubRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			Return(sub, nil)

		mockEventPub.EXPECT().
			PublishSubscriptionEvents(ctx, mockTx, gomock.Any()).
			Return(nil)

		mockTx.EXPECT().Commit(ctx).Return(errors.New("commit failed"))
		mockTx.EXPECT().Rollback(ctx).Return(nil)

		handler := NewConfirmPaymentHandler(
			mockSubRepo,
			mockPlanReader,
			mockTxStarter,
			mockEventPub,
			mockCache,
			testLogger,
		)

		err := handler.Handle(ctx, cmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "commit failed")
	})
}
