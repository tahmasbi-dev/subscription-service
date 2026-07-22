package commands

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"subscription-service/internal/common/cache"
	cacheMocks "subscription-service/internal/common/mocks"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"subscription-service/internal/subscription/application/mocks"
	"subscription-service/internal/subscription/domain"
	"subscription-service/internal/subscription/infrastructure"
)

func TestPurchaseSubscriptionHandler_Handle_UpdateTransactionIDGetByIDFails(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockCache := cacheMocks.NewMockCache(ctrl)
	testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx := context.Background()

	validPlan := &infrastructure.PlanView{
		ID:          1,
		Title:       "Premium Plan",
		PriceAmount: 10000,
		IsActive:    true,
	}

	cmd := PurchaseSubscriptionCommand{
		UserID:    "user-123",
		PlanID:    1,
		AutoRenew: true,
	}

	mockPlanReader := mocks.NewMockPlanReader(ctrl)
	mockSubRepo := mocks.NewMockRepository(ctrl)
	mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
	mockTx1 := mocks.NewMockTx(ctrl) // first transaction
	mockTx2 := mocks.NewMockTx(ctrl) // second transaction
	mockPayment := mocks.NewMockPaymentGateway(ctrl)
	mockEventPub := mocks.NewMockEventPublisher(ctrl)

	// --- First transaction: save pending subscription ---
	mockSubRepo.EXPECT().
		GetActiveByUserID(ctx, cmd.UserID).
		Return(nil, domain.ErrSubscriptionNotFound)

	mockPlanReader.EXPECT().
		GetByID(ctx, cmd.PlanID).
		Return(validPlan, nil)

	mockTxStarter.EXPECT().
		BeginTx(ctx, pgx.TxOptions{}).
		Return(mockTx1, nil)

	mockSubRepo.EXPECT().
		Save(ctx, mockTx1, gomock.Any()).
		DoAndReturn(func(_ context.Context, _ pgx.Tx, s *domain.Subscription) (*domain.Subscription, error) {
			s.SetID("uuid-123")
			return s, nil
		})

	mockTx1.EXPECT().Commit(ctx).Return(nil)
	mockTx1.EXPECT().Rollback(gomock.Any()).Return(nil).AnyTimes()

	// --- Payment gateway succeeds ---
	expectedTxID := "pay-456"
	expectedRedirect := "https://payment.example.com/pay/456"
	mockPayment.EXPECT().
		CreatePayment(ctx, cmd.UserID, validPlan.PriceAmount, "Subscription plan: Premium Plan", gomock.Any()).
		Return(expectedTxID, expectedRedirect, nil)

	// --- updateTransactionID: second transaction ---
	mockTxStarter.EXPECT().
		BeginTx(ctx, pgx.TxOptions{}).
		Return(mockTx2, nil)

	mockSubRepo.EXPECT().
		GetByID(ctx, "uuid-123").
		Return(nil, errors.New("db error"))

	mockTx2.EXPECT().Rollback(gomock.Any()).Return(nil)

	// --- Cache invalidation expectations (called regardless of updateTransactionID error) ---
	mockCache.EXPECT().
		Delete(gomock.Any(), cache.BuildUserStatusKey(cmd.UserID)).
		Return(nil)
	mockCache.EXPECT().
		Delete(gomock.Any(), cache.BuildAdminGetKey("uuid-123")).
		Return(nil)
	mockCache.EXPECT().
		DeletePattern(gomock.Any(), cache.KeyPatternAdminListAll).
		Return(nil)

	handler := NewPurchaseSubscriptionHandler(
		mockPlanReader,
		mockSubRepo,
		mockTxStarter,
		mockPayment,
		mockEventPub,
		mockCache,
		testLogger,
	)

	result, err := handler.Handle(ctx, cmd)
	require.NoError(t, err)
	assert.Equal(t, expectedRedirect, result.RedirectURL)
	assert.Equal(t, expectedTxID, result.TransactionID)
}

