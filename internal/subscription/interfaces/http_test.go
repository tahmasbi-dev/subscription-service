package interfaces

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"subscription-service/internal/subscription/application"
	"subscription-service/internal/subscription/application/mocks"
	"subscription-service/internal/subscription/domain"
	"subscription-service/internal/subscription/infrastructure"
)

// testSubscriptionApp holds the Fiber app and mocks for subscription HTTP tests.
type testSubscriptionApp struct {
	*fiber.App
	ctrl           *gomock.Controller
	mockRepo       *mocks.MockRepository
	mockEventPub   *mocks.MockEventPublisher
	mockTxStarter  *mocks.MockTransactionStarter
	mockTx         *mocks.MockTx
	mockPlanReader *mocks.MockPlanReader
	httpHandler    *HTTPHandler
}

// newTestSubscriptionAppForCreate creates a test app with the CreateSubscription route.
func newTestSubscriptionAppForCreate(t *testing.T, userID string) *testSubscriptionApp {
	ctrl := gomock.NewController(t)

	mockRepo := mocks.NewMockRepository(ctrl)
	mockEventPub := mocks.NewMockEventPublisher(ctrl)
	mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
	mockTx := mocks.NewMockTx(ctrl)
	mockPlanReader := mocks.NewMockPlanReader(ctrl)

	discardLogger := slog.New(slog.NewTextHandler(io.Discard, nil))

	// Build the admin create handler with mocks.
	adminCreateHandler := application.NewAdminCreateSubscriptionHandler(
		mockPlanReader,
		mockRepo,
		mockEventPub,
		mockTxStarter,
		discardLogger,
	)

	// Other handlers are nil.
	httpHandler := NewHTTPHandler(
		nil, // listPlansHandler
		adminCreateHandler,
		nil, // adminGetHandler
		nil, // adminListHandler
		nil, // adminUpdateHandler
		nil, // adminCancelHandler
		nil, // adminExtendHandler
	)

	app := fiber.New()

	// Middleware to inject user_id into locals.
	app.Use(func(c fiber.Ctx) error {
		c.Locals("user_id", userID)
		return c.Next()
	})

	app.Post("/api/v1/admin/subscriptions", httpHandler.CreateSubscription)

	return &testSubscriptionApp{
		App:            app,
		ctrl:           ctrl,
		mockRepo:       mockRepo,
		mockEventPub:   mockEventPub,
		mockTxStarter:  mockTxStarter,
		mockTx:         mockTx,
		mockPlanReader: mockPlanReader,
		httpHandler:    httpHandler,
	}
}

// Helper: create a valid PlanView.
func validPlanView() *infrastructure.PlanView {
	return &infrastructure.PlanView{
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
}

func TestHTTPHandler_CreateSubscription(t *testing.T) {
	tests := []struct {
		name           string
		userID         string
		body           string
		setupMocks     func(*testSubscriptionApp)
		expectedStatus int
		expectedCode   string
		checkResponse  func(*testing.T, map[string]interface{})
	}{
		{
			name:   "success with defaults",
			userID: "admin-123",
			body: `{
				"user_id": "user-456",
				"plan_id": 1
			}`,
			setupMocks: func(app *testSubscriptionApp) {
				plan := validPlanView()
				app.mockPlanReader.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(plan, nil)

				app.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(app.mockTx, nil)

				app.mockRepo.EXPECT().
					Save(gomock.Any(), app.mockTx, gomock.Any()).
					DoAndReturn(func(_ context.Context, _ pgx.Tx, sub *domain.Subscription) (*domain.Subscription, error) {
						sub.SetID("uuid-123")
						return sub, nil
					})

				app.mockEventPub.EXPECT().
					PublishSubscriptionEvents(gomock.Any(), app.mockTx, gomock.Any()).
					Return(nil)

				app.mockTx.EXPECT().Commit(gomock.Any()).Return(nil)
				app.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil).AnyTimes()
			},
			expectedStatus: fiber.StatusCreated,
			expectedCode:   "",
			checkResponse: func(t *testing.T, resp map[string]interface{}) {
				data := resp["data"].(map[string]interface{})
				assert.Equal(t, "user-456", data["user_id"])
				assert.Equal(t, float64(1), data["plan_id"])
				assert.Equal(t, "active", data["status"])
				assert.Equal(t, float64(10000), data["payment_amount"])
				assert.Equal(t, float64(0), data["discount_applied"])
				assert.NotEmpty(t, data["id"])
			},
		},
		{
			name:   "success with explicit dates and payment",
			userID: "admin-123",
			body: `{
				"user_id": "user-789",
				"plan_id": 1,
				"payment_amount": 15000,
				"discount_applied": 10,
				"start_date": "2025-01-01T00:00:00Z",
				"end_date": "2025-12-31T23:59:59Z"
			}`,
			setupMocks: func(app *testSubscriptionApp) {
				plan := validPlanView()
				app.mockPlanReader.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(plan, nil)

				app.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(app.mockTx, nil)

				app.mockRepo.EXPECT().
					Save(gomock.Any(), app.mockTx, gomock.Any()).
					DoAndReturn(func(_ context.Context, _ pgx.Tx, sub *domain.Subscription) (*domain.Subscription, error) {
						// Check that dates and payment are set.
						assert.Equal(t, int64(15000), sub.PaymentAmount)
						assert.Equal(t, 10, sub.DiscountApplied)
						sub.SetID("uuid-456")
						return sub, nil
					})

				app.mockEventPub.EXPECT().
					PublishSubscriptionEvents(gomock.Any(), app.mockTx, gomock.Any()).
					Return(nil)

				app.mockTx.EXPECT().Commit(gomock.Any()).Return(nil)
				app.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil).AnyTimes()
			},
			expectedStatus: fiber.StatusCreated,
			expectedCode:   "",
			checkResponse: func(t *testing.T, resp map[string]interface{}) {
				data := resp["data"].(map[string]interface{})
				assert.Equal(t, "user-789", data["user_id"])
				assert.Equal(t, float64(15000), data["payment_amount"])
				assert.Equal(t, float64(10), data["discount_applied"])
				assert.Equal(t, "2025-01-01T00:00:00Z", data["start_date"])
				assert.Equal(t, "2025-12-31T23:59:59Z", data["end_date"])
			},
		},
		{
			name:           "error – missing admin user_id",
			userID:         "",
			body:           `{"user_id":"user","plan_id":1}`,
			setupMocks:     func(app *testSubscriptionApp) {},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   "INVALID_USER_ID",
			checkResponse:  nil,
		},
		{
			name:           "error – invalid request body",
			userID:         "admin-123",
			body:           `{"user_id":"user","plan_id":1`, // malformed JSON
			setupMocks:     func(app *testSubscriptionApp) {},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   "INVALID_REQUEST_BODY",
			checkResponse:  nil,
		},
		{
			name:           "error – missing user_id in request",
			userID:         "admin-123",
			body:           `{"plan_id":1}`,
			setupMocks:     func(app *testSubscriptionApp) {},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   "INVALID_INPUT",
			checkResponse:  nil,
		},
		{
			name:           "error – invalid plan_id (zero)",
			userID:         "admin-123",
			body:           `{"user_id":"user","plan_id":0}`,
			setupMocks:     func(app *testSubscriptionApp) {},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   "INVALID_INPUT",
			checkResponse:  nil,
		},
		{
			name:           "error – invalid discount (negative)",
			userID:         "admin-123",
			body:           `{"user_id":"user","plan_id":1,"discount_applied":-5}`,
			setupMocks:     func(app *testSubscriptionApp) {},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   "INVALID_INPUT",
			checkResponse:  nil,
		},
		{
			name:           "error – invalid discount (>100)",
			userID:         "admin-123",
			body:           `{"user_id":"user","plan_id":1,"discount_applied":150}`,
			setupMocks:     func(app *testSubscriptionApp) {},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   "INVALID_INPUT",
			checkResponse:  nil,
		},
		{
			name:   "error – plan not found",
			userID: "admin-123",
			body:   `{"user_id":"user","plan_id":999}`,
			setupMocks: func(app *testSubscriptionApp) {
				app.mockPlanReader.EXPECT().
					GetByID(gomock.Any(), int64(999)).
					Return(nil, domain.ErrPlanNotFound)
			},
			expectedStatus: fiber.StatusNotFound,
			expectedCode:   "PLAN_NOT_FOUND",
			checkResponse:  nil,
		},
		{
			name:   "error – user already has active subscription",
			userID: "admin-123",
			body:   `{"user_id":"user-dup","plan_id":1}`,
			setupMocks: func(app *testSubscriptionApp) {
				plan := validPlanView()
				app.mockPlanReader.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(plan, nil)

				app.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(app.mockTx, nil)

				app.mockRepo.EXPECT().
					Save(gomock.Any(), app.mockTx, gomock.Any()).
					Return(nil, domain.ErrSubscriptionAlreadyActive)

				app.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil)
			},
			expectedStatus: fiber.StatusConflict,
			expectedCode:   "ACTIVE_SUBSCRIPTION_EXISTS",
			checkResponse:  nil,
		},
		{
			name:   "error – Save fails with generic error",
			userID: "admin-123",
			body:   `{"user_id":"user","plan_id":1}`,
			setupMocks: func(app *testSubscriptionApp) {
				plan := validPlanView()
				app.mockPlanReader.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(plan, nil)

				app.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(app.mockTx, nil)

				app.mockRepo.EXPECT().
					Save(gomock.Any(), app.mockTx, gomock.Any()).
					Return(nil, errors.New("db error"))

				app.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil)
			},
			expectedStatus: fiber.StatusInternalServerError,
			expectedCode:   "INTERNAL_SERVER_ERROR",
			checkResponse:  nil,
		},
		{
			name:   "error – PublishSubscriptionEvents fails",
			userID: "admin-123",
			body:   `{"user_id":"user","plan_id":1}`,
			setupMocks: func(app *testSubscriptionApp) {
				plan := validPlanView()
				app.mockPlanReader.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(plan, nil)

				app.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(app.mockTx, nil)

				app.mockRepo.EXPECT().
					Save(gomock.Any(), app.mockTx, gomock.Any()).
					DoAndReturn(func(_ context.Context, _ pgx.Tx, sub *domain.Subscription) (*domain.Subscription, error) {
						sub.SetID("uuid-123")
						return sub, nil
					})

				app.mockEventPub.EXPECT().
					PublishSubscriptionEvents(gomock.Any(), app.mockTx, gomock.Any()).
					Return(errors.New("outbox save failed"))

				app.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil)
			},
			expectedStatus: fiber.StatusInternalServerError,
			expectedCode:   "INTERNAL_SERVER_ERROR",
			checkResponse:  nil,
		},
		{
			name:   "error – Commit fails",
			userID: "admin-123",
			body:   `{"user_id":"user","plan_id":1}`,
			setupMocks: func(app *testSubscriptionApp) {
				plan := validPlanView()
				app.mockPlanReader.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(plan, nil)

				app.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(app.mockTx, nil)

				app.mockRepo.EXPECT().
					Save(gomock.Any(), app.mockTx, gomock.Any()).
					DoAndReturn(func(_ context.Context, _ pgx.Tx, sub *domain.Subscription) (*domain.Subscription, error) {
						sub.SetID("uuid-123")
						return sub, nil
					})

				app.mockEventPub.EXPECT().
					PublishSubscriptionEvents(gomock.Any(), app.mockTx, gomock.Any()).
					Return(nil)

				app.mockTx.EXPECT().Commit(gomock.Any()).Return(errors.New("commit failed"))
				app.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil)
			},
			expectedStatus: fiber.StatusInternalServerError,
			expectedCode:   "INTERNAL_SERVER_ERROR",
			checkResponse:  nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := newTestSubscriptionAppForCreate(t, tt.userID)
			defer app.ctrl.Finish()

			tt.setupMocks(app)

			req := httptest.NewRequest("POST", "/api/v1/admin/subscriptions", strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")

			resp, err := app.Test(req)
			require.NoError(t, err)
			defer resp.Body.Close()

			assert.Equal(t, tt.expectedStatus, resp.StatusCode)

			if tt.expectedCode != "" {
				var errResp map[string]interface{}
				err = json.NewDecoder(resp.Body).Decode(&errResp)
				require.NoError(t, err)
				assert.Equal(t, tt.expectedCode, errResp["code"])
			} else if tt.checkResponse != nil {
				var response map[string]interface{}
				err = json.NewDecoder(resp.Body).Decode(&response)
				require.NoError(t, err)
				tt.checkResponse(t, response)
			}
		})
	}
}

