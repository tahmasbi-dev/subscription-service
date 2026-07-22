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
	planDomain "subscription-service/internal/plan/domain"
	"subscription-service/internal/subscription/application/mocks"
	"subscription-service/internal/subscription/domain"
	"subscription-service/internal/subscription/infrastructure"
)

func TestRenewSubscriptionHandler_Handle(t *testing.T) {
	// Helper: create a valid PlanView.
	validPlan := &infrastructure.PlanView{
		ID:              1,
		Title:           "Premium Plan",
		PriceAmount:     10000,
		IsActive:        true,
		RenewalDiscount: 10,
	}

	// Helper: create an active subscription.
	createActiveSub := func(userID string, planID int64, autoRenew bool, endDateOffset time.Duration) *domain.Subscription {
		sub, _ := domain.NewSubscription(userID, planID, autoRenew)
		sub.SetID("sub-uuid")
		sub.Status = domain.StatusActive
		sub.StartDate = time.Now().Add(-30 * 24 * time.Hour)
		sub.EndDate = time.Now().Add(endDateOffset)
		sub.PaymentAmount = 10000
		sub.AutoRenewEnabled = true
		sub.RenewalCount = 0
		return sub
	}

	// Base command.
	cmd := RenewSubscriptionCommand{
		UserID: "user-123",
		PlanID: 0, // use current plan
	}

	t.Run("success – renewal with discount", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
		ctx := context.Background()

		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)
		mockPayment := mocks.NewMockPaymentGateway(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)

		sub := createActiveSub("user-123", 1, true, 5*24*time.Hour) // within discount window

		mockSubRepo.EXPECT().
			GetActiveByUserID(ctx, cmd.UserID).
			Return(sub, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, int64(1)).
			Return(validPlan, nil)

		// Payment creation expects amount after discount (10000 * 90% = 9000)
		expectedAmount := int64(9000)
		mockPayment.EXPECT().
			CreatePayment(ctx, cmd.UserID, expectedAmount, "Renewal of Premium Plan", gomock.Any()).
			Return("txn-123", "https://pay.example.com/123", nil)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockSubRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			DoAndReturn(func(_ context.Context, _ pgx.Tx, s *domain.Subscription) (*domain.Subscription, error) {
				assert.Equal(t, "txn-123", s.PaymentTransactionID)
				return s, nil
			})

		mockTx.EXPECT().Commit(ctx).Return(nil)
		mockTx.EXPECT().Rollback(ctx).Return(nil).AnyTimes()

		// --- Cache invalidation expectations ---
		mockCache.EXPECT().
			Delete(gomock.Any(), cache.BuildUserStatusKey(cmd.UserID)).
			Return(nil)
		mockCache.EXPECT().
			Delete(gomock.Any(), cache.BuildAdminGetKey(sub.ID)).
			Return(nil)
		mockCache.EXPECT().
			DeletePattern(gomock.Any(), cache.KeyPatternAdminListAll).
			Return(nil)

		handler := NewRenewSubscriptionHandler(
			mockPlanReader,
			mockSubRepo,
			mockTxStarter,
			mockPayment,
			mockEventPub,
			mockCache,
			testLogger,
		)

		resp, err := handler.Handle(ctx, cmd)
		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, "txn-123", resp.TransactionID)
		assert.Equal(t, "https://pay.example.com/123", resp.RedirectURL)
	})

	t.Run("success – renewal without discount (outside window)", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
		ctx := context.Background()

		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)
		mockPayment := mocks.NewMockPaymentGateway(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)

		sub := createActiveSub("user-123", 1, true, 10*24*time.Hour) // outside discount window

		mockSubRepo.EXPECT().
			GetActiveByUserID(ctx, cmd.UserID).
			Return(sub, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, int64(1)).
			Return(validPlan, nil)

		// Payment creation expects full amount (no discount)
		mockPayment.EXPECT().
			CreatePayment(ctx, cmd.UserID, int64(10000), "Renewal of Premium Plan", gomock.Any()).
			Return("txn-456", "https://pay.example.com/456", nil)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockSubRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			Return(sub, nil)

		mockTx.EXPECT().Commit(ctx).Return(nil)
		mockTx.EXPECT().Rollback(ctx).Return(nil).AnyTimes()

		// --- Cache invalidation expectations ---
		mockCache.EXPECT().
			Delete(gomock.Any(), cache.BuildUserStatusKey(cmd.UserID)).
			Return(nil)
		mockCache.EXPECT().
			Delete(gomock.Any(), cache.BuildAdminGetKey(sub.ID)).
			Return(nil)
		mockCache.EXPECT().
			DeletePattern(gomock.Any(), cache.KeyPatternAdminListAll).
			Return(nil)

		handler := NewRenewSubscriptionHandler(
			mockPlanReader,
			mockSubRepo,
			mockTxStarter,
			mockPayment,
			mockEventPub,
			mockCache,
			testLogger,
		)

		resp, err := handler.Handle(ctx, cmd)
		require.NoError(t, err)
		assert.Equal(t, "txn-456", resp.TransactionID)
	})

	t.Run("success – renewal with different plan specified", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
		ctx := context.Background()

		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)
		mockPayment := mocks.NewMockPaymentGateway(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)

		sub := createActiveSub("user-123", 1, true, 5*24*time.Hour)
		cmdWithPlan := RenewSubscriptionCommand{
			UserID: "user-123",
			PlanID: 2, // different plan
		}

		plan2 := &infrastructure.PlanView{
			ID:              2,
			Title:           "Pro Plan",
			PriceAmount:     15000,
			IsActive:        true,
			RenewalDiscount: 15,
		}

		mockSubRepo.EXPECT().
			GetActiveByUserID(ctx, cmdWithPlan.UserID).
			Return(sub, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, int64(2)).
			Return(plan2, nil)

		// Amount after 15% discount: 15000 * 85% = 12750
		expectedAmount := int64(12750)
		mockPayment.EXPECT().
			CreatePayment(ctx, cmdWithPlan.UserID, expectedAmount, "Renewal of Pro Plan", gomock.Any()).
			Return("txn-789", "https://pay.example.com/789", nil)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockSubRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			Return(sub, nil)

		mockTx.EXPECT().Commit(ctx).Return(nil)
		mockTx.EXPECT().Rollback(ctx).Return(nil).AnyTimes()

		// --- Cache invalidation expectations ---
		mockCache.EXPECT().
			Delete(gomock.Any(), cache.BuildUserStatusKey(cmdWithPlan.UserID)).
			Return(nil)
		mockCache.EXPECT().
			Delete(gomock.Any(), cache.BuildAdminGetKey(sub.ID)).
			Return(nil)
		mockCache.EXPECT().
			DeletePattern(gomock.Any(), cache.KeyPatternAdminListAll).
			Return(nil)

		handler := NewRenewSubscriptionHandler(
			mockPlanReader,
			mockSubRepo,
			mockTxStarter,
			mockPayment,
			mockEventPub,
			mockCache,
			testLogger,
		)

		resp, err := handler.Handle(ctx, cmdWithPlan)
		require.NoError(t, err)
		assert.Equal(t, "txn-789", resp.TransactionID)
	})

	t.Run("success – cache invalidation fails, but operation succeeds", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
		ctx := context.Background()

		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)
		mockPayment := mocks.NewMockPaymentGateway(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)

		sub := createActiveSub("user-123", 1, true, 5*24*time.Hour)

		mockSubRepo.EXPECT().
			GetActiveByUserID(ctx, cmd.UserID).
			Return(sub, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, int64(1)).
			Return(validPlan, nil)

		mockPayment.EXPECT().
			CreatePayment(ctx, cmd.UserID, int64(9000), "Renewal of Premium Plan", gomock.Any()).
			Return("txn-123", "https://pay.example.com/123", nil)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockSubRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			Return(sub, nil)

		mockTx.EXPECT().Commit(ctx).Return(nil)
		mockTx.EXPECT().Rollback(ctx).Return(nil).AnyTimes()

		// Cache invalidation fails – allow with AnyTimes.
		mockCache.EXPECT().
			Delete(gomock.Any(), gomock.Any()).
			Return(errors.New("cache error")).AnyTimes()
		mockCache.EXPECT().
			DeletePattern(gomock.Any(), gomock.Any()).
			Return(errors.New("cache error")).AnyTimes()

		handler := NewRenewSubscriptionHandler(
			mockPlanReader,
			mockSubRepo,
			mockTxStarter,
			mockPayment,
			mockEventPub,
			mockCache,
			testLogger,
		)

		resp, err := handler.Handle(ctx, cmd)
		require.NoError(t, err)
		assert.Equal(t, "txn-123", resp.TransactionID)
	})

	// --- Error cases (no cache calls expected) ---

	t.Run("error – no active subscription", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
		ctx := context.Background()

		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockPayment := mocks.NewMockPaymentGateway(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)

		mockSubRepo.EXPECT().
			GetActiveByUserID(ctx, cmd.UserID).
			Return(nil, nil)

		handler := NewRenewSubscriptionHandler(
			mockPlanReader,
			mockSubRepo,
			mockTxStarter,
			mockPayment,
			mockEventPub,
			mockCache,
			testLogger,
		)

		resp, err := handler.Handle(ctx, cmd)
		require.ErrorIs(t, err, domain.ErrNoActiveSubscription)
		assert.Nil(t, resp)
	})

	t.Run("error – subscription already expired", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
		ctx := context.Background()

		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockPayment := mocks.NewMockPaymentGateway(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)

		sub := createActiveSub("user-123", 1, true, -1*time.Hour) // end date in past
		mockSubRepo.EXPECT().
			GetActiveByUserID(ctx, cmd.UserID).
			Return(sub, nil)

		handler := NewRenewSubscriptionHandler(
			mockPlanReader,
			mockSubRepo,
			mockTxStarter,
			mockPayment,
			mockEventPub,
			mockCache,
			testLogger,
		)

		resp, err := handler.Handle(ctx, cmd)
		require.ErrorIs(t, err, domain.ErrCannotRenewExpired)
		assert.Nil(t, resp)
	})

	t.Run("error – subscription status not active", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
		ctx := context.Background()

		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockPayment := mocks.NewMockPaymentGateway(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)

		sub := createActiveSub("user-123", 1, true, 5*24*time.Hour)
		sub.Status = domain.StatusCancelled // not active
		mockSubRepo.EXPECT().
			GetActiveByUserID(ctx, cmd.UserID).
			Return(sub, nil)

		handler := NewRenewSubscriptionHandler(
			mockPlanReader,
			mockSubRepo,
			mockTxStarter,
			mockPayment,
			mockEventPub,
			mockCache,
			testLogger,
		)

		resp, err := handler.Handle(ctx, cmd)
		require.ErrorIs(t, err, domain.ErrSubscriptionNotActive)
		assert.Nil(t, resp)
	})

	t.Run("error – plan not found", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
		ctx := context.Background()

		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockPayment := mocks.NewMockPaymentGateway(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)

		sub := createActiveSub("user-123", 99, true, 5*24*time.Hour)
		mockSubRepo.EXPECT().
			GetActiveByUserID(ctx, cmd.UserID).
			Return(sub, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, int64(99)).
			Return(nil, planDomain.ErrPlanNotFound)

		handler := NewRenewSubscriptionHandler(
			mockPlanReader,
			mockSubRepo,
			mockTxStarter,
			mockPayment,
			mockEventPub,
			mockCache,
			testLogger,
		)

		resp, err := handler.Handle(ctx, cmd)
		require.ErrorIs(t, err, domain.ErrPlanNotFound)
		assert.Nil(t, resp)
	})

	t.Run("error – plan inactive", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
		ctx := context.Background()

		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockPayment := mocks.NewMockPaymentGateway(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)

		sub := createActiveSub("user-123", 1, true, 5*24*time.Hour)
		mockSubRepo.EXPECT().
			GetActiveByUserID(ctx, cmd.UserID).
			Return(sub, nil)

		inactivePlan := *validPlan
		inactivePlan.IsActive = false
		mockPlanReader.EXPECT().
			GetByID(ctx, int64(1)).
			Return(&inactivePlan, nil)

		handler := NewRenewSubscriptionHandler(
			mockPlanReader,
			mockSubRepo,
			mockTxStarter,
			mockPayment,
			mockEventPub,
			mockCache,
			testLogger,
		)

		resp, err := handler.Handle(ctx, cmd)
		require.ErrorIs(t, err, domain.ErrPlanInactive)
		assert.Nil(t, resp)
	})

	t.Run("error – payment gateway fails", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
		ctx := context.Background()

		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockPayment := mocks.NewMockPaymentGateway(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)

		sub := createActiveSub("user-123", 1, true, 5*24*time.Hour)
		mockSubRepo.EXPECT().
			GetActiveByUserID(ctx, cmd.UserID).
			Return(sub, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, int64(1)).
			Return(validPlan, nil)

		mockPayment.EXPECT().
			CreatePayment(ctx, cmd.UserID, int64(9000), "Renewal of Premium Plan", gomock.Any()).
			Return("", "", errors.New("payment service unavailable"))

		handler := NewRenewSubscriptionHandler(
			mockPlanReader,
			mockSubRepo,
			mockTxStarter,
			mockPayment,
			mockEventPub,
			mockCache,
			testLogger,
		)

		resp, err := handler.Handle(ctx, cmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "payment initiation failed")
		assert.Nil(t, resp)
	})

	t.Run("error – BeginTx fails after payment", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
		ctx := context.Background()

		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockPayment := mocks.NewMockPaymentGateway(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)

		sub := createActiveSub("user-123", 1, true, 5*24*time.Hour)
		mockSubRepo.EXPECT().
			GetActiveByUserID(ctx, cmd.UserID).
			Return(sub, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, int64(1)).
			Return(validPlan, nil)

		mockPayment.EXPECT().
			CreatePayment(ctx, cmd.UserID, int64(9000), "Renewal of Premium Plan", gomock.Any()).
			Return("txn-123", "https://pay.example.com/123", nil)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(nil, errors.New("connection failed"))

		handler := NewRenewSubscriptionHandler(
			mockPlanReader,
			mockSubRepo,
			mockTxStarter,
			mockPayment,
			mockEventPub,
			mockCache,
			testLogger,
		)

		resp, err := handler.Handle(ctx, cmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "connection failed")
		assert.Nil(t, resp)
	})

	t.Run("error – Save fails", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
		ctx := context.Background()

		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)
		mockPayment := mocks.NewMockPaymentGateway(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)

		sub := createActiveSub("user-123", 1, true, 5*24*time.Hour)
		mockSubRepo.EXPECT().
			GetActiveByUserID(ctx, cmd.UserID).
			Return(sub, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, int64(1)).
			Return(validPlan, nil)

		mockPayment.EXPECT().
			CreatePayment(ctx, cmd.UserID, int64(9000), "Renewal of Premium Plan", gomock.Any()).
			Return("txn-123", "https://pay.example.com/123", nil)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockSubRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			Return(nil, errors.New("db error"))

		mockTx.EXPECT().Rollback(ctx).Return(nil)

		handler := NewRenewSubscriptionHandler(
			mockPlanReader,
			mockSubRepo,
			mockTxStarter,
			mockPayment,
			mockEventPub,
			mockCache,
			testLogger,
		)

		resp, err := handler.Handle(ctx, cmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "db error")
		assert.Nil(t, resp)
	})

	t.Run("error – Commit fails", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
		ctx := context.Background()

		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)
		mockPayment := mocks.NewMockPaymentGateway(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)

		sub := createActiveSub("user-123", 1, true, 5*24*time.Hour)
		mockSubRepo.EXPECT().
			GetActiveByUserID(ctx, cmd.UserID).
			Return(sub, nil)

		mockPlanReader.EXPECT().
			GetByID(ctx, int64(1)).
			Return(validPlan, nil)

		mockPayment.EXPECT().
			CreatePayment(ctx, cmd.UserID, int64(9000), "Renewal of Premium Plan", gomock.Any()).
			Return("txn-123", "https://pay.example.com/123", nil)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockSubRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			Return(sub, nil)

		mockTx.EXPECT().Commit(ctx).Return(errors.New("commit failed"))
		mockTx.EXPECT().Rollback(ctx).Return(nil)

		handler := NewRenewSubscriptionHandler(
			mockPlanReader,
			mockSubRepo,
			mockTxStarter,
			mockPayment,
			mockEventPub,
			mockCache,
			testLogger,
		)

		resp, err := handler.Handle(ctx, cmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "commit failed")
		assert.Nil(t, resp)
	})
}