func TestPurchaseSubscriptionHandler_Handle_UpdateTransactionIDCommitFails(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockCache := cacheMocks.NewMockCache(ctrl)
	testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx := context.Background()

	validPlan := &infrastructure.PlanView{
		ID:          1,
		Title:       "Premium Plan",
		PriceAmount: 10000,
		IsActive:    true,
	}

	cmd := PurchaseSubscriptionCommand{
		UserID:    "user-123",
		PlanID:    1,
		AutoRenew: true,
	}

	mockPlanReader := mocks.NewMockPlanReader(ctrl)
	mockSubRepo := mocks.NewMockRepository(ctrl)
	mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
	mockTx1 := mocks.NewMockTx(ctrl) // first transaction
	mockTx2 := mocks.NewMockTx(ctrl) // second transaction
	mockPayment := mocks.NewMockPaymentGateway(ctrl)
	mockEventPub := mocks.NewMockEventPublisher(ctrl)

	// --- First transaction: save pending subscription ---
	mockSubRepo.EXPECT().
		GetActiveByUserID(ctx, cmd.UserID).
		Return(nil, domain.ErrSubscriptionNotFound)

	mockPlanReader.EXPECT().
		GetByID(ctx, cmd.PlanID).
		Return(validPlan, nil)

	mockTxStarter.EXPECT().
		BeginTx(ctx, pgx.TxOptions{}).
		Return(mockTx1, nil)

	mockSubRepo.EXPECT().
		Save(ctx, mockTx1, gomock.Any()).
		DoAndReturn(func(_ context.Context, _ pgx.Tx, s *domain.Subscription) (*domain.Subscription, error) {
			s.SetID("uuid-123")
			return s, nil
		})

	mockTx1.EXPECT().Commit(ctx).Return(nil)
	mockTx1.EXPECT().Rollback(gomock.Any()).Return(nil).AnyTimes()

	// --- Payment gateway succeeds ---
	expectedTxID := "pay-456"
	expectedRedirect := "https://payment.example.com/pay/456"
	mockPayment.EXPECT().
		CreatePayment(ctx, cmd.UserID, validPlan.PriceAmount, "Subscription plan: Premium Plan", gomock.Any()).
		Return(expectedTxID, expectedRedirect, nil)

	// --- updateTransactionID: second transaction ---
	mockTxStarter.EXPECT().
		BeginTx(ctx, pgx.TxOptions{}).
		Return(mockTx2, nil)

	mockSubRepo.EXPECT().
		GetByID(ctx, "uuid-123").
		Return(&domain.Subscription{ID: "uuid-123"}, nil)

	mockSubRepo.EXPECT().
		Save(ctx, mockTx2, gomock.Any()).
		Return(&domain.Subscription{ID: "uuid-123"}, nil)

	mockTx2.EXPECT().Commit(ctx).Return(errors.New("commit failed"))
	mockTx2.EXPECT().Rollback(gomock.Any()).Return(nil)

	// --- Cache invalidation expectations (called regardless of updateTransactionID error) ---
	mockCache.EXPECT().
		Delete(gomock.Any(), cache.BuildUserStatusKey(cmd.UserID)).
		Return(nil)
	mockCache.EXPECT().
		Delete(gomock.Any(), cache.BuildAdminGetKey("uuid-123")).
		Return(nil)
	mockCache.EXPECT().
		DeletePattern(gomock.Any(), cache.KeyPatternAdminListAll).
		Return(nil)

	handler := NewPurchaseSubscriptionHandler(
		mockPlanReader,
		mockSubRepo,
		mockTxStarter,
		mockPayment,
		mockEventPub,
		mockCache,
		testLogger,
	)

	result, err := handler.Handle(ctx, cmd)
	require.NoError(t, err) // still success
	assert.Equal(t, expectedRedirect, result.RedirectURL)
	assert.Equal(t, expectedTxID, result.TransactionID)
}