// newTestSubscriptionAppForGet creates a test app with the GetSubscription route.
func newTestSubscriptionAppForGet(t *testing.T, userID string) *testSubscriptionApp {
	ctrl := gomock.NewController(t)

	mockRepo := mocks.NewMockRepository(ctrl)
	mockPlanReader := mocks.NewMockPlanReader(ctrl)

	discardLogger := slog.New(slog.NewTextHandler(io.Discard, nil))

	adminGetHandler := application.NewAdminGetSubscriptionHandler(
		mockPlanReader,
		mockRepo,
		discardLogger,
	)

	httpHandler := NewHTTPHandler(
		nil, // listPlansHandler
		nil, // adminCreateHandler
		adminGetHandler,
		nil, // adminListHandler
		nil, // adminUpdateHandler
		nil, // adminCancelHandler
		nil, // adminExtendHandler
	)

	app := fiber.New()

	app.Use(func(c fiber.Ctx) error {
		c.Locals("user_id", userID)
		return c.Next()
	})

	app.Get("/api/v1/admin/subscriptions/:id", httpHandler.GetSubscription)

	return &testSubscriptionApp{
		App:            app,
		ctrl:           ctrl,
		mockRepo:       mockRepo,
		mockPlanReader: mockPlanReader,
		httpHandler:    httpHandler,
	}
}

