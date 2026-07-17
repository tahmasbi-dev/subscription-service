// internal/plan/application/restore_plan_test.go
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

	"subscription-service/internal/plan/application/mocks"
	"subscription-service/internal/plan/domain"
)

func TestRestorePlanHandler_Handle(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))

	ctx := context.Background()

	// Base command
	cmd := RestorePlanCommand{
		ID:        1,
		UpdatedBy: "admin-456",
	}

	// Helper: create a valid plan for mocking.
	createValidPlan := func(id int64, title string) *domain.Plan {
		money, _ := domain.NewMoney(1000, "IRR")
		discount, _ := domain.NewDiscountPercent(5)
		plan, _ := domain.NewPlan(title, domain.PlanTypeMonthly, money, []string{"customer"}, discount, true, "", "admin-123")
		plan.SetID(id)
		return plan
	}

	t.Run("successful restore", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		// 1. BeginTx
		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		// 2. repo.Restore
		mockRepo.EXPECT().
			Restore(ctx, cmd.ID).
			Return(nil)

		// 3. repo.GetByID – return an inactive plan (simulating it was restored in DB but domain object is stale)
		plan := createValidPlan(cmd.ID, "Restored Plan")
		plan.IsActive = false
		now := time.Now()
		plan.DeletedAt = &now
		plan.DeletedBy = "deleter"
		mockRepo.EXPECT().
			GetByID(ctx, cmd.ID).
			Return(plan, nil)

		// 4. repo.Save – verify that domain.Restore was called (plan becomes active, deleted_at nil)
		mockRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			DoAndReturn(func(_ context.Context, _ pgx.Tx, p *domain.Plan) (*domain.Plan, error) {
				assert.True(t, p.IsActive)
				assert.Nil(t, p.DeletedAt)
				assert.Empty(t, p.DeletedBy)
				assert.Equal(t, cmd.UpdatedBy, p.UpdatedBy)
				return p, nil
			})

		// 5. Publish – expect a plan.restored event
		mockEventPub.EXPECT().
			PublishPlanEvents(ctx, mockTx, gomock.Any()).
			DoAndReturn(func(_ context.Context, _ pgx.Tx, events ...domain.DomainEvent) error {
				require.Len(t, events, 1)
				assert.Equal(t, "plan.restored", events[0].EventType())
				return nil
			})

		// 6. Commit
		mockTx.EXPECT().Commit(ctx).Return(nil)
		mockTx.EXPECT().Rollback(ctx).Return(nil).AnyTimes()

		handler := NewRestorePlanHandler(mockRepo, mockEventPub, mockTxStarter, testLogger)
		result, err := handler.Handle(ctx, cmd)
		require.NoError(t, err)
		assert.Equal(t, plan.ID, result.ID)
		assert.True(t, result.IsActive)
		assert.Nil(t, result.DeletedAt)
	})

	t.Run("BeginTx error", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(nil, errors.New("connection failed"))

		handler := NewRestorePlanHandler(mockRepo, mockEventPub, mockTxStarter, testLogger)
		_, err := handler.Handle(ctx, cmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to begin tx")
	})

	t.Run("repo.Restore returns error (plan not found)", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockRepo.EXPECT().
			Restore(ctx, cmd.ID).
			Return(domain.ErrPlanNotFound)

		mockTx.EXPECT().Rollback(ctx).Return(nil)

		handler := NewRestorePlanHandler(mockRepo, mockEventPub, mockTxStarter, testLogger)
		_, err := handler.Handle(ctx, cmd)
		require.ErrorIs(t, err, domain.ErrPlanNotFound)
	})

	t.Run("repo.GetByID error after restore", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockRepo.EXPECT().
			Restore(ctx, cmd.ID).
			Return(nil)

		mockRepo.EXPECT().
			GetByID(ctx, cmd.ID).
			Return(nil, errors.New("db error"))

		mockTx.EXPECT().Rollback(ctx).Return(nil)

		handler := NewRestorePlanHandler(mockRepo, mockEventPub, mockTxStarter, testLogger)
		_, err := handler.Handle(ctx, cmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "db error")
	})

	t.Run("domain.Restore returns error (plan already active)", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockRepo.EXPECT().
			Restore(ctx, cmd.ID).
			Return(nil)

		// Return a plan that is already active – domain.Restore should fail
		plan := createValidPlan(cmd.ID, "Active Plan")
		plan.IsActive = true
		plan.DeletedAt = nil
		mockRepo.EXPECT().
			GetByID(ctx, cmd.ID).
			Return(plan, nil)

		mockTx.EXPECT().Rollback(ctx).Return(nil)

		handler := NewRestorePlanHandler(mockRepo, mockEventPub, mockTxStarter, testLogger)
		_, err := handler.Handle(ctx, cmd)
		require.ErrorIs(t, err, domain.ErrPlanIsActive)
	})

	t.Run("repo.Save error", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockRepo.EXPECT().
			Restore(ctx, cmd.ID).
			Return(nil)

		plan := createValidPlan(cmd.ID, "Restored Plan")
		plan.IsActive = false
		now := time.Now()
		plan.DeletedAt = &now
		mockRepo.EXPECT().
			GetByID(ctx, cmd.ID).
			Return(plan, nil)

		mockRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			Return(nil, errors.New("save failed"))

		mockTx.EXPECT().Rollback(ctx).Return(nil)

		handler := NewRestorePlanHandler(mockRepo, mockEventPub, mockTxStarter, testLogger)
		_, err := handler.Handle(ctx, cmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "save failed")
	})

	t.Run("PublishPlanEvents error", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockRepo.EXPECT().
			Restore(ctx, cmd.ID).
			Return(nil)

		plan := createValidPlan(cmd.ID, "Restored Plan")
		plan.IsActive = false
		now := time.Now()
		plan.DeletedAt = &now
		mockRepo.EXPECT().
			GetByID(ctx, cmd.ID).
			Return(plan, nil)

		mockRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			Return(plan, nil)

		mockEventPub.EXPECT().
			PublishPlanEvents(ctx, mockTx, gomock.Any()).
			Return(errors.New("publish failed"))

		mockTx.EXPECT().Rollback(ctx).Return(nil)

		handler := NewRestorePlanHandler(mockRepo, mockEventPub, mockTxStarter, testLogger)
		_, err := handler.Handle(ctx, cmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "publish failed")
	})

	t.Run("Commit error", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockRepo.EXPECT().
			Restore(ctx, cmd.ID).
			Return(nil)

		plan := createValidPlan(cmd.ID, "Restored Plan")
		plan.IsActive = false
		now := time.Now()
		plan.DeletedAt = &now
		mockRepo.EXPECT().
			GetByID(ctx, cmd.ID).
			Return(plan, nil)

		mockRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			Return(plan, nil)

		mockEventPub.EXPECT().
			PublishPlanEvents(ctx, mockTx, gomock.Any()).
			Return(nil)

		mockTx.EXPECT().Commit(ctx).Return(errors.New("commit failed"))
		mockTx.EXPECT().Rollback(ctx).Return(nil)

		handler := NewRestorePlanHandler(mockRepo, mockEventPub, mockTxStarter, testLogger)
		_, err := handler.Handle(ctx, cmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "commit failed")
	})
}