func TestPurchaseSubscriptionHandler_Handle_MarkFailedSaveFails(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockCache := cacheMocks.NewMockCache(ctrl)
	testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx := context.Background()

	validPlan := &infrastructure.PlanView{
		ID:          1,
		Title:       "Premium Plan",
		PriceAmount: 10000,
		IsActive:    true,
	}

	cmd := PurchaseSubscriptionCommand{
		UserID:    "user-123",
		PlanID:    1,
		AutoRenew: true,
	}

	mockPlanReader := mocks.NewMockPlanReader(ctrl)
	mockSubRepo := mocks.NewMockRepository(ctrl)
	mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
	mockTx1 := mocks.NewMockTx(ctrl) // first transaction
	mockTx2 := mocks.NewMockTx(ctrl) // second transaction
	mockPayment := mocks.NewMockPaymentGateway(ctrl)
	mockEventPub := mocks.NewMockEventPublisher(ctrl)

	// --- First transaction: save pending subscription ---
	mockSubRepo.EXPECT().
		GetActiveByUserID(ctx, cmd.UserID).
		Return(nil, domain.ErrSubscriptionNotFound)

	mockPlanReader.EXPECT().
		GetByID(ctx, cmd.PlanID).
		Return(validPlan, nil)

	mockTxStarter.EXPECT().
		BeginTx(ctx, pgx.TxOptions{}).
		Return(mockTx1, nil)

	mockSubRepo.EXPECT().
		Save(ctx, mockTx1, gomock.Any()).
		DoAndReturn(func(_ context.Context, _ pgx.Tx, s *domain.Subscription) (*domain.Subscription, error) {
			s.SetID("uuid-123")
			return s, nil
		})

	mockTx1.EXPECT().Commit(ctx).Return(nil)
	// Expect Rollback on tx1 (deferred, called after Commit) – it's a no-op but mock must allow it.
	mockTx1.EXPECT().Rollback(gomock.Any()).Return(nil).AnyTimes()

	// --- Payment gateway fails ---
	mockPayment.EXPECT().
		CreatePayment(ctx, cmd.UserID, validPlan.PriceAmount, "Subscription plan: Premium Plan", gomock.Any()).
		Return("", "", errors.New("payment service unavailable"))

	// --- markSubscriptionFailed: second transaction ---
	mockTxStarter.EXPECT().
		BeginTx(ctx, pgx.TxOptions{}).
		Return(mockTx2, nil)

	// GetByID must return a pending subscription so MarkAsFailed succeeds.
	mockSubRepo.EXPECT().
		GetByID(ctx, "uuid-123").
		Return(&domain.Subscription{ID: "uuid-123", Status: domain.StatusPending}, nil)

	// Save fails
	mockSubRepo.EXPECT().
		Save(ctx, mockTx2, gomock.Any()).
		Return(nil, errors.New("save error"))

	// Rollback on tx2 (deferred)
	mockTx2.EXPECT().Rollback(gomock.Any()).Return(nil)

	handler := NewPurchaseSubscriptionHandler(
		mockPlanReader,
		mockSubRepo,
		mockTxStarter,
		mockPayment,
		mockEventPub,
		mockCache,
		testLogger,
	)

	_, err := handler.Handle(ctx, cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "payment initiation failed")
}

func TestPurchaseSubscriptionHandler_Handle_Success(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockCache := cacheMocks.NewMockCache(ctrl)
	testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx := context.Background()

	validPlan := &infrastructure.PlanView{
		ID:          1,
		Title:       "Premium Plan",
		PriceAmount: 10000,
		IsActive:    true,
	}

	cmd := PurchaseSubscriptionCommand{
		UserID:    "user-123",
		PlanID:    1,
		AutoRenew: true,
	}

	mockPlanReader := mocks.NewMockPlanReader(ctrl)
	mockSubRepo := mocks.NewMockRepository(ctrl)
	mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
	mockTx1 := mocks.NewMockTx(ctrl)
	mockTx2 := mocks.NewMockTx(ctrl)
	mockPayment := mocks.NewMockPaymentGateway(ctrl)
	mockEventPub := mocks.NewMockEventPublisher(ctrl)

	// --- First transaction: save pending subscription ---
	mockSubRepo.EXPECT().
		GetActiveByUserID(ctx, cmd.UserID).
		Return(nil, domain.ErrSubscriptionNotFound)

	mockPlanReader.EXPECT().
		GetByID(ctx, cmd.PlanID).
		Return(validPlan, nil)

	mockTxStarter.EXPECT().
		BeginTx(ctx, pgx.TxOptions{}).
		Return(mockTx1, nil)

	mockSubRepo.EXPECT().
		Save(ctx, mockTx1, gomock.Any()).
		DoAndReturn(func(_ context.Context, _ pgx.Tx, s *domain.Subscription) (*domain.Subscription, error) {
			s.SetID("uuid-123")
			return s, nil
		})

	mockTx1.EXPECT().Commit(ctx).Return(nil)
	mockTx1.EXPECT().Rollback(gomock.Any()).Return(nil).AnyTimes()

	// --- Payment gateway succeeds ---
	expectedTxID := "pay-456"
	expectedRedirect := "https://payment.example.com/pay/456"
	mockPayment.EXPECT().
		CreatePayment(ctx, cmd.UserID, validPlan.PriceAmount, "Subscription plan: Premium Plan", gomock.Any()).
		Return(expectedTxID, expectedRedirect, nil)

	// --- updateTransactionID: second transaction succeeds ---
	mockTxStarter.EXPECT().
		BeginTx(ctx, pgx.TxOptions{}).
		Return(mockTx2, nil)

	mockSubRepo.EXPECT().
		GetByID(ctx, "uuid-123").
		Return(&domain.Subscription{ID: "uuid-123"}, nil)

	mockSubRepo.EXPECT().
		Save(ctx, mockTx2, gomock.Any()).
		Return(&domain.Subscription{ID: "uuid-123"}, nil)

	mockTx2.EXPECT().Commit(ctx).Return(nil)
	mockTx2.EXPECT().Rollback(gomock.Any()).Return(nil).AnyTimes()

	// --- Cache invalidation expectations ---
	mockCache.EXPECT().
		Delete(gomock.Any(), cache.BuildUserStatusKey(cmd.UserID)).
		Return(nil)
	mockCache.EXPECT().
		Delete(gomock.Any(), cache.BuildAdminGetKey("uuid-123")).
		Return(nil)
	mockCache.EXPECT().
		DeletePattern(gomock.Any(), cache.KeyPatternAdminListAll).
		Return(nil)

	handler := NewPurchaseSubscriptionHandler(
		mockPlanReader,
		mockSubRepo,
		mockTxStarter,
		mockPayment,
		mockEventPub,
		mockCache,
		testLogger,
	)

	result, err := handler.Handle(ctx, cmd)
	require.NoError(t, err)
	assert.Equal(t, expectedRedirect, result.RedirectURL)
	assert.Equal(t, expectedTxID, result.TransactionID)
}