func TestHTTPHandler_GetSubscription(t *testing.T) {
	tests := []struct {
		name           string
		userID         string
		subID          string
		setupMocks     func(*testSubscriptionApp)
		expectedStatus int
		expectedCode   string
		checkResponse  func(*testing.T, map[string]interface{})
	}{
		{
			name:   "success",
			userID: "admin-123",
			subID:  "550e8400-e29b-41d4-a716-446655440000",
			setupMocks: func(app *testSubscriptionApp) {
				sub, _ := domain.NewSubscription("user-456", 1, true)
				sub.SetID("550e8400-e29b-41d4-a716-446655440000")
				sub.Status = domain.StatusActive
				sub.PaymentAmount = 10000
				sub.StartDate = time.Now().Add(-10 * 24 * time.Hour)
				sub.EndDate = time.Now().Add(20 * 24 * time.Hour)

				plan := &infrastructure.PlanView{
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

				app.mockRepo.EXPECT().
					GetByID(gomock.Any(), "550e8400-e29b-41d4-a716-446655440000").
					Return(sub, nil)

				app.mockPlanReader.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(plan, nil)
			},
			expectedStatus: fiber.StatusOK,
			expectedCode:   "",
			checkResponse: func(t *testing.T, resp map[string]interface{}) {
				data := resp["data"].(map[string]interface{})
				assert.Equal(t, "550e8400-e29b-41d4-a716-446655440000", data["id"])
				assert.Equal(t, "user-456", data["user_id"])
				assert.Equal(t, float64(1), data["plan_id"])
				assert.Equal(t, "active", data["status"])
				assert.Equal(t, "Premium Plan", data["plan_title"])
			},
		},
		{
			name:           "error – missing admin user_id",
			userID:         "",
			subID:          "550e8400-e29b-41d4-a716-446655440000",
			setupMocks:     func(app *testSubscriptionApp) {},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   "INVALID_USER_ID",
			checkResponse:  nil,
		},
		{
			name:   "error – invalid subscription ID format",
			userID: "admin-123",
			subID:  "not-a-uuid",
			setupMocks: func(app *testSubscriptionApp) {
				// The application handler may call GetByID even with invalid UUID,
				// so we expect it and return the domain error.
				app.mockRepo.EXPECT().
					GetByID(gomock.Any(), "not-a-uuid").
					Return(nil, domain.ErrInvalidSubscriptionID)
			},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   "INVALID_SUBSCRIPTION_ID",
			checkResponse:  nil,
		},
		{
			name:   "error – subscription not found",
			userID: "admin-123",
			subID:  "550e8400-e29b-41d4-a716-446655440001",
			setupMocks: func(app *testSubscriptionApp) {
				app.mockRepo.EXPECT().
					GetByID(gomock.Any(), "550e8400-e29b-41d4-a716-446655440001").
					Return(nil, domain.ErrSubscriptionNotFound)
			},
			expectedStatus: fiber.StatusNotFound,
			expectedCode:   "SUBSCRIPTION_NOT_FOUND",
			checkResponse:  nil,
		},
		{
			name:   "error – plan not found",
			userID: "admin-123",
			subID:  "550e8400-e29b-41d4-a716-446655440002",
			setupMocks: func(app *testSubscriptionApp) {
				sub, _ := domain.NewSubscription("user-456", 99, true)
				sub.SetID("550e8400-e29b-41d4-a716-446655440002")
				sub.Status = domain.StatusActive

				app.mockRepo.EXPECT().
					GetByID(gomock.Any(), "550e8400-e29b-41d4-a716-446655440002").
					Return(sub, nil)

				app.mockPlanReader.EXPECT().
					GetByID(gomock.Any(), int64(99)).
					Return(nil, domain.ErrPlanNotFound)
			},
			expectedStatus: fiber.StatusNotFound,
			expectedCode:   "PLAN_NOT_FOUND",
			checkResponse:  nil,
		},
		{
			name:   "error – GetByID returns generic error",
			userID: "admin-123",
			subID:  "550e8400-e29b-41d4-a716-446655440003",
			setupMocks: func(app *testSubscriptionApp) {
				app.mockRepo.EXPECT().
					GetByID(gomock.Any(), "550e8400-e29b-41d4-a716-446655440003").
					Return(nil, errors.New("database connection lost"))
			},
			expectedStatus: fiber.StatusInternalServerError,
			expectedCode:   "INTERNAL_SERVER_ERROR",
			checkResponse:  nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := newTestSubscriptionAppForGet(t, tt.userID)
			defer app.ctrl.Finish()

			tt.setupMocks(app)

			req := httptest.NewRequest("GET", "/api/v1/admin/subscriptions/"+tt.subID, nil)
			resp, err := app.Test(req)
			require.NoError(t, err)
			defer resp.Body.Close()

			assert.Equal(t, tt.expectedStatus, resp.StatusCode)

			if tt.expectedCode != "" {
				var errResp map[string]interface{}
				err = json.NewDecoder(resp.Body).Decode(&errResp)
				require.NoError(t, err)
				assert.Equal(t, tt.expectedCode, errResp["code"])
			} else if tt.checkResponse != nil {
				var response map[string]interface{}
				err = json.NewDecoder(resp.Body).Decode(&response)
				require.NoError(t, err)
				tt.checkResponse(t, response)
			}
		})
	}
}

// newTestSubscriptionAppForList creates a test app with the ListSubscriptions route.
func newTestSubscriptionAppForList(t *testing.T, userID string) *testSubscriptionApp {
	ctrl := gomock.NewController(t)

	mockRepo := mocks.NewMockRepository(ctrl)

	discardLogger := slog.New(slog.NewTextHandler(io.Discard, nil))

	// Build the admin list handler with the mocked repository.
	adminListHandler := application.NewAdminListSubscriptionsHandler(mockRepo, discardLogger)

	// Other handlers are nil.
	httpHandler := NewHTTPHandler(
		nil, // listPlansHandler
		nil, // adminCreateHandler
		nil, // adminGetHandler
		adminListHandler,
		nil, // adminUpdateHandler
		nil, // adminCancelHandler
		nil, // adminExtendHandler
	)

	app := fiber.New()

	// Middleware to inject user_id into locals.
	app.Use(func(c fiber.Ctx) error {
		c.Locals("user_id", userID)
		return c.Next()
	})

	app.Get("/api/v1/admin/subscriptions", httpHandler.ListSubscriptions)

	return &testSubscriptionApp{
		App:         app,
		ctrl:        ctrl,
		mockRepo:    mockRepo,
		httpHandler: httpHandler,
	}
}

