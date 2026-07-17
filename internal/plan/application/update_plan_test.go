// internal/plan/application/update_plan_test.go
package application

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

	"subscription-service/internal/plan/application/mocks"
	"subscription-service/internal/plan/domain"
)

func TestUpdatePlanHandler_Handle(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))

	ctx := context.Background()

	// Base command with valid data
	baseCmd := UpdatePlanCommand{
		ID:               1,
		Title:            "Updated Plan",
		Type:             "yearly",
		PriceAmount:      20000,
		PriceCurrency:    "IRR",
		AllowedRoles:     []string{"customer", "seller_real"},
		RenewalDiscount:  15,
		AutoRenewDefault: false,
		Description:      "Updated description",
		UpdatedBy:        "admin-456",
	}

	// Helper to create a valid existing plan (used for mocking GetByID)
	createExistingPlan := func(t *testing.T) *domain.Plan {
		money, err := domain.NewMoney(10000, "IRR")
		require.NoError(t, err)
		discount, err := domain.NewDiscountPercent(10)
		require.NoError(t, err)
		plan, err := domain.NewPlan(
			"Old Title",
			domain.PlanTypeMonthly,
			money,
			[]string{"customer"},
			discount,
			true,
			"old description",
			"admin-123",
		)
		require.NoError(t, err)
		plan.SetID(1)
		return plan
	}

	t.Run("successful update", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		existingPlan := createExistingPlan(t)

		// Expectations
		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockRepo.EXPECT().
			GetByID(ctx, baseCmd.ID).
			Return(existingPlan, nil)

		mockRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			DoAndReturn(func(_ context.Context, _ pgx.Tx, plan *domain.Plan) (*domain.Plan, error) {
				// Verify that the plan was updated
				assert.Equal(t, baseCmd.Title, plan.Title)
				assert.Equal(t, domain.PlanTypeYearly, plan.Type)
				assert.Equal(t, baseCmd.PriceAmount, plan.Price.Amount())
				assert.Equal(t, baseCmd.AllowedRoles, plan.AllowedRoles)
				assert.Equal(t, domain.DiscountPercent(baseCmd.RenewalDiscount), plan.RenewalDiscount)
				assert.Equal(t, baseCmd.AutoRenewDefault, plan.AutoRenewDefault)
				assert.Equal(t, baseCmd.Description, plan.Description)
				assert.Equal(t, baseCmd.UpdatedBy, plan.UpdatedBy)
				return plan, nil
			})

		mockEventPub.EXPECT().
			PublishPlanEvents(ctx, mockTx, gomock.Any()).
			DoAndReturn(func(_ context.Context, _ pgx.Tx, events ...domain.DomainEvent) error {
				// Verify that a PlanUpdated event was published
				assert.Len(t, events, 1)
				assert.Equal(t, "plan.updated", events[0].EventType())
				return nil
			})

		mockTx.EXPECT().Commit(ctx).Return(nil)
		mockTx.EXPECT().Rollback(ctx).Return(nil).AnyTimes()

		handler := NewUpdatePlanHandler(mockRepo, mockEventPub, mockTxStarter, testLogger)
		result, err := handler.Handle(ctx, baseCmd)

		require.NoError(t, err)
		assert.Equal(t, baseCmd.Title, result.Title)
		assert.Equal(t, baseCmd.PriceAmount, result.Price.Amount())
	})

	t.Run("validation error: empty title", func(t *testing.T) {
		invalidCmd := baseCmd
		invalidCmd.Title = ""

		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		existingPlan := createExistingPlan(t)
		mockRepo.EXPECT().
			GetByID(ctx, invalidCmd.ID).
			Return(existingPlan, nil)

		mockTx.EXPECT().Rollback(ctx).Return(nil)

		handler := NewUpdatePlanHandler(mockRepo, mockEventPub, mockTxStarter, testLogger)
		_, err := handler.Handle(ctx, invalidCmd)
		require.ErrorIs(t, err, domain.ErrPlanTitleEmpty)
	})

	t.Run("validation error: invalid plan type", func(t *testing.T) {
		invalidCmd := baseCmd
		invalidCmd.Type = "quarterly"

		// No GetByID needed because validation happens before fetching the plan.
		// Actually in our handler, we parse before BeginTx? Wait: in our code we parse before BeginTx.
		// Let's check: first we parse, then we start tx, then get by ID.
		// So for parse errors, we don't need any mocks.
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)

		handler := NewUpdatePlanHandler(mockRepo, mockEventPub, mockTxStarter, testLogger)
		_, err := handler.Handle(ctx, invalidCmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid plan type")
	})

	t.Run("validation error: invalid price (zero)", func(t *testing.T) {
		invalidCmd := baseCmd
		invalidCmd.PriceAmount = 0

		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)

		handler := NewUpdatePlanHandler(mockRepo, mockEventPub, mockTxStarter, testLogger)
		_, err := handler.Handle(ctx, invalidCmd)
		require.ErrorIs(t, err, domain.ErrInvalidPrice)
	})

	t.Run("validation error: invalid discount", func(t *testing.T) {
		invalidCmd := baseCmd
		invalidCmd.RenewalDiscount = 150

		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)

		handler := NewUpdatePlanHandler(mockRepo, mockEventPub, mockTxStarter, testLogger)
		_, err := handler.Handle(ctx, invalidCmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "discount percent must be between 0 and 100")
	})

	t.Run("validation error: empty allowed roles", func(t *testing.T) {
		invalidCmd := baseCmd
		invalidCmd.AllowedRoles = []string{}

		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		existingPlan := createExistingPlan(t)
		mockRepo.EXPECT().
			GetByID(ctx, invalidCmd.ID).
			Return(existingPlan, nil)

		// Expect rollback because Update will fail
		mockTx.EXPECT().Rollback(ctx).Return(nil)

		handler := NewUpdatePlanHandler(mockRepo, mockEventPub, mockTxStarter, testLogger)
		_, err := handler.Handle(ctx, invalidCmd)
		require.ErrorIs(t, err, domain.ErrNoRoleSelected)
	})

	t.Run("BeginTx error", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(nil, errors.New("connection failed"))

		handler := NewUpdatePlanHandler(mockRepo, mockEventPub, mockTxStarter, testLogger)
		_, err := handler.Handle(ctx, baseCmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to begin tx")
	})

	t.Run("GetByID error: plan not found", func(t *testing.T) {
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

		handler := NewUpdatePlanHandler(mockRepo, mockEventPub, mockTxStarter, testLogger)
		_, err := handler.Handle(ctx, baseCmd)
		require.ErrorIs(t, err, domain.ErrPlanNotFound)
	})

	t.Run("GetByID error: database error", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		mockRepo.EXPECT().
			GetByID(ctx, baseCmd.ID).
			Return(nil, errors.New("db error"))

		mockTx.EXPECT().Rollback(ctx).Return(nil)

		handler := NewUpdatePlanHandler(mockRepo, mockEventPub, mockTxStarter, testLogger)
		_, err := handler.Handle(ctx, baseCmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "db error")
	})

	t.Run("Plan.Update fails because plan is inactive", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		// Create an inactive plan
		inactivePlan := createExistingPlan(t)
		inactivePlan.IsActive = false
		mockRepo.EXPECT().
			GetByID(ctx, baseCmd.ID).
			Return(inactivePlan, nil)

		mockTx.EXPECT().Rollback(ctx).Return(nil)

		handler := NewUpdatePlanHandler(mockRepo, mockEventPub, mockTxStarter, testLogger)
		_, err := handler.Handle(ctx, baseCmd)
		require.ErrorIs(t, err, domain.ErrPlanNotActivated)
	})

	t.Run("Save error (e.g., duplicate title)", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		existingPlan := createExistingPlan(t)
		mockRepo.EXPECT().
			GetByID(ctx, baseCmd.ID).
			Return(existingPlan, nil)

		mockRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			Return(nil, errors.New("duplicate key violation"))

		mockTx.EXPECT().Rollback(ctx).Return(nil)

		handler := NewUpdatePlanHandler(mockRepo, mockEventPub, mockTxStarter, testLogger)
		_, err := handler.Handle(ctx, baseCmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "duplicate key violation")
	})

	t.Run("PublishPlanEvents error", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		existingPlan := createExistingPlan(t)
		mockRepo.EXPECT().
			GetByID(ctx, baseCmd.ID).
			Return(existingPlan, nil)

		mockRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			Return(existingPlan, nil)

		mockEventPub.EXPECT().
			PublishPlanEvents(ctx, mockTx, gomock.Any()).
			Return(errors.New("outbox save failed"))

		mockTx.EXPECT().Rollback(ctx).Return(nil)

		handler := NewUpdatePlanHandler(mockRepo, mockEventPub, mockTxStarter, testLogger)
		_, err := handler.Handle(ctx, baseCmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "outbox save failed")
	})

	t.Run("Commit error", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		mockEventPub := mocks.NewMockEventPublisher(ctrl)
		mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
		mockTx := mocks.NewMockTx(ctrl)

		mockTxStarter.EXPECT().
			BeginTx(ctx, pgx.TxOptions{}).
			Return(mockTx, nil)

		existingPlan := createExistingPlan(t)
		mockRepo.EXPECT().
			GetByID(ctx, baseCmd.ID).
			Return(existingPlan, nil)

		mockRepo.EXPECT().
			Save(ctx, mockTx, gomock.Any()).
			Return(existingPlan, nil)

		mockEventPub.EXPECT().
			PublishPlanEvents(ctx, mockTx, gomock.Any()).
			Return(nil)

		mockTx.EXPECT().Commit(ctx).Return(errors.New("commit failed"))
		mockTx.EXPECT().Rollback(ctx).Return(nil)

		handler := NewUpdatePlanHandler(mockRepo, mockEventPub, mockTxStarter, testLogger)
		_, err := handler.Handle(ctx, baseCmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "commit failed")
	})
}
