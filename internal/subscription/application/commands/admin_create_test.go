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

func TestAdminCreateSubscriptionHandler_Handle(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockCache := cacheMocks.NewMockCache(ctrl)
	testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx := context.Background()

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

	validCmd := AdminCreateSubscriptionCommand{
		AdminID:         "admin-123",
		UserID:          "user-456",
		PlanID:          1,
		AutoRenew:       true,
		PaymentAmount:   0,
		DiscountApplied: 0,
		StartDate:       time.Time{},
		EndDate:         time.Time{},
	}

	t.Run("success with defaults", func(t *testing.T) {
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		mockPlanReader.EXPECT().
			GetByID(ctx, validCmd.PlanID).
			Return(validPlanView, nil)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockSubRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			DoAndReturn(func(_ context.Context, _ pgx.Tx, sub *domain.Subscription) (*domain.Subscription, error) {
				assert.Equal(t, "user-456", sub.UserID)
				assert.Equal(t, int64(1), sub.PlanID)
				assert.Equal(t, domain.StatusActive, sub.Status)
				assert.Equal(t, int64(10000), sub.PaymentAmount)
				assert.Equal(t, 0, sub.DiscountApplied)
				assert.True(t, sub.AutoRenewEnabled)
				assert.NotZero(t, sub.StartDate)
				assert.NotZero(t, sub.EndDate)
				sub.SetID("uuid-123")
				return sub, nil
			})

		mockEventPub.EXPECT().
			PublishSubscriptionEvents(ctx, mockTx, gomock.Any()).
			DoAndReturn(func(_ context.Context, _ pgx.Tx, events ...domain.DomainEvent) error {
				assert.Len(t, events, 1)
				assert.Equal(t, "subscription.admin_created", events[0].EventType())
				return nil
			})

		mockTx.EXPECT().Commit(ctx).Return(nil)
		mockTx.EXPECT().Rollback(ctx).Return(nil).AnyTimes()

		// Cache invalidation expectations.
		mockCache.EXPECT().
			Delete(gomock.Any(), cache.BuildUserStatusKey(validCmd.UserID)).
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

		handler := NewAdminCreateSubscriptionHandler(
			mockPlanReader,
			mockSubRepo,
			mockEventPub,
			mockTxStarter,
			mockCache,
			testLogger,
		)

		result, err := handler.Handle(ctx, validCmd)
		require.NoError(t, err)
		assert.NotNil(t, result)
		assert.Equal(t, "uuid-123", result.ID)
	})

	t.Run("success with explicit payment amount and dates", func(t *testing.T) {
		cmd := validCmd
		cmd.PaymentAmount = 15000
		cmd.DiscountApplied = 10
		now := time.Now().UTC()
		cmd.StartDate = now
		cmd.EndDate = now.Add(365 * 24 * time.Hour)

		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		mockPlanReader.EXPECT().
			GetByID(ctx, cmd.PlanID).
			Return(validPlanView, nil)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockSubRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			DoAndReturn(func(_ context.Context, _ pgx.Tx, sub *domain.Subscription) (*domain.Subscription, error) {
				assert.Equal(t, int64(15000), sub.PaymentAmount)
				assert.Equal(t, 10, sub.DiscountApplied)
				assert.Equal(t, now, sub.StartDate)
				assert.Equal(t, now.Add(365*24*time.Hour), sub.EndDate)
				sub.SetID("uuid-456")
				return sub, nil
			})

		mockEventPub.EXPECT().
			PublishSubscriptionEvents(ctx, mockTx, gomock.Any()).
			Return(nil)

		mockTx.EXPECT().Commit(ctx).Return(nil)
		mockTx.EXPECT().Rollback(ctx).Return(nil).AnyTimes()

		mockCache.EXPECT().
			Delete(gomock.Any(), cache.BuildUserStatusKey(cmd.UserID)).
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

		handler := NewAdminCreateSubscriptionHandler(
			mockPlanReader,
			mockSubRepo,
			mockEventPub,
			mockTxStarter,
			mockCache,
			testLogger,
		)

		result, err := handler.Handle(ctx, cmd)
		require.NoError(t, err)
		assert.NotNil(t, result)
		assert.Equal(t, "uuid-456", result.ID)
	})

	t.Run("success – cache invalidation fails, but operation succeeds", func(t *testing.T) {
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		mockPlanReader.EXPECT().
			GetByID(ctx, validCmd.PlanID).
			Return(validPlanView, nil)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockSubRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			DoAndReturn(func(_ context.Context, _ pgx.Tx, sub *domain.Subscription) (*domain.Subscription, error) {
				sub.SetID("uuid-123")
				return sub, nil
			})

		mockEventPub.EXPECT().
			PublishSubscriptionEvents(ctx, mockTx, gomock.Any()).
			Return(nil)

		mockTx.EXPECT().Commit(ctx).Return(nil)
		mockTx.EXPECT().Rollback(ctx).Return(nil).AnyTimes()

		// Cache invalidation errors – we allow with AnyTimes.
		mockCache.EXPECT().
			Delete(gomock.Any(), gomock.Any()).
			Return(errors.New("cache error")).AnyTimes()
		mockCache.EXPECT().
			DeletePattern(gomock.Any(), gomock.Any()).
			Return(errors.New("cache error")).AnyTimes()

		handler := NewAdminCreateSubscriptionHandler(
			mockPlanReader,
			mockSubRepo,
			mockEventPub,
			mockTxStarter,
			mockCache,
			testLogger,
		)

		result, err := handler.Handle(ctx, validCmd)
		require.NoError(t, err)
		assert.NotNil(t, result)
		assert.Equal(t, "uuid-123", result.ID)
	})

	t.Run("error: plan not found", func(t *testing.T) {
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)

		mockPlanReader.EXPECT().
			GetByID(ctx, validCmd.PlanID).
			Return(nil, domain.ErrPlanNotFound)

		handler := NewAdminCreateSubscriptionHandler(
			mockPlanReader,
			mockSubRepo,
			mockEventPub,
			mockTxStarter,
			mockCache,
			testLogger,
		)

		_, err := handler.Handle(ctx, validCmd)
		require.ErrorIs(t, err, domain.ErrPlanNotFound)
	})

	t.Run("error: plan inactive", func(t *testing.T) {
		inactivePlan := *validPlanView
		inactivePlan.IsActive = false

		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)

		mockPlanReader.EXPECT().
			GetByID(ctx, validCmd.PlanID).
			Return(&inactivePlan, nil)

		handler := NewAdminCreateSubscriptionHandler(
			mockPlanReader,
			mockSubRepo,
			mockEventPub,
			mockTxStarter,
			mockCache,
			testLogger,
		)

		_, err := handler.Handle(ctx, validCmd)
		require.ErrorIs(t, err, domain.ErrPlanNotActivated)
	})

	t.Run("error: invalid discount (negative)", func(t *testing.T) {
		cmd := validCmd
		cmd.DiscountApplied = -5

		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)

		mockPlanReader.EXPECT().
			GetByID(ctx, cmd.PlanID).
			Return(validPlanView, nil)

		handler := NewAdminCreateSubscriptionHandler(
			mockPlanReader,
			mockSubRepo,
			mockEventPub,
			mockTxStarter,
			mockCache,
			testLogger,
		)

		_, err := handler.Handle(ctx, cmd)
		require.ErrorIs(t, err, domain.ErrInvalidInput)
	})

	t.Run("error: invalid discount (>100)", func(t *testing.T) {
		cmd := validCmd
		cmd.DiscountApplied = 150

		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)

		mockPlanReader.EXPECT().
			GetByID(ctx, cmd.PlanID).
			Return(validPlanView, nil)

		handler := NewAdminCreateSubscriptionHandler(
			mockPlanReader,
			mockSubRepo,
			mockEventPub,
			mockTxStarter,
			mockCache,
			testLogger,
		)

		_, err := handler.Handle(ctx, cmd)
		require.ErrorIs(t, err, domain.ErrInvalidInput)
	})

	t.Run("error: domain activation fails (invalid end date)", func(t *testing.T) {
		cmd := validCmd
		cmd.EndDate = time.Now().Add(-1 * time.Hour)

		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)

		mockPlanReader.EXPECT().
			GetByID(ctx, cmd.PlanID).
			Return(validPlanView, nil)

		handler := NewAdminCreateSubscriptionHandler(
			mockPlanReader,
			mockSubRepo,
			mockEventPub,
			mockTxStarter,
			mockCache,
			testLogger,
		)

		_, err := handler.Handle(ctx, cmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "end date must be after start date")
	})

	t.Run("error: BeginTx fails", func(t *testing.T) {
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)

		mockPlanReader.EXPECT().
			GetByID(ctx, validCmd.PlanID).
			Return(validPlanView, nil)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(nil, errors.New("connection failed"))

		handler := NewAdminCreateSubscriptionHandler(
			mockPlanReader,
			mockSubRepo,
			mockEventPub,
			mockTxStarter,
			mockCache,
			testLogger,
		)

		_, err := handler.Handle(ctx, validCmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to begin tx")
	})

	t.Run("error: Save fails", func(t *testing.T) {
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		mockPlanReader.EXPECT().
			GetByID(ctx, validCmd.PlanID).
			Return(validPlanView, nil)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockSubRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			Return(nil, errors.New("duplicate key"))

		mockTx.EXPECT().Rollback(ctx).Return(nil)

		handler := NewAdminCreateSubscriptionHandler(
			mockPlanReader,
			mockSubRepo,
			mockEventPub,
			mockTxStarter,
			mockCache,
			testLogger,
		)

		_, err := handler.Handle(ctx, validCmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "duplicate key")
	})

	t.Run("error: PublishSubscriptionEvents fails", func(t *testing.T) {
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		mockPlanReader.EXPECT().
			GetByID(ctx, validCmd.PlanID).
			Return(validPlanView, nil)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockSubRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			DoAndReturn(func(_ context.Context, _ pgx.Tx, sub *domain.Subscription) (*domain.Subscription, error) {
				sub.SetID("uuid-123")
				return sub, nil
			})

		mockEventPub.EXPECT().
			PublishSubscriptionEvents(ctx, mockTx, gomock.Any()).
			Return(errors.New("outbox save failed"))

		mockTx.EXPECT().Rollback(ctx).Return(nil)

		handler := NewAdminCreateSubscriptionHandler(
			mockPlanReader,
			mockSubRepo,
			mockEventPub,
			mockTxStarter,
			mockCache,
			testLogger,
		)

		_, err := handler.Handle(ctx, validCmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "outbox save failed")
	})

	t.Run("error: Commit fails", func(t *testing.T) {
		mockPlanReader := mocks.NewMockPlanReader(ctrl)
		mockSubRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		mockPlanReader.EXPECT().
			GetByID(ctx, validCmd.PlanID).
			Return(validPlanView, nil)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockSubRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			DoAndReturn(func(_ context.Context, _ pgx.Tx, sub *domain.Subscription) (*domain.Subscription, error) {
				sub.SetID("uuid-123")
				return sub, nil
			})

		mockEventPub.EXPECT().
			PublishSubscriptionEvents(ctx, mockTx, gomock.Any()).
			Return(nil)

		mockTx.EXPECT().Commit(ctx).Return(errors.New("commit failed"))
		mockTx.EXPECT().Rollback(ctx).Return(nil)

		handler := NewAdminCreateSubscriptionHandler(
			mockPlanReader,
			mockSubRepo,
			mockEventPub,
			mockTxStarter,
			mockCache,
			testLogger,
		)

		_, err := handler.Handle(ctx, validCmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "commit failed")
	})
}