func TestHTTPHandler_ListSubscriptions(t *testing.T) {
	tests := []struct {
		name           string
		userID         string
		queryParams    map[string]string
		setupMocks     func(*testSubscriptionApp)
		expectedStatus int
		expectedCode   string
		checkResponse  func(*testing.T, map[string]interface{})
	}{
		{
			name:   "success – no filters",
			userID: "admin-123",
			queryParams: map[string]string{
				"page":  "1",
				"limit": "10",
			},
			setupMocks: func(app *testSubscriptionApp) {
				sub1, _ := domain.NewSubscription("user-1", 1, true)
				sub1.SetID("uuid-1")
				sub1.Status = domain.StatusActive
				sub2, _ := domain.NewSubscription("user-2", 1, true)
				sub2.SetID("uuid-2")
				sub2.Status = domain.StatusActive

				app.mockRepo.EXPECT().
					ListSubscriptions(gomock.Any(), domain.ListFilters{
						UserID: "",
						Status: "",
						PlanID: 0,
						Offset: 0,
						Limit:  10,
					}).
					Return([]*domain.Subscription{sub1, sub2}, int64(2), nil)
			},
			expectedStatus: fiber.StatusOK,
			expectedCode:   "",
			checkResponse: func(t *testing.T, resp map[string]interface{}) {
				data := resp["data"].(map[string]interface{})
				items := data["items"].([]interface{})
				assert.Len(t, items, 2)
				assert.Equal(t, float64(2), data["total_count"])
				assert.Equal(t, float64(1), data["page"])
				assert.Equal(t, float64(10), data["page_size"])
			},
		},
		{
			name:   "success – filter by user_id",
			userID: "admin-123",
			queryParams: map[string]string{
				"user_id": "user-456",
				"page":    "1",
				"limit":   "10",
			},
			setupMocks: func(app *testSubscriptionApp) {
				sub, _ := domain.NewSubscription("user-456", 1, true)
				sub.SetID("uuid-3")
				sub.Status = domain.StatusActive

				app.mockRepo.EXPECT().
					ListSubscriptions(gomock.Any(), domain.ListFilters{
						UserID: "user-456",
						Status: "",
						PlanID: 0,
						Offset: 0,
						Limit:  10,
					}).
					Return([]*domain.Subscription{sub}, int64(1), nil)
			},
			expectedStatus: fiber.StatusOK,
			expectedCode:   "",
			checkResponse: func(t *testing.T, resp map[string]interface{}) {
				data := resp["data"].(map[string]interface{})
				items := data["items"].([]interface{})
				assert.Len(t, items, 1)
				assert.Equal(t, float64(1), data["total_count"])
				sub := items[0].(map[string]interface{})
				assert.Equal(t, "user-456", sub["user_id"])
			},
		},
		{
			name:   "success – filter by status",
			userID: "admin-123",
			queryParams: map[string]string{
				"status": "active",
				"page":   "1",
				"limit":  "10",
			},
			setupMocks: func(app *testSubscriptionApp) {
				sub, _ := domain.NewSubscription("user-1", 1, true)
				sub.SetID("uuid-4")
				sub.Status = domain.StatusActive

				app.mockRepo.EXPECT().
					ListSubscriptions(gomock.Any(), domain.ListFilters{
						UserID: "",
						Status: domain.StatusActive,
						PlanID: 0,
						Offset: 0,
						Limit:  10,
					}).
					Return([]*domain.Subscription{sub}, int64(1), nil)
			},
			expectedStatus: fiber.StatusOK,
			expectedCode:   "",
			checkResponse: func(t *testing.T, resp map[string]interface{}) {
				data := resp["data"].(map[string]interface{})
				items := data["items"].([]interface{})
				assert.Len(t, items, 1)
				sub := items[0].(map[string]interface{})
				assert.Equal(t, "active", sub["status"])
			},
		},
		{
			name:   "success – filter by plan_id",
			userID: "admin-123",
			queryParams: map[string]string{
				"plan_id": "5",
				"page":    "1",
				"limit":   "10",
			},
			setupMocks: func(app *testSubscriptionApp) {
				sub, _ := domain.NewSubscription("user-1", 5, true)
				sub.SetID("uuid-5")
				sub.Status = domain.StatusActive

				app.mockRepo.EXPECT().
					ListSubscriptions(gomock.Any(), domain.ListFilters{
						UserID: "",
						Status: "",
						PlanID: 5,
						Offset: 0,
						Limit:  10,
					}).
					Return([]*domain.Subscription{sub}, int64(1), nil)
			},
			expectedStatus: fiber.StatusOK,
			expectedCode:   "",
			checkResponse: func(t *testing.T, resp map[string]interface{}) {
				data := resp["data"].(map[string]interface{})
				items := data["items"].([]interface{})
				assert.Len(t, items, 1)
				sub := items[0].(map[string]interface{})
				assert.Equal(t, float64(5), sub["plan_id"])
			},
		},
		{
			name:   "success – pagination (page 2, limit 2)",
			userID: "admin-123",
			queryParams: map[string]string{
				"page":  "2",
				"limit": "2",
			},
			setupMocks: func(app *testSubscriptionApp) {
				sub1, _ := domain.NewSubscription("user-3", 1, true)
				sub1.SetID("uuid-6")
				sub1.Status = domain.StatusActive
				sub2, _ := domain.NewSubscription("user-4", 1, true)
				sub2.SetID("uuid-7")
				sub2.Status = domain.StatusActive

				app.mockRepo.EXPECT().
					ListSubscriptions(gomock.Any(), domain.ListFilters{
						UserID: "",
						Status: "",
						PlanID: 0,
						Offset: 2,
						Limit:  2,
					}).
					Return([]*domain.Subscription{sub1, sub2}, int64(4), nil)
			},
			expectedStatus: fiber.StatusOK,
			expectedCode:   "",
			checkResponse: func(t *testing.T, resp map[string]interface{}) {
				data := resp["data"].(map[string]interface{})
				assert.Equal(t, float64(4), data["total_count"])
				assert.Equal(t, float64(2), data["page"])
				assert.Equal(t, float64(2), data["page_size"])
				items := data["items"].([]interface{})
				assert.Len(t, items, 2)
			},
		},
		{
			name:   "error – invalid status filter",
			userID: "admin-123",
			queryParams: map[string]string{
				"status": "invalid",
				"page":   "1",
				"limit":  "10",
			},
			setupMocks: func(app *testSubscriptionApp) {
				// No repo call expected
			},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   "INVALID_SUBSCRIPTION_STATUS",
			checkResponse:  nil,
		},
		{
			name:           "error – missing admin user_id",
			userID:         "",
			queryParams:    map[string]string{},
			setupMocks:     func(app *testSubscriptionApp) {},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   "INVALID_USER_ID",
			checkResponse:  nil,
		},
		{
			name:   "error – repository error",
			userID: "admin-123",
			queryParams: map[string]string{
				"page":  "1",
				"limit": "10",
			},
			setupMocks: func(app *testSubscriptionApp) {
				app.mockRepo.EXPECT().
					ListSubscriptions(gomock.Any(), domain.ListFilters{
						UserID: "",
						Status: "",
						PlanID: 0,
						Offset: 0,
						Limit:  10,
					}).
					Return(nil, int64(0), errors.New("database error"))
			},
			expectedStatus: fiber.StatusInternalServerError,
			expectedCode:   "INTERNAL_SERVER_ERROR",
			checkResponse:  nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := newTestSubscriptionAppForList(t, tt.userID)
			defer app.ctrl.Finish()

			tt.setupMocks(app)

			// Build query string.
			query := ""
			if len(tt.queryParams) > 0 {
				parts := []string{}
				for k, v := range tt.queryParams {
					parts = append(parts, k+"="+v)
				}
				query = "?" + strings.Join(parts, "&")
			}

			req := httptest.NewRequest("GET", "/api/v1/admin/subscriptions"+query, nil)
			resp, err := app.Test(req)
			require.NoError(t, err)
			defer resp.Body.Close()

			assert.Equal(t, tt.expectedStatus, resp.StatusCode)

			if tt.expectedCode != "" {
				var errResp map[string]interface{}
				err = json.NewDecoder(resp.Body).Decode(&errResp)
				require.NoError(t, err)
				assert.Equal(t, tt.expectedCode, errResp["code"])
			} else if tt.checkResponse != nil {
				var response map[string]interface{}
				err = json.NewDecoder(resp.Body).Decode(&response)
				require.NoError(t, err)
				tt.checkResponse(t, response)
			}
		})
	}
}

// newTestSubscriptionAppForUpdate creates a test app with the UpdateSubscription route.
func newTestSubscriptionAppForUpdate(t *testing.T, userID string) *testSubscriptionApp {
	ctrl := gomock.NewController(t)

	mockRepo := mocks.NewMockRepository(ctrl)
	mockEventPub := mocks.NewMockEventPublisher(ctrl)
	mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
	mockTx := mocks.NewMockTx(ctrl)
	mockPlanReader := mocks.NewMockPlanReader(ctrl)

	discardLogger := slog.New(slog.NewTextHandler(io.Discard, nil))

	// Build the admin update handler with mocks.
	adminUpdateHandler := application.NewAdminUpdateSubscriptionHandler(
		mockPlanReader,
		mockRepo,
		discardLogger,
		mockEventPub,
		mockTxStarter,
	)

	// Other handlers are nil.
	httpHandler := NewHTTPHandler(
		nil, // listPlansHandler
		nil, // adminCreateHandler
		nil, // adminGetHandler
		nil, // adminListHandler
		adminUpdateHandler,
		nil, // adminCancelHandler
		nil, // adminExtendHandler
	)

	app := fiber.New()

	app.Use(func(c fiber.Ctx) error {
		c.Locals("user_id", userID)
		return c.Next()
	})

	app.Put("/api/v1/admin/subscriptions/:id", httpHandler.UpdateSubscription)

	return &testSubscriptionApp{
		App:            app,
		ctrl:           ctrl,
		mockRepo:       mockRepo,
		mockEventPub:   mockEventPub,
		mockTxStarter:  mockTxStarter,
		mockTx:         mockTx,
		mockPlanReader: mockPlanReader,
		httpHandler:    httpHandler,
	}
}

