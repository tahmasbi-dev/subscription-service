package queries

//go:generate go run go.uber.org/mock/mockgen@latest -source=interfaces.go -destination=mocks/mock_plan_reader.go -package=mocks PlanReader
//go:generate go run go.uber.org/mock/mockgen@latest -destination=mocks/mock_pgx_tx.go -package=mocks github.com/jackc/pgx/v5 Tx
//go:generate go run go.uber.org/mock/mockgen@latest -source=../domain/repository.go -destination=mocks/mock_repository.go -package=mocks

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"subscription-service/internal/subscription/application"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"subscription-service/internal/subscription/application/mocks"
	"subscription-service/internal/subscription/infrastructure"
)

func TestListPlansHandler_Handle(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx := context.Background()

	// Sample PlanView instances for assertions.
	planViews := []*infrastructure.PlanView{
		{
			ID:               1,
			Title:            "Basic Plan",
			Type:             "monthly",
			PriceAmount:      1000,
			Currency:         "IRR",
			AllowedRoles:     []string{"customer"},
			RenewalDiscount:  10,
			AutoRenewDefault: true,
			Description:      "Basic monthly plan",
		},
		{
			ID:               2,
			Title:            "Pro Plan",
			Type:             "yearly",
			PriceAmount:      12000,
			Currency:         "IRR",
			AllowedRoles:     []string{"seller"},
			RenewalDiscount:  15,
			AutoRenewDefault: false,
			Description:      "Pro yearly plan",
		},
	}

	// Convert to expected responses using ToPlanResponse.
	expectedResponses := make([]*application.PlanListItemResponse, len(planViews))
	for i, pv := range planViews {
		expectedResponses[i] = application.ToPlanResponse(pv)
	}

	t.Run("returns nil, nil when no roles provided", func(t *testing.T) {
		mockReader := mocks.NewMockPlanReader(ctrl)
		handler := NewListPlansHandler(mockReader, testLogger)

		cmd := ListPlansQuery{Role: []string{}}
		plans, err := handler.Handle(ctx, cmd)

		assert.NoError(t, err)
		assert.Nil(t, plans)
		// Ensure ListByRoles is not called
	})

	t.Run("returns plans when roles are provided and reader succeeds", func(t *testing.T) {
		mockReader := mocks.NewMockPlanReader(ctrl)
		handler := NewListPlansHandler(mockReader, testLogger)

		roles := []string{"customer", "seller"}
		cmd := ListPlansQuery{Role: roles}

		mockReader.EXPECT().
			ListByRoles(ctx, roles).
			Return(planViews, nil)

		plans, err := handler.Handle(ctx, cmd)

		require.NoError(t, err)
		// Compare the response with expected responses.
		assert.Equal(t, expectedResponses, plans)
	})

	t.Run("returns error when reader fails", func(t *testing.T) {
		mockReader := mocks.NewMockPlanReader(ctrl)
		handler := NewListPlansHandler(mockReader, testLogger)

		roles := []string{"customer"}
		cmd := ListPlansQuery{Role: roles}

		expectedErr := errors.New("database connection failed")
		mockReader.EXPECT().
			ListByRoles(ctx, roles).
			Return(nil, expectedErr)

		plans, err := handler.Handle(ctx, cmd)

		assert.ErrorIs(t, err, expectedErr)
		assert.Nil(t, plans)
	})

	t.Run("reader returns empty slice (no plans for roles)", func(t *testing.T) {
		mockReader := mocks.NewMockPlanReader(ctrl)
		handler := NewListPlansHandler(mockReader, testLogger)

		roles := []string{"admin"} // no plans for admin
		cmd := ListPlansQuery{Role: roles}

		mockReader.EXPECT().
			ListByRoles(ctx, roles).
			Return([]*infrastructure.PlanView{}, nil)

		plans, err := handler.Handle(ctx, cmd)

		assert.NoError(t, err)
		// Expect an empty slice, not nil.
		assert.Empty(t, plans)
	})
}
