package queries

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"subscription-service/internal/plan/application"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"subscription-service/internal/plan/application/mocks"
	"subscription-service/internal/plan/domain"
)

func TestListPlansHandler_Handle(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))

	ctx := context.Background()

	// Helper: create a domain plan with realistic data.
	createDomainPlan := func(id int64, title string) *domain.Plan {
		money, _ := domain.NewMoney(10000, "IRR")
		discount, _ := domain.NewDiscountPercent(10)
		plan, _ := domain.NewPlan(
			title,
			domain.PlanTypeMonthly,
			money,
			[]string{"customer"},
			discount,
			true,
			"test description",
			"admin-123",
		)
		plan.SetID(id)
		return plan
	}

	// Helper: convert domain plans to expected responses.
	toExpectedResponse := func(p *domain.Plan) *application.PlanResponse {
		return application.ToPlanResponse(p)
	}

	t.Run("returns all plans when no role provided", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewListPlansHandler(mockRepo, testLogger)

		domainPlans := []*domain.Plan{
			createDomainPlan(1, "Plan A"),
			createDomainPlan(2, "Plan B"),
		}
		expectedResponses := make([]*application.PlanResponse, len(domainPlans))
		for i, p := range domainPlans {
			expectedResponses[i] = toExpectedResponse(p)
		}

		cmd := ListPlansQuery{Role: nil}
		mockRepo.EXPECT().
			ListAll(ctx).
			Return(domainPlans, nil)

		result, err := handler.Handle(ctx, cmd)
		require.NoError(t, err)
		assert.Len(t, result, len(expectedResponses))
		for i, got := range result {
			assert.Equal(t, expectedResponses[i].ID, got.ID)
			assert.Equal(t, expectedResponses[i].Title, got.Title)
			assert.Equal(t, expectedResponses[i].Type, got.Type)
			assert.Equal(t, expectedResponses[i].PriceAmount, got.PriceAmount)
			// ... check other fields if needed
		}
	})

	t.Run("returns filtered plans when role provided", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewListPlansHandler(mockRepo, testLogger)

		domainPlans := []*domain.Plan{
			createDomainPlan(1, "Plan A"),
			createDomainPlan(2, "Plan B"),
		}
		expectedResponses := make([]*application.PlanResponse, len(domainPlans))
		for i, p := range domainPlans {
			expectedResponses[i] = toExpectedResponse(p)
		}

		role := []string{"customer"}
		cmd := ListPlansQuery{Role: role}
		mockRepo.EXPECT().
			ListByRoles(ctx, role).
			Return(domainPlans, nil)

		result, err := handler.Handle(ctx, cmd)
		require.NoError(t, err)
		assert.Len(t, result, len(expectedResponses))
		for i, got := range result {
			assert.Equal(t, expectedResponses[i].ID, got.ID)
			assert.Equal(t, expectedResponses[i].Title, got.Title)
		}
	})

	t.Run("returns error when ListAll fails", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewListPlansHandler(mockRepo, testLogger)

		cmd := ListPlansQuery{Role: nil}
		mockRepo.EXPECT().
			ListAll(ctx).
			Return(nil, errors.New("db error"))

		result, err := handler.Handle(ctx, cmd)
		require.Error(t, err)
		assert.Nil(t, result)
		assert.Contains(t, err.Error(), "db error")
	})

	t.Run("returns error when ListByRoles fails", func(t *testing.T) {
		mockRepo := mocks.NewMockRepository(ctrl)
		handler := NewListPlansHandler(mockRepo, testLogger)

		role := []string{"customer"}
		cmd := ListPlansQuery{Role: role}
		mockRepo.EXPECT().
			ListByRoles(ctx, role).
			Return(nil, errors.New("permission denied"))

		result, err := handler.Handle(ctx, cmd)
		require.Error(t, err)
		assert.Nil(t, result)
		assert.Contains(t, err.Error(), "permission denied")
	})
}
