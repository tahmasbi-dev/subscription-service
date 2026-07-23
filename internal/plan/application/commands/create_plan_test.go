package commands

//go:generate go run go.uber.org/mock/mockgen@latest -source=../domain/repository.go -destination=mocks/mock_repository.go -package=mocks
//go:generate go run go.uber.org/mock/mockgen@latest -source=interfaces.go -destination=mocks/mock_event_publisher.go -package=mocks
//go:generate go run go.uber.org/mock/mockgen@latest -destination=mocks/mock_pgx_tx.go -package=mocks github.com/jackc/pgx/v5 Tx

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

func TestCreatePlanHandler_Handle(t *testing.T) {
	testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx := context.Background()
	baseCmd := CreatePlanCommand{
		Title:            "Premium Plan",
		Type:             "yearly",
		PriceAmount:      10000,
		PriceCurrency:    "IRR",
		AllowedRoles:     []string{"customer", "seller_real"},
		RenewalDiscount:  10,
		AutoRenewDefault: true,
		Description:      "Best plan with full access",
		CreatedBy:        "admin-123",
	}

	// Helper to create a valid plan for mocking.
	createValidPlan := func(t *testing.T, cmd CreatePlanCommand) *domain.Plan {
		money, err := domain.NewMoney(cmd.PriceAmount, "IRR")
		require.NoError(t, err)
		discount, err := domain.NewDiscountPercent(cmd.RenewalDiscount)
		require.NoError(t, err)
		plan, err := domain.NewPlan(
			cmd.Title,
			domain.PlanTypeYearly,
			money,
			cmd.AllowedRoles,
			discount,
			cmd.AutoRenewDefault,
			cmd.Description,
			cmd.CreatedBy,
		)
		require.NoError(t, err)
		plan.SetID(1)
		return plan
	}

	t.Run("successful creation – invalidates plan cache", func(t *testing.T) {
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

		plan := createValidPlan(t, baseCmd)

		mockRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			Return(plan, nil)

		mockEventPub.EXPECT().
			PublishPlanEvents(ctx, mockTx, gomock.Any()).
			Return(nil)

		mockTx.EXPECT().Commit(ctx).Return(nil)
		mockTx.EXPECT().Rollback(ctx).Return(nil).AnyTimes()

		// Cache invalidation expectation
		mockCache.EXPECT().
			DeletePattern(gomock.Any(), cache.KeyPatternPlanListAll).
			Return(nil)

		handler := NewCreatePlanHandler(mockRepo, mockEventPub, mockTxStarter, mockCache, testLogger)
		result, err := handler.Handle(ctx, baseCmd)

		require.NoError(t, err)
		assert.NotNil(t, result)
		assert.Equal(t, plan.ID, result.ID)
		assert.Equal(t, plan.Title, result.Title)
	})

	t.Run("successful creation – cache invalidation fails, but operation succeeds", func(t *testing.T) {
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

		plan := createValidPlan(t, baseCmd)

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

		handler := NewCreatePlanHandler(mockRepo, mockEventPub, mockTxStarter, mockCache, testLogger)
		result, err := handler.Handle(ctx, baseCmd)

		require.NoError(t, err)
		assert.NotNil(t, result)
	})

	// Error paths: domain validation failures (no cache calls)
	t.Run("validation error: empty title", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		invalidCmd := baseCmd
		invalidCmd.Title = ""

		handler := NewCreatePlanHandler(
			mocks.NewMockRepository(ctrl),
			mocks.NewMockEventPublisher(ctrl),
			mocks.NewMockTransactionStarter(ctrl),
			mockCache,
			testLogger,
		)
		_, err := handler.Handle(ctx, invalidCmd)
		require.ErrorIs(t, err, domain.ErrPlanTitleEmpty)
	})

	t.Run("validation error: invalid plan type", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		invalidCmd := baseCmd
		invalidCmd.Type = "quarterly"

		handler := NewCreatePlanHandler(
			mocks.NewMockRepository(ctrl),
			mocks.NewMockEventPublisher(ctrl),
			mocks.NewMockTransactionStarter(ctrl),
			mockCache,
			testLogger,
		)
		_, err := handler.Handle(ctx, invalidCmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid plan type")
	})

	t.Run("validation error: invalid price (zero)", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		invalidCmd := baseCmd
		invalidCmd.PriceAmount = 0

		handler := NewCreatePlanHandler(
			mocks.NewMockRepository(ctrl),
			mocks.NewMockEventPublisher(ctrl),
			mocks.NewMockTransactionStarter(ctrl),
			mockCache,
			testLogger,
		)
		_, err := handler.Handle(ctx, invalidCmd)
		require.ErrorIs(t, err, domain.ErrInvalidPrice)
	})

	t.Run("validation error: invalid discount (out of range)", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		invalidCmd := baseCmd
		invalidCmd.RenewalDiscount = 150

		handler := NewCreatePlanHandler(
			mocks.NewMockRepository(ctrl),
			mocks.NewMockEventPublisher(ctrl),
			mocks.NewMockTransactionStarter(ctrl),
			mockCache,
			testLogger,
		)
		_, err := handler.Handle(ctx, invalidCmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "discount percent must be between 0 and 100")
	})

	t.Run("validation error: empty allowed roles", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockCache := cacheMocks.NewMockCache(ctrl)
		invalidCmd := baseCmd
		invalidCmd.AllowedRoles = []string{}

		handler := NewCreatePlanHandler(
			mocks.NewMockRepository(ctrl),
			mocks.NewMockEventPublisher(ctrl),
			mocks.NewMockTransactionStarter(ctrl),
			mockCache,
			testLogger,
		)
		_, err := handler.Handle(ctx, invalidCmd)
		require.ErrorIs(t, err, domain.ErrNoRoleSelected)
	})

	// Error path: BeginTx fails (no cache calls)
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

		handler := NewCreatePlanHandler(mockRepo, mockEventPub, mockTxStarter, mockCache, testLogger)
		_, err := handler.Handle(ctx, baseCmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to begin tx")
	})

	// Error path: repo.Save error (no cache calls)
	t.Run("repo Save error", func(t *testing.T) {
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
			Save(ctx, mockTx, gomock.Any()).
			Return(nil, errors.New("duplicate key violation"))

		mockTx.EXPECT().Rollback(ctx).Return(nil)

		handler := NewCreatePlanHandler(mockRepo, mockEventPub, mockTxStarter, mockCache, testLogger)
		_, err := handler.Handle(ctx, baseCmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "duplicate key violation")
	})

	// Error path: event publish fails (no cache calls)
	t.Run("event publish error", func(t *testing.T) {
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

		plan := createValidPlan(t, baseCmd)

		mockRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			Return(plan, nil)

		mockEventPub.EXPECT().
			PublishPlanEvents(ctx, mockTx, gomock.Any()).
			Return(errors.New("outbox save failed"))

		mockTx.EXPECT().Rollback(ctx).Return(nil)

		handler := NewCreatePlanHandler(mockRepo, mockEventPub, mockTxStarter, mockCache, testLogger)
		_, err := handler.Handle(ctx, baseCmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "outbox save failed")
	})

	// Error path: commit fails (no cache calls)
	t.Run("commit error", func(t *testing.T) {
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

		plan := createValidPlan(t, baseCmd)

		mockRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			Return(plan, nil)

		mockEventPub.EXPECT().
			PublishPlanEvents(ctx, mockTx, gomock.Any()).
			Return(nil)

		mockTx.EXPECT().Commit(ctx).Return(errors.New("commit failed"))
		mockTx.EXPECT().Rollback(ctx).Return(nil)

		handler := NewCreatePlanHandler(mockRepo, mockEventPub, mockTxStarter, mockCache, testLogger)
		_, err := handler.Handle(ctx, baseCmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "commit failed")
	})
}