func TestHTTPHandler_UpdateSubscription(t *testing.T) {
	tests := []struct {
		name           string
		userID         string
		subID          string
		body           string
		setupMocks     func(*testSubscriptionApp)
		expectedStatus int
		expectedCode   string
		checkResponse  func(*testing.T, map[string]interface{})
	}{
		{
			name:   "success – update plan only",
			userID: "admin-123",
			subID:  "550e8400-e29b-41d4-a716-446655440000",
			body: `{
				"plan_id": 2
			}`,
			setupMocks: func(app *testSubscriptionApp) {
				sub, _ := domain.NewSubscription("user-456", 1, true)
				sub.SetID("550e8400-e29b-41d4-a716-446655440000")
				sub.Status = domain.StatusActive
				sub.PaymentAmount = 10000
				sub.StartDate = time.Now().Add(-10 * 24 * time.Hour)
				sub.EndDate = time.Now().Add(20 * 24 * time.Hour)

				plan := &infrastructure.PlanView{
					ID:               2,
					Title:            "New Plan",
					Type:             "yearly",
					PriceAmount:      20000,
					Currency:         "IRR",
					AllowedRoles:     []string{"customer"},
					RenewalDiscount:  10,
					AutoRenewDefault: true,
					Description:      "New plan",
					IsActive:         true,
				}

				app.mockRepo.EXPECT().
					GetByID(gomock.Any(), "550e8400-e29b-41d4-a716-446655440000").
					Return(sub, nil)

				app.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(app.mockTx, nil)

				app.mockRepo.EXPECT().
					Save(gomock.Any(), app.mockTx, gomock.Any()).
					DoAndReturn(func(_ context.Context, _ pgx.Tx, s *domain.Subscription) (*domain.Subscription, error) {
						assert.Equal(t, int64(2), s.PlanID)
						return s, nil
					})

				app.mockEventPub.EXPECT().
					PublishSubscriptionEvents(gomock.Any(), app.mockTx, gomock.Any()).
					Return(nil)

				app.mockPlanReader.EXPECT().
					GetByID(gomock.Any(), int64(2)).
					Return(plan, nil)

				app.mockTx.EXPECT().Commit(gomock.Any()).Return(nil)
				app.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil).AnyTimes()
			},
			expectedStatus: fiber.StatusOK,
			expectedCode:   "",
			checkResponse: func(t *testing.T, resp map[string]interface{}) {
				data := resp["data"].(map[string]interface{})
				assert.Equal(t, float64(2), data["plan_id"])
				assert.Equal(t, "New Plan", data["plan_title"])
			},
		},
		{
			name:   "success – update dates only",
			userID: "admin-123",
			subID:  "550e8400-e29b-41d4-a716-446655440000",
			body: `{
				"start_date": "2025-01-01T00:00:00Z",
				"end_date": "2025-12-31T23:59:59Z"
			}`,
			setupMocks: func(app *testSubscriptionApp) {
				sub, _ := domain.NewSubscription("user-456", 1, true)
				sub.SetID("550e8400-e29b-41d4-a716-446655440000")
				sub.Status = domain.StatusActive
				sub.PaymentAmount = 10000
				sub.StartDate = time.Now().Add(-10 * 24 * time.Hour)
				sub.EndDate = time.Now().Add(20 * 24 * time.Hour)

				plan := &infrastructure.PlanView{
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

				app.mockRepo.EXPECT().
					GetByID(gomock.Any(), "550e8400-e29b-41d4-a716-446655440000").
					Return(sub, nil)

				app.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(app.mockTx, nil)

				app.mockRepo.EXPECT().
					Save(gomock.Any(), app.mockTx, gomock.Any()).
					DoAndReturn(func(_ context.Context, _ pgx.Tx, s *domain.Subscription) (*domain.Subscription, error) {
						assert.Equal(t, time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC), s.StartDate)
						assert.Equal(t, time.Date(2025, 12, 31, 23, 59, 59, 0, time.UTC), s.EndDate)
						return s, nil
					})

				app.mockEventPub.EXPECT().
					PublishSubscriptionEvents(gomock.Any(), app.mockTx, gomock.Any()).
					Return(nil)

				app.mockPlanReader.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(plan, nil)

				app.mockTx.EXPECT().Commit(gomock.Any()).Return(nil)
				app.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil).AnyTimes()
			},
			expectedStatus: fiber.StatusOK,
			expectedCode:   "",
			checkResponse: func(t *testing.T, resp map[string]interface{}) {
				data := resp["data"].(map[string]interface{})
				assert.Equal(t, "2025-01-01T00:00:00Z", data["start_date"])
				assert.Equal(t, "2025-12-31T23:59:59Z", data["end_date"])
			},
		},
		{
			name:   "success – update payment and discount",
			userID: "admin-123",
			subID:  "550e8400-e29b-41d4-a716-446655440000",
			body: `{
				"payment_amount": 20000,
				"discount_applied": 15
			}`,
			setupMocks: func(app *testSubscriptionApp) {
				sub, _ := domain.NewSubscription("user-456", 1, true)
				sub.SetID("550e8400-e29b-41d4-a716-446655440000")
				sub.Status = domain.StatusActive
				sub.PaymentAmount = 10000
				sub.StartDate = time.Now().Add(-10 * 24 * time.Hour)
				sub.EndDate = time.Now().Add(20 * 24 * time.Hour)

				plan := &infrastructure.PlanView{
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

				app.mockRepo.EXPECT().
					GetByID(gomock.Any(), "550e8400-e29b-41d4-a716-446655440000").
					Return(sub, nil)

				app.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(app.mockTx, nil)

				app.mockRepo.EXPECT().
					Save(gomock.Any(), app.mockTx, gomock.Any()).
					DoAndReturn(func(_ context.Context, _ pgx.Tx, s *domain.Subscription) (*domain.Subscription, error) {
						assert.Equal(t, int64(20000), s.PaymentAmount)
						assert.Equal(t, 15, s.DiscountApplied)
						return s, nil
					})

				app.mockEventPub.EXPECT().
					PublishSubscriptionEvents(gomock.Any(), app.mockTx, gomock.Any()).
					Return(nil)

				app.mockPlanReader.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(plan, nil)

				app.mockTx.EXPECT().Commit(gomock.Any()).Return(nil)
				app.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil).AnyTimes()
			},
			expectedStatus: fiber.StatusOK,
			expectedCode:   "",
			checkResponse: func(t *testing.T, resp map[string]interface{}) {
				data := resp["data"].(map[string]interface{})
				assert.Equal(t, float64(20000), data["payment_amount"])
				assert.Equal(t, float64(15), data["discount_applied"])
			},
		},
		{
			name:   "success – update auto-renew",
			userID: "admin-123",
			subID:  "550e8400-e29b-41d4-a716-446655440000",
			body: `{
				"auto_renew": false
			}`,
			setupMocks: func(app *testSubscriptionApp) {
				sub, _ := domain.NewSubscription("user-456", 1, true)
				sub.SetID("550e8400-e29b-41d4-a716-446655440000")
				sub.Status = domain.StatusActive
				sub.AutoRenewEnabled = true
				sub.PaymentAmount = 10000
				sub.StartDate = time.Now().Add(-10 * 24 * time.Hour)
				sub.EndDate = time.Now().Add(20 * 24 * time.Hour)

				plan := &infrastructure.PlanView{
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

				app.mockRepo.EXPECT().
					GetByID(gomock.Any(), "550e8400-e29b-41d4-a716-446655440000").
					Return(sub, nil)

				app.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(app.mockTx, nil)

				app.mockRepo.EXPECT().
					Save(gomock.Any(), app.mockTx, gomock.Any()).
					DoAndReturn(func(_ context.Context, _ pgx.Tx, s *domain.Subscription) (*domain.Subscription, error) {
						assert.False(t, s.AutoRenewEnabled)
						return s, nil
					})

				app.mockEventPub.EXPECT().
					PublishSubscriptionEvents(gomock.Any(), app.mockTx, gomock.Any()).
					Return(nil)

				app.mockPlanReader.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(plan, nil)

				app.mockTx.EXPECT().Commit(gomock.Any()).Return(nil)
				app.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil).AnyTimes()
			},
			expectedStatus: fiber.StatusOK,
			expectedCode:   "",
			checkResponse: func(t *testing.T, resp map[string]interface{}) {
				data := resp["data"].(map[string]interface{})
				assert.Equal(t, false, data["auto_renew_enabled"])
			},
		},
		{
			name:   "success – update all fields",
			userID: "admin-123",
			subID:  "550e8400-e29b-41d4-a716-446655440000",
			body: `{
				"plan_id": 3,
				"start_date": "2025-01-01T00:00:00Z",
				"end_date": "2025-12-31T23:59:59Z",
				"payment_amount": 25000,
				"discount_applied": 20,
				"auto_renew": false
			}`,
			setupMocks: func(app *testSubscriptionApp) {
				sub, _ := domain.NewSubscription("user-456", 1, true)
				sub.SetID("550e8400-e29b-41d4-a716-446655440000")
				sub.Status = domain.StatusActive
				sub.AutoRenewEnabled = true
				sub.PaymentAmount = 10000
				sub.StartDate = time.Now().Add(-10 * 24 * time.Hour)
				sub.EndDate = time.Now().Add(20 * 24 * time.Hour)

				plan := &infrastructure.PlanView{
					ID:               3,
					Title:            "Ultimate Plan",
					Type:             "yearly",
					PriceAmount:      25000,
					Currency:         "IRR",
					AllowedRoles:     []string{"customer"},
					RenewalDiscount:  20,
					AutoRenewDefault: true,
					Description:      "Ultimate plan",
					IsActive:         true,
				}

				app.mockRepo.EXPECT().
					GetByID(gomock.Any(), "550e8400-e29b-41d4-a716-446655440000").
					Return(sub, nil)

				app.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(app.mockTx, nil)

				app.mockRepo.EXPECT().
					Save(gomock.Any(), app.mockTx, gomock.Any()).
					DoAndReturn(func(_ context.Context, _ pgx.Tx, s *domain.Subscription) (*domain.Subscription, error) {
						assert.Equal(t, int64(3), s.PlanID)
						assert.Equal(t, time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC), s.StartDate)
						assert.Equal(t, time.Date(2025, 12, 31, 23, 59, 59, 0, time.UTC), s.EndDate)
						assert.Equal(t, int64(25000), s.PaymentAmount)
						assert.Equal(t, 20, s.DiscountApplied)
						assert.False(t, s.AutoRenewEnabled)
						return s, nil
					})

				app.mockEventPub.EXPECT().
					PublishSubscriptionEvents(gomock.Any(), app.mockTx, gomock.Any()).
					Return(nil)

				app.mockPlanReader.EXPECT().
					GetByID(gomock.Any(), int64(3)).
					Return(plan, nil)

				app.mockTx.EXPECT().Commit(gomock.Any()).Return(nil)
				app.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil).AnyTimes()
			},
			expectedStatus: fiber.StatusOK,
			expectedCode:   "",
			checkResponse: func(t *testing.T, resp map[string]interface{}) {
				data := resp["data"].(map[string]interface{})
				assert.Equal(t, float64(3), data["plan_id"])
				assert.Equal(t, "Ultimate Plan", data["plan_title"])
				assert.Equal(t, "2025-01-01T00:00:00Z", data["start_date"])
				assert.Equal(t, "2025-12-31T23:59:59Z", data["end_date"])
				assert.Equal(t, float64(25000), data["payment_amount"])
				assert.Equal(t, float64(20), data["discount_applied"])
				assert.Equal(t, false, data["auto_renew_enabled"])
			},
		},
		{
			name:           "error – missing admin user_id",
			userID:         "",
			subID:          "550e8400-e29b-41d4-a716-446655440000",
			body:           `{"plan_id": 2}`,
			setupMocks:     func(app *testSubscriptionApp) {},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   "INVALID_USER_ID",
			checkResponse:  nil,
		},
		{
			name:   "error – invalid subscription ID format",
			userID: "admin-123",
			subID:  "not-a-uuid",
			body:   `{"plan_id": 2}`,
			setupMocks: func(app *testSubscriptionApp) {
				// The application handler will call GetByID, so we must mock it.
				// Return domain.ErrInvalidSubscriptionID to simulate invalid UUID.
				app.mockRepo.EXPECT().
					GetByID(gomock.Any(), "not-a-uuid").
					Return(nil, domain.ErrInvalidSubscriptionID)
			},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   "INVALID_SUBSCRIPTION_ID",
			checkResponse:  nil,
		},
		{
			name:   "error – subscription not found",
			userID: "admin-123",
			subID:  "550e8400-e29b-41d4-a716-446655440001",
			body:   `{"plan_id": 2}`,
			setupMocks: func(app *testSubscriptionApp) {
				app.mockRepo.EXPECT().
					GetByID(gomock.Any(), "550e8400-e29b-41d4-a716-446655440001").
					Return(nil, domain.ErrSubscriptionNotFound)
			},
			expectedStatus: fiber.StatusNotFound,
			expectedCode:   "SUBSCRIPTION_NOT_FOUND",
			checkResponse:  nil,
		},
		{
			name:   "error – invalid end date (domain error)",
			userID: "admin-123",
			subID:  "550e8400-e29b-41d4-a716-446655440000",
			body: `{
				"start_date": "2025-12-31T23:59:59Z",
				"end_date": "2025-01-01T00:00:00Z"
			}`,
			setupMocks: func(app *testSubscriptionApp) {
				sub, _ := domain.NewSubscription("user-456", 1, true)
				sub.SetID("550e8400-e29b-41d4-a716-446655440000")
				sub.Status = domain.StatusActive
				sub.PaymentAmount = 10000
				sub.StartDate = time.Now().Add(-10 * 24 * time.Hour)
				sub.EndDate = time.Now().Add(20 * 24 * time.Hour)

				app.mockRepo.EXPECT().
					GetByID(gomock.Any(), "550e8400-e29b-41d4-a716-446655440000").
					Return(sub, nil)

				// The domain will fail before any transaction starts.
			},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   "INVALID_END_DATE",
			checkResponse:  nil,
		},
		{
			name:   "error – BeginTx fails",
			userID: "admin-123",
			subID:  "550e8400-e29b-41d4-a716-446655440000",
			body:   `{"plan_id": 2}`,
			setupMocks: func(app *testSubscriptionApp) {
				sub, _ := domain.NewSubscription("user-456", 1, true)
				sub.SetID("550e8400-e29b-41d4-a716-446655440000")
				sub.Status = domain.StatusActive

				app.mockRepo.EXPECT().
					GetByID(gomock.Any(), "550e8400-e29b-41d4-a716-446655440000").
					Return(sub, nil)

				app.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(nil, errors.New("connection failed"))
			},
			expectedStatus: fiber.StatusInternalServerError,
			expectedCode:   "INTERNAL_SERVER_ERROR",
			checkResponse:  nil,
		},
		{
			name:   "error – Save fails",
			userID: "admin-123",
			subID:  "550e8400-e29b-41d4-a716-446655440000",
			body:   `{"plan_id": 2}`,
			setupMocks: func(app *testSubscriptionApp) {
				sub, _ := domain.NewSubscription("user-456", 1, true)
				sub.SetID("550e8400-e29b-41d4-a716-446655440000")
				sub.Status = domain.StatusActive

				app.mockRepo.EXPECT().
					GetByID(gomock.Any(), "550e8400-e29b-41d4-a716-446655440000").
					Return(sub, nil)

				app.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(app.mockTx, nil)

				app.mockRepo.EXPECT().
					Save(gomock.Any(), app.mockTx, gomock.Any()).
					Return(nil, errors.New("db error"))

				app.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil)
			},
			expectedStatus: fiber.StatusInternalServerError,
			expectedCode:   "INTERNAL_SERVER_ERROR",
			checkResponse:  nil,
		},
		{
			name:   "error – PublishSubscriptionEvents fails",
			userID: "admin-123",
			subID:  "550e8400-e29b-41d4-a716-446655440000",
			body:   `{"plan_id": 2}`,
			setupMocks: func(app *testSubscriptionApp) {
				sub, _ := domain.NewSubscription("user-456", 1, true)
				sub.SetID("550e8400-e29b-41d4-a716-446655440000")
				sub.Status = domain.StatusActive

				app.mockRepo.EXPECT().
					GetByID(gomock.Any(), "550e8400-e29b-41d4-a716-446655440000").
					Return(sub, nil)

				app.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(app.mockTx, nil)

				app.mockRepo.EXPECT().
					Save(gomock.Any(), app.mockTx, gomock.Any()).
					DoAndReturn(func(_ context.Context, _ pgx.Tx, s *domain.Subscription) (*domain.Subscription, error) {
						return s, nil
					})

				app.mockEventPub.EXPECT().
					PublishSubscriptionEvents(gomock.Any(), app.mockTx, gomock.Any()).
					Return(errors.New("outbox save failed"))

				app.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil)
			},
			expectedStatus: fiber.StatusInternalServerError,
			expectedCode:   "INTERNAL_SERVER_ERROR",
			checkResponse:  nil,
		},
		{
			name:   "error – Commit fails",
			userID: "admin-123",
			subID:  "550e8400-e29b-41d4-a716-446655440000",
			body:   `{"plan_id": 2}`,
			setupMocks: func(app *testSubscriptionApp) {
				sub, _ := domain.NewSubscription("user-456", 1, true)
				sub.SetID("550e8400-e29b-41d4-a716-446655440000")
				sub.Status = domain.StatusActive

				app.mockRepo.EXPECT().
					GetByID(gomock.Any(), "550e8400-e29b-41d4-a716-446655440000").
					Return(sub, nil)

				app.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(app.mockTx, nil)

				app.mockRepo.EXPECT().
					Save(gomock.Any(), app.mockTx, gomock.Any()).
					DoAndReturn(func(_ context.Context, _ pgx.Tx, s *domain.Subscription) (*domain.Subscription, error) {
						return s, nil
					})

				app.mockEventPub.EXPECT().
					PublishSubscriptionEvents(gomock.Any(), app.mockTx, gomock.Any()).
					Return(nil)

				app.mockPlanReader.EXPECT().
					GetByID(gomock.Any(), int64(2)).
					Return(&infrastructure.PlanView{ID: 2, Title: "Plan 2"}, nil)

				app.mockTx.EXPECT().Commit(gomock.Any()).Return(errors.New("commit failed"))
				app.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil)
			},
			expectedStatus: fiber.StatusInternalServerError,
			expectedCode:   "INTERNAL_SERVER_ERROR",
			checkResponse:  nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := newTestSubscriptionAppForUpdate(t, tt.userID)
			defer app.ctrl.Finish()

			tt.setupMocks(app)

			req := httptest.NewRequest("PUT", "/api/v1/admin/subscriptions/"+tt.subID, strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")

			resp, err := app.Test(req)
			require.NoError(t, err)
			defer resp.Body.Close()

			assert.Equal(t, tt.expectedStatus, resp.StatusCode)

			if tt.expectedCode != "" {
				var errResp map[string]interface{}
				err = json.NewDecoder(resp.Body).Decode(&errResp)
				require.NoError(t, err)
				assert.Equal(t, tt.expectedCode, errResp["code"])
			} else if tt.checkResponse != nil {
				var response map[string]interface{}
				err = json.NewDecoder(resp.Body).Decode(&response)
				require.NoError(t, err)
				tt.checkResponse(t, response)
			}
		})
	}
}

