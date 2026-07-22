package commands

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"subscription-service/internal/common/cache"
	cacheMocks "subscription-service/internal/common/mocks"
	"subscription-service/internal/subscription/application/mocks"
	"subscription-service/internal/subscription/domain"
)

func TestEnableAutoRenewHandler_Handle(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockCache := cacheMocks.NewMockCache(ctrl)
	testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx := context.Background()

	// Base command.
	cmd := EnableAutoRenewCommand{
		UserID: "user-123",
	}

	// Helper: create a valid active subscription.
	createActiveSub := func() *domain.Subscription {
		sub, _ := domain.NewSubscription("user-123", 1, true)
		sub.SetID("sub-uuid")
		sub.Status = domain.StatusActive
		sub.AutoRenewEnabled = false
		sub.PaymentAmount = 10000
		return sub
	}

	t.Run("success – enables auto-renew and invalidates cache", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		sub := createActiveSub()

		mockRepo.EXPECT().
			GetActiveByUserID(ctx, cmd.UserID).
			Return(sub, nil)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			DoAndReturn(func(_ context.Context, _ pgx.Tx, s *domain.Subscription) (*domain.Subscription, error) {
				assert.True(t, s.AutoRenewEnabled)
				return s, nil
			})

		// EnableAutoRenew does NOT emit an event, so no event publish expected.
		mockEventPub.EXPECT().
			PublishSubscriptionEvents(gomock.Any(), gomock.Any(), gomock.Any()).
			Times(0)

		mockTx.EXPECT().Commit(ctx).Return(nil)
		mockTx.EXPECT().Rollback(ctx).Return(nil).AnyTimes()

		// --- Cache invalidation expectations ---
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

		handler := NewEnableAutoRenewHandler(mockRepo, mockEventPub, mockTxStarter, mockCache, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, sub.ID, resp.ID)
		assert.True(t, resp.AutoRenewEnabled)
	})

	t.Run("success – cache invalidation fails, but operation succeeds", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		sub := createActiveSub()

		mockRepo.EXPECT().
			GetActiveByUserID(ctx, cmd.UserID).
			Return(sub, nil)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			Return(sub, nil)

		mockEventPub.EXPECT().
			PublishSubscriptionEvents(gomock.Any(), gomock.Any(), gomock.Any()).
			Times(0)

		mockTx.EXPECT().Commit(ctx).Return(nil)
		mockTx.EXPECT().Rollback(ctx).Return(nil).AnyTimes()

		// Cache invalidation fails – allow with AnyTimes.
		mockCache.EXPECT().
			Delete(gomock.Any(), gomock.Any()).
			Return(errors.New("cache error")).AnyTimes()
		mockCache.EXPECT().
			DeletePattern(gomock.Any(), gomock.Any()).
			Return(errors.New("cache error")).AnyTimes()

		handler := NewEnableAutoRenewHandler(mockRepo, mockEventPub, mockTxStarter, mockCache, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.True(t, resp.AutoRenewEnabled)
	})

	t.Run("error – no active subscription", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)

		mockRepo.EXPECT().
			GetActiveByUserID(ctx, cmd.UserID).
			Return(nil, nil)

		handler := NewEnableAutoRenewHandler(mockRepo, mockEventPub, mockTxStarter, mockCache, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.ErrorIs(t, err, domain.ErrNoActiveSubscription)
		assert.Nil(t, resp)
	})

	t.Run("error – GetActiveByUserID returns database error", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)

		dbErr := errors.New("database connection lost")
		mockRepo.EXPECT().
			GetActiveByUserID(ctx, cmd.UserID).
			Return(nil, dbErr)

		handler := NewEnableAutoRenewHandler(mockRepo, mockEventPub, mockTxStarter, mockCache, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.ErrorIs(t, err, dbErr)
		assert.Nil(t, resp)
	})

	t.Run("error – auto-renew already enabled", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)

		sub := createActiveSub()
		sub.AutoRenewEnabled = true // already enabled

		mockRepo.EXPECT().
			GetActiveByUserID(ctx, cmd.UserID).
			Return(sub, nil)

		handler := NewEnableAutoRenewHandler(mockRepo, mockEventPub, mockTxStarter, mockCache, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.ErrorIs(t, err, domain.ErrAutoRenewAlreadyEnabled)
		assert.Nil(t, resp)
	})

	t.Run("error – BeginTx fails", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)

		sub := createActiveSub()

		mockRepo.EXPECT().
			GetActiveByUserID(ctx, cmd.UserID).
			Return(sub, nil)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(nil, errors.New("connection failed"))

		handler := NewEnableAutoRenewHandler(mockRepo, mockEventPub, mockTxStarter, mockCache, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to begin tx")
		assert.Nil(t, resp)
	})

	t.Run("error – Save fails", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		sub := createActiveSub()

		mockRepo.EXPECT().
			GetActiveByUserID(ctx, cmd.UserID).
			Return(sub, nil)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			Return(nil, errors.New("db error"))

		mockTx.EXPECT().Rollback(ctx).Return(nil)

		handler := NewEnableAutoRenewHandler(mockRepo, mockEventPub, mockTxStarter, mockCache, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "db error")
		assert.Nil(t, resp)
	})

	t.Run("error – Commit fails", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		sub := createActiveSub()

		mockRepo.EXPECT().
			GetActiveByUserID(ctx, cmd.UserID).
			Return(sub, nil)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			Return(sub, nil)

		// No events expected.
		mockTx.EXPECT().Commit(ctx).Return(errors.New("commit failed"))
		mockTx.EXPECT().Rollback(ctx).Return(nil)

		handler := NewEnableAutoRenewHandler(mockRepo, mockEventPub, mockTxStarter, mockCache, testLogger)
		resp, err := handler.Handle(ctx, cmd)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "commit failed")
		assert.Nil(t, resp)
	})
}
