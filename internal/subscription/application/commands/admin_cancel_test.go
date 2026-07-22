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

func TestAdminCancelSubscriptionHandler_Handle(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockCache := cacheMocks.NewMockCache(ctrl)
	testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx := context.Background()

	// Helper: create a valid active subscription.
	createActiveSub := func() *domain.Subscription {
		sub, _ := domain.NewSubscription("user-123", 1, true)
		sub.SetID("550e8400-e29b-41d4-a716-446655440000")
		sub.Status = domain.StatusActive
		sub.PaymentAmount = 10000
		return sub
	}

	// Helper: create a valid command.
	validCmd := AdminCancelSubscriptionCommand{
		AdminID:        "admin-456",
		SubscriptionID: "550e8400-e29b-41d4-a716-446655440000",
	}

	t.Run("success – cancels subscription and invalidates cache", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		sub := createActiveSub()

		mockRepo.EXPECT().
			GetByID(ctx, validCmd.SubscriptionID).
			Return(sub, nil)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			DoAndReturn(func(_ context.Context, _ pgx.Tx, s *domain.Subscription) (*domain.Subscription, error) {
				assert.Equal(t, domain.StatusCancelled, s.Status)
				assert.NotNil(t, s.CancelledAt)
				return s, nil
			})

		mockEventPub.EXPECT().
			PublishSubscriptionEvents(ctx, mockTx, gomock.Any()).
			DoAndReturn(func(_ context.Context, _ pgx.Tx, events ...domain.DomainEvent) error {
				assert.Len(t, events, 1)
				assert.Equal(t, "subscription.cancelled", events[0].EventType())
				return nil
			})

		mockTx.EXPECT().Commit(ctx).Return(nil)
		mockTx.EXPECT().Rollback(ctx).Return(nil).AnyTimes()

		// Cache invalidation as per helpers.go
		mockCache.EXPECT().
			Delete(gomock.Any(), cache.BuildUserStatusKey(sub.UserID)).
			Return(nil)
		mockCache.EXPECT().
			Delete(gomock.Any(), cache.BuildAdminGetKey(sub.ID)).
			Return(nil)
		mockCache.EXPECT().
			DeletePattern(gomock.Any(), cache.KeyPatternAdminListAll).
			Return(nil)

		handler := NewAdminCancelSubscriptionHandler(mockRepo, mockEventPub, mockTxStarter, mockCache, testLogger)
		result, err := handler.Handle(ctx, validCmd)

		require.NoError(t, err)
		assert.Equal(t, string(domain.StatusCancelled), result.Status)
		assert.NotNil(t, result.CancelledAt)
	})

	t.Run("success – cache invalidation fails, but operation succeeds", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		sub := createActiveSub()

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

		mockTx.EXPECT().Commit(ctx).Return(nil)
		mockTx.EXPECT().Rollback(ctx).Return(nil).AnyTimes()

		// Cache invalidation errors – we allow them with AnyTimes.
		mockCache.EXPECT().
			Delete(gomock.Any(), gomock.Any()).
			Return(errors.New("cache error")).AnyTimes()
		mockCache.EXPECT().
			DeletePattern(gomock.Any(), gomock.Any()).
			Return(errors.New("cache error")).AnyTimes()

		handler := NewAdminCancelSubscriptionHandler(mockRepo, mockEventPub, mockTxStarter, mockCache, testLogger)
		result, err := handler.Handle(ctx, validCmd)

		require.NoError(t, err)
		assert.Equal(t, string(domain.StatusCancelled), result.Status)
	})

	t.Run("error – subscription not found", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)

		mockRepo.EXPECT().
			GetByID(ctx, validCmd.SubscriptionID).
			Return(nil, domain.ErrSubscriptionNotFound)

		handler := NewAdminCancelSubscriptionHandler(mockRepo, mockEventPub, mockTxStarter, mockCache, testLogger)
		_, err := handler.Handle(ctx, validCmd)

		require.ErrorIs(t, err, domain.ErrSubscriptionNotFound)
	})

	t.Run("error – GetByID fails with generic error", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)

		dbErr := errors.New("database connection lost")
		mockRepo.EXPECT().
			GetByID(ctx, validCmd.SubscriptionID).
			Return(nil, dbErr)

		handler := NewAdminCancelSubscriptionHandler(mockRepo, mockEventPub, mockTxStarter, mockCache, testLogger)
		_, err := handler.Handle(ctx, validCmd)

		require.ErrorIs(t, err, dbErr)
	})

	t.Run("error – subscription is not active", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)

		sub := createActiveSub()
		sub.Status = domain.StatusExpired // not active

		mockRepo.EXPECT().
			GetByID(ctx, validCmd.SubscriptionID).
			Return(sub, nil)

		handler := NewAdminCancelSubscriptionHandler(mockRepo, mockEventPub, mockTxStarter, mockCache, testLogger)
		_, err := handler.Handle(ctx, validCmd)

		require.ErrorIs(t, err, domain.ErrSubscriptionNotActive)
	})

	t.Run("error – BeginTx fails", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)

		sub := createActiveSub()

		mockRepo.EXPECT().
			GetByID(ctx, validCmd.SubscriptionID).
			Return(sub, nil)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(nil, errors.New("connection failed"))

		handler := NewAdminCancelSubscriptionHandler(mockRepo, mockEventPub, mockTxStarter, mockCache, testLogger)
		_, err := handler.Handle(ctx, validCmd)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to begin tx")
	})

	t.Run("error – Save fails", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		sub := createActiveSub()

		mockRepo.EXPECT().
			GetByID(ctx, validCmd.SubscriptionID).
			Return(sub, nil)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			Return(nil, errors.New("save error"))

		mockTx.EXPECT().Rollback(ctx).Return(nil)

		handler := NewAdminCancelSubscriptionHandler(mockRepo, mockEventPub, mockTxStarter, mockCache, testLogger)
		_, err := handler.Handle(ctx, validCmd)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "save error")
	})

	t.Run("error – PublishSubscriptionEvents fails", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		sub := createActiveSub()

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
			Return(errors.New("outbox save failed"))

		mockTx.EXPECT().Rollback(ctx).Return(nil)

		handler := NewAdminCancelSubscriptionHandler(mockRepo, mockEventPub, mockTxStarter, mockCache, testLogger)
		_, err := handler.Handle(ctx, validCmd)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "outbox save failed")
	})

	t.Run("error – Commit fails", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		sub := createActiveSub()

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

		mockTx.EXPECT().Commit(ctx).Return(errors.New("commit failed"))
		mockTx.EXPECT().Rollback(ctx).Return(nil)

		handler := NewAdminCancelSubscriptionHandler(mockRepo, mockEventPub, mockTxStarter, mockCache, testLogger)
		_, err := handler.Handle(ctx, validCmd)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "commit failed")
	})
}