// newTestSubscriptionAppForExtend creates a test app with the ExtendSubscription route.
func newTestSubscriptionAppForExtend(t *testing.T, userID string) *testSubscriptionApp {
	ctrl := gomock.NewController(t)

	mockRepo := mocks.NewMockRepository(ctrl)
	mockEventPub := mocks.NewMockEventPublisher(ctrl)
	mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
	mockTx := mocks.NewMockTx(ctrl)

	discardLogger := slog.New(slog.NewTextHandler(io.Discard, nil))

	adminExtendHandler := application.NewAdminExtendSubscriptionHandler(
		mockRepo,
		mockEventPub,
		mockTxStarter,
		discardLogger,
	)

	httpHandler := NewHTTPHandler(
		nil, // listPlansHandler
		nil, // adminCreateHandler
		nil, // adminGetHandler
		nil, // adminListHandler
		nil, // adminUpdateHandler
		nil, // adminCancelHandler
		adminExtendHandler,
	)

	app := fiber.New()

	app.Use(func(c fiber.Ctx) error {
		c.Locals("user_id", userID)
		return c.Next()
	})

	app.Patch("/api/v1/admin/subscriptions/:id/extend", httpHandler.ExtendSubscription)

	return &testSubscriptionApp{
		App:           app,
		ctrl:          ctrl,
		mockRepo:      mockRepo,
		mockEventPub:  mockEventPub,
		mockTxStarter: mockTxStarter,
		mockTx:        mockTx,
		httpHandler:   httpHandler,
	}
}

