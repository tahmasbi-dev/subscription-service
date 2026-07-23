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
	"subscription-service/internal/plan/application/mocks"
	"subscription-service/internal/plan/domain"
)

func TestDeactivatePlanHandler_Handle(t *testing.T) {
	testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx := context.Background()

	baseCmd := DeactivatePlanCommand{
		ID:        1,
		Reason:    "No longer needed",
		UpdatedBy: "admin-456",
	}

	// Helper to create a valid plan for mocking.
	createValidPlan := func() *domain.Plan {
		money, _ := domain.NewMoney(10000, "IRR")
		discount, _ := domain.NewDiscountPercent(10)
		plan, _ := domain.NewPlan(
			"Test Plan",
			domain.PlanTypeMonthly,
			money,
			[]string{"customer"},
			discount,
			true,
			"description",
			"admin-123",
		)
		plan.SetID(1)
		return plan
	}

	t.Run("successful deactivation – invalidates plan cache", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		plan := createValidPlan()

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockRepo.EXPECT().
			GetByID(ctx, baseCmd.ID).
			Return(plan, nil)

		mockRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			DoAndReturn(func(_ context.Context, _ pgx.Tx, p *domain.Plan) (*domain.Plan, error) {
				assert.False(t, p.IsActive)
				assert.Equal(t, baseCmd.UpdatedBy, p.UpdatedBy)
				return p, nil
			})

		mockEventPub.EXPECT().
			PublishPlanEvents(ctx, mockTx, gomock.Any()).
			DoAndReturn(func(_ context.Context, _ pgx.Tx, events ...domain.DomainEvent) error {
				assert.Len(t, events, 1)
				assert.Equal(t, "plan.deactivated", events[0].EventType())
				return nil
			})

		mockTx.EXPECT().Commit(ctx).Return(nil)
		mockTx.EXPECT().Rollback(ctx).Return(nil).AnyTimes()

		// Cache invalidation expectation
		mockCache.EXPECT().
			DeletePattern(gomock.Any(), cache.KeyPatternPlanListAll).
			Return(nil)

		handler := NewDeactivatePlanHandler(mockRepo, mockEventPub, mockTxStarter, mockCache, testLogger)
		result, err := handler.Handle(ctx, baseCmd)

		require.NoError(t, err)
		assert.False(t, result.IsActive)
	})

	t.Run("successful deactivation – cache invalidation fails, but operation succeeds", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		plan := createValidPlan()

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockRepo.EXPECT().
			GetByID(ctx, baseCmd.ID).
			Return(plan, nil)

		mockRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			Return(plan, nil)

		mockEventPub.EXPECT().
			PublishPlanEvents(ctx, mockTx, gomock.Any()).
			Return(nil)

		mockTx.EXPECT().Commit(ctx).Return(nil)
		mockTx.EXPECT().Rollback(ctx).Return(nil).AnyTimes()

		// Cache invalidation fails
		mockCache.EXPECT().
			DeletePattern(gomock.Any(), cache.KeyPatternPlanListAll).
			Return(errors.New("cache error"))

		handler := NewDeactivatePlanHandler(mockRepo, mockEventPub, mockTxStarter, mockCache, testLogger)
		result, err := handler.Handle(ctx, baseCmd)

		require.NoError(t, err)
		assert.False(t, result.IsActive)
	})

	t.Run("plan not found", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockRepo.EXPECT().
			GetByID(ctx, baseCmd.ID).
			Return(nil, domain.ErrPlanNotFound)

		mockTx.EXPECT().Rollback(ctx).Return(nil)

		handler := NewDeactivatePlanHandler(mockRepo, mockEventPub, mockTxStarter, mockCache, testLogger)
		_, err := handler.Handle(ctx, baseCmd)
		require.ErrorIs(t, err, domain.ErrPlanNotFound)
	})

	t.Run("plan already deactivated", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		plan := createValidPlan()
		plan.IsActive = false // already inactive

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockRepo.EXPECT().
			GetByID(ctx, baseCmd.ID).
			Return(plan, nil)

		mockTx.EXPECT().Rollback(ctx).Return(nil)

		handler := NewDeactivatePlanHandler(mockRepo, mockEventPub, mockTxStarter, mockCache, testLogger)
		_, err := handler.Handle(ctx, baseCmd)
		require.ErrorIs(t, err, domain.ErrPlanAlreadyDeactivated)
	})

	t.Run("BeginTx error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(nil, errors.New("connection failed"))

		handler := NewDeactivatePlanHandler(mockRepo, mockEventPub, mockTxStarter, mockCache, testLogger)
		_, err := handler.Handle(ctx, baseCmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to begin tx")
	})

	t.Run("Save error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		plan := createValidPlan()

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockRepo.EXPECT().
			GetByID(ctx, baseCmd.ID).
			Return(plan, nil)

		mockRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			Return(nil, errors.New("db error"))

		mockTx.EXPECT().Rollback(ctx).Return(nil)

		handler := NewDeactivatePlanHandler(mockRepo, mockEventPub, mockTxStarter, mockCache, testLogger)
		_, err := handler.Handle(ctx, baseCmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "db error")
	})

	t.Run("PublishPlanEvents error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		plan := createValidPlan()

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockRepo.EXPECT().
			GetByID(ctx, baseCmd.ID).
			Return(plan, nil)

		mockRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			Return(plan, nil)

		mockEventPub.EXPECT().
			PublishPlanEvents(ctx, mockTx, gomock.Any()).
			Return(errors.New("outbox save failed"))

		mockTx.EXPECT().Rollback(ctx).Return(nil)

		handler := NewDeactivatePlanHandler(mockRepo, mockEventPub, mockTxStarter, mockCache, testLogger)
		_, err := handler.Handle(ctx, baseCmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "outbox save failed")
	})

	t.Run("Commit error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		plan := createValidPlan()

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockRepo.EXPECT().
			GetByID(ctx, baseCmd.ID).
			Return(plan, nil)

		mockRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			Return(plan, nil)

		mockEventPub.EXPECT().
			PublishPlanEvents(ctx, mockTx, gomock.Any()).
			Return(nil)

		mockTx.EXPECT().Commit(ctx).Return(errors.New("commit failed"))
		mockTx.EXPECT().Rollback(ctx).Return(nil)

		handler := NewDeactivatePlanHandler(mockRepo, mockEventPub, mockTxStarter, mockCache, testLogger)
		_, err := handler.Handle(ctx, baseCmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "commit failed")
	})
}