func TestPurchaseSubscriptionHandler_Handle_Success_CacheFails(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockCache := cacheMocks.NewMockCache(ctrl)
	testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx := context.Background()

	validPlan := &infrastructure.PlanView{
		ID:          1,
		Title:       "Premium Plan",
		PriceAmount: 10000,
		IsActive:    true,
	}

	cmd := PurchaseSubscriptionCommand{
		UserID:    "user-123",
		PlanID:    1,
		AutoRenew: true,
	}

	mockPlanReader := mocks.NewMockPlanReader(ctrl)
	mockSubRepo := mocks.NewMockRepository(ctrl)
	mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
	mockTx1 := mocks.NewMockTx(ctrl)
	mockTx2 := mocks.NewMockTx(ctrl)
	mockPayment := mocks.NewMockPaymentGateway(ctrl)
	mockEventPub := mocks.NewMockEventPublisher(ctrl)

	// --- First transaction: save pending subscription ---
	mockSubRepo.EXPECT().
		GetActiveByUserID(ctx, cmd.UserID).
		Return(nil, domain.ErrSubscriptionNotFound)

	mockPlanReader.EXPECT().
		GetByID(ctx, cmd.PlanID).
		Return(validPlan, nil)

	mockTxStarter.EXPECT().
		BeginTx(ctx, pgx.TxOptions{}).
		Return(mockTx1, nil)

	mockSubRepo.EXPECT().
		Save(ctx, mockTx1, gomock.Any()).
		DoAndReturn(func(_ context.Context, _ pgx.Tx, s *domain.Subscription) (*domain.Subscription, error) {
			s.SetID("uuid-123")
			return s, nil
		})

	mockTx1.EXPECT().Commit(ctx).Return(nil)
	mockTx1.EXPECT().Rollback(gomock.Any()).Return(nil).AnyTimes()

	// --- Payment gateway succeeds ---
	expectedTxID := "pay-456"
	expectedRedirect := "https://payment.example.com/pay/456"
	mockPayment.EXPECT().
		CreatePayment(ctx, cmd.UserID, validPlan.PriceAmount, "Subscription plan: Premium Plan", gomock.Any()).
		Return(expectedTxID, expectedRedirect, nil)

	// --- updateTransactionID: second transaction succeeds ---
	mockTxStarter.EXPECT().
		BeginTx(ctx, pgx.TxOptions{}).
		Return(mockTx2, nil)

	mockSubRepo.EXPECT().
		GetByID(ctx, "uuid-123").
		Return(&domain.Subscription{ID: "uuid-123"}, nil)

	mockSubRepo.EXPECT().
		Save(ctx, mockTx2, gomock.Any()).
		Return(&domain.Subscription{ID: "uuid-123"}, nil)

	mockTx2.EXPECT().Commit(ctx).Return(nil)
	mockTx2.EXPECT().Rollback(gomock.Any()).Return(nil).AnyTimes()

	// --- Cache invalidation fails ---
	mockCache.EXPECT().
		Delete(gomock.Any(), gomock.Any()).
		Return(errors.New("cache error")).AnyTimes()
	mockCache.EXPECT().
		DeletePattern(gomock.Any(), gomock.Any()).
		Return(errors.New("cache error")).AnyTimes()

	handler := NewPurchaseSubscriptionHandler(
		mockPlanReader,
		mockSubRepo,
		mockTxStarter,
		mockPayment,
		mockEventPub,
		mockCache,
		testLogger,
	)

	result, err := handler.Handle(ctx, cmd)
	require.NoError(t, err)
	assert.Equal(t, expectedRedirect, result.RedirectURL)
	assert.Equal(t, expectedTxID, result.TransactionID)
}