func TestHTTPHandler_ExtendSubscription(t *testing.T) {
	tests := []struct {
		name           string
		userID         string
		subID          string
		body           string
		setupMocks     func(*testSubscriptionApp)
		expectedStatus int
		expectedCode   string
		checkResponse  func(*testing.T, map[string]interface{})
	}{
		{
			name:   "success",
			userID: "admin-123",
			subID:  "550e8400-e29b-41d4-a716-446655440000",
			body:   `{"days": 5}`,
			setupMocks: func(app *testSubscriptionApp) {
				sub, _ := domain.NewSubscription("user-456", 1, true)
				sub.SetID("550e8400-e29b-41d4-a716-446655440000")
				sub.Status = domain.StatusActive
				sub.PaymentAmount = 10000
				sub.StartDate = time.Now().Add(-10 * 24 * time.Hour)
				originalEnd := time.Now().Add(20 * 24 * time.Hour)
				sub.EndDate = originalEnd

				app.mockRepo.EXPECT().
					GetByID(gomock.Any(), "550e8400-e29b-41d4-a716-446655440000").
					Return(sub, nil)

				app.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(app.mockTx, nil)

				app.mockRepo.EXPECT().
					Save(gomock.Any(), app.mockTx, gomock.Any()).
					DoAndReturn(func(_ context.Context, _ pgx.Tx, s *domain.Subscription) (*domain.Subscription, error) {
						expectedNewEnd := originalEnd.AddDate(0, 0, 5)
						assert.Equal(t, expectedNewEnd, s.EndDate)
						return s, nil
					})

				app.mockEventPub.EXPECT().
					PublishSubscriptionEvents(gomock.Any(), app.mockTx, gomock.Any()).
					DoAndReturn(func(_ context.Context, _ pgx.Tx, events ...domain.DomainEvent) error {
						assert.Len(t, events, 1)
						assert.Equal(t, "subscription.extended", events[0].EventType())
						return nil
					})

				app.mockTx.EXPECT().Commit(gomock.Any()).Return(nil)
				app.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil).AnyTimes()
			},
			expectedStatus: fiber.StatusOK,
			expectedCode:   "",
			checkResponse: func(t *testing.T, resp map[string]interface{}) {
				data := resp["data"].(map[string]interface{})
				// We can't easily check the exact end date here, but we verify it's not empty.
				assert.NotEmpty(t, data["end_date"])
			},
		},
		{
			name:           "error – missing admin user_id",
			userID:         "",
			subID:          "550e8400-e29b-41d4-a716-446655440000",
			body:           `{"days": 5}`,
			setupMocks:     func(app *testSubscriptionApp) {},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   "INVALID_USER_ID",
			checkResponse:  nil,
		},
		{
			name:   "error – invalid subscription ID format",
			userID: "admin-123",
			subID:  "not-a-uuid",
			body:   `{"days": 5}`,
			setupMocks: func(app *testSubscriptionApp) {
				app.mockRepo.EXPECT().
					GetByID(gomock.Any(), "not-a-uuid").
					Return(nil, domain.ErrInvalidSubscriptionID)
			},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   "INVALID_SUBSCRIPTION_ID",
			checkResponse:  nil,
		},
		{
			name:   "error – subscription not found",
			userID: "admin-123",
			subID:  "550e8400-e29b-41d4-a716-446655440001",
			body:   `{"days": 5}`,
			setupMocks: func(app *testSubscriptionApp) {
				app.mockRepo.EXPECT().
					GetByID(gomock.Any(), "550e8400-e29b-41d4-a716-446655440001").
					Return(nil, domain.ErrSubscriptionNotFound)
			},
			expectedStatus: fiber.StatusNotFound,
			expectedCode:   "SUBSCRIPTION_NOT_FOUND",
			checkResponse:  nil,
		},
		{
			name:   "error – subscription not active",
			userID: "admin-123",
			subID:  "550e8400-e29b-41d4-a716-446655440000",
			body:   `{"days": 5}`,
			setupMocks: func(app *testSubscriptionApp) {
				sub, _ := domain.NewSubscription("user-456", 1, true)
				sub.SetID("550e8400-e29b-41d4-a716-446655440000")
				sub.Status = domain.StatusExpired

				app.mockRepo.EXPECT().
					GetByID(gomock.Any(), "550e8400-e29b-41d4-a716-446655440000").
					Return(sub, nil)
			},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   "SUBSCRIPTION_NOT_ACTIVE",
			checkResponse:  nil,
		},
		{
			name:   "error – invalid days (zero)",
			userID: "admin-123",
			subID:  "550e8400-e29b-41d4-a716-446655440000",
			body:   `{"days": 0}`,
			setupMocks: func(app *testSubscriptionApp) {
				// The handler checks req.Days <= 0 before calling the application layer.
				// No mocks needed.
			},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   "INVALID_INPUT",
			checkResponse:  nil,
		},
		{
			name:   "error – invalid days (negative)",
			userID: "admin-123",
			subID:  "550e8400-e29b-41d4-a716-446655440000",
			body:   `{"days": -5}`,
			setupMocks: func(app *testSubscriptionApp) {
				// The handler checks req.Days <= 0 before calling the application layer.
				// No mocks needed.
			},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   "INVALID_INPUT",
			checkResponse:  nil,
		},
		{
			name:   "error – BeginTx fails",
			userID: "admin-123",
			subID:  "550e8400-e29b-41d4-a716-446655440000",
			body:   `{"days": 5}`,
			setupMocks: func(app *testSubscriptionApp) {
				sub, _ := domain.NewSubscription("user-456", 1, true)
				sub.SetID("550e8400-e29b-41d4-a716-446655440000")
				sub.Status = domain.StatusActive

				app.mockRepo.EXPECT().
					GetByID(gomock.Any(), "550e8400-e29b-41d4-a716-446655440000").
					Return(sub, nil)

				app.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(nil, errors.New("connection failed"))
			},
			expectedStatus: fiber.StatusInternalServerError,
			expectedCode:   "INTERNAL_SERVER_ERROR",
			checkResponse:  nil,
		},
		{
			name:   "error – Save fails",
			userID: "admin-123",
			subID:  "550e8400-e29b-41d4-a716-446655440000",
			body:   `{"days": 5}`,
			setupMocks: func(app *testSubscriptionApp) {
				sub, _ := domain.NewSubscription("user-456", 1, true)
				sub.SetID("550e8400-e29b-41d4-a716-446655440000")
				sub.Status = domain.StatusActive

				app.mockRepo.EXPECT().
					GetByID(gomock.Any(), "550e8400-e29b-41d4-a716-446655440000").
					Return(sub, nil)

				app.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(app.mockTx, nil)

				app.mockRepo.EXPECT().
					Save(gomock.Any(), app.mockTx, gomock.Any()).
					Return(nil, errors.New("db error"))

				app.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil)
			},
			expectedStatus: fiber.StatusInternalServerError,
			expectedCode:   "INTERNAL_SERVER_ERROR",
			checkResponse:  nil,
		},
		{
			name:   "error – PublishSubscriptionEvents fails",
			userID: "admin-123",
			subID:  "550e8400-e29b-41d4-a716-446655440000",
			body:   `{"days": 5}`,
			setupMocks: func(app *testSubscriptionApp) {
				sub, _ := domain.NewSubscription("user-456", 1, true)
				sub.SetID("550e8400-e29b-41d4-a716-446655440000")
				sub.Status = domain.StatusActive

				app.mockRepo.EXPECT().
					GetByID(gomock.Any(), "550e8400-e29b-41d4-a716-446655440000").
					Return(sub, nil)

				app.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(app.mockTx, nil)

				app.mockRepo.EXPECT().
					Save(gomock.Any(), app.mockTx, gomock.Any()).
					DoAndReturn(func(_ context.Context, _ pgx.Tx, s *domain.Subscription) (*domain.Subscription, error) {
						return s, nil
					})

				app.mockEventPub.EXPECT().
					PublishSubscriptionEvents(gomock.Any(), app.mockTx, gomock.Any()).
					Return(errors.New("outbox save failed"))

				app.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil)
			},
			expectedStatus: fiber.StatusInternalServerError,
			expectedCode:   "INTERNAL_SERVER_ERROR",
			checkResponse:  nil,
		},
		{
			name:   "error – Commit fails",
			userID: "admin-123",
			subID:  "550e8400-e29b-41d4-a716-446655440000",
			body:   `{"days": 5}`,
			setupMocks: func(app *testSubscriptionApp) {
				sub, _ := domain.NewSubscription("user-456", 1, true)
				sub.SetID("550e8400-e29b-41d4-a716-446655440000")
				sub.Status = domain.StatusActive

				app.mockRepo.EXPECT().
					GetByID(gomock.Any(), "550e8400-e29b-41d4-a716-446655440000").
					Return(sub, nil)

				app.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(app.mockTx, nil)

				app.mockRepo.EXPECT().
					Save(gomock.Any(), app.mockTx, gomock.Any()).
					DoAndReturn(func(_ context.Context, _ pgx.Tx, s *domain.Subscription) (*domain.Subscription, error) {
						return s, nil
					})

				app.mockEventPub.EXPECT().
					PublishSubscriptionEvents(gomock.Any(), app.mockTx, gomock.Any()).
					Return(nil)

				app.mockTx.EXPECT().Commit(gomock.Any()).Return(errors.New("commit failed"))
				app.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil)
			},
			expectedStatus: fiber.StatusInternalServerError,
			expectedCode:   "INTERNAL_SERVER_ERROR",
			checkResponse:  nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := newTestSubscriptionAppForExtend(t, tt.userID)
			defer app.ctrl.Finish()

			tt.setupMocks(app)

			req := httptest.NewRequest("PATCH", "/api/v1/admin/subscriptions/"+tt.subID+"/extend", strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")

			resp, err := app.Test(req)
			require.NoError(t, err)
			defer resp.Body.Close()

			assert.Equal(t, tt.expectedStatus, resp.StatusCode)

			if tt.expectedCode != "" {
				var errResp map[string]interface{}
				err = json.NewDecoder(resp.Body).Decode(&errResp)
				require.NoError(t, err)
				assert.Equal(t, tt.expectedCode, errResp["code"])
			} else if tt.checkResponse != nil {
				var response map[string]interface{}
				err = json.NewDecoder(resp.Body).Decode(&response)
				require.NoError(t, err)
				tt.checkResponse(t, response)
			}
		})
	}
}
