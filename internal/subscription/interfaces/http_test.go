package interfaces

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"subscription-service/internal/common/cache"
	cacheMocks "subscription-service/internal/common/mocks"
	planDomain "subscription-service/internal/plan/domain"
	subCommands "subscription-service/internal/subscription/application/commands"
	subQueries "subscription-service/internal/subscription/application/queries"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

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
	mockPayment    *mocks.MockPaymentGateway
	mockCache      *cacheMocks.MockCache
	httpHandler    *HTTPHandler
}

// newTestSubscriptionAppForCreate creates a test app with the CreateSubscription route.
func newTestSubscriptionAppForCreate(t *testing.T, userID string) *testSubscriptionApp {
	ctrl := gomock.NewController(t)

	mockCache := cacheMocks.NewMockCache(ctrl)
	mockRepo := mocks.NewMockRepository(ctrl)
	mockEventPub := mocks.NewMockEventPublisher(ctrl)
	mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
	mockTx := mocks.NewMockTx(ctrl)
	mockPlanReader := mocks.NewMockPlanReader(ctrl)

	discardLogger := slog.New(slog.NewTextHandler(io.Discard, nil))

	// Build the admin create handler with mocks.
	adminCreateHandler := subCommands.NewAdminCreateSubscriptionHandler(
		mockPlanReader,
		mockRepo,
		mockEventPub,
		mockTxStarter,
		mockCache,
		discardLogger,
	)

	// Other handlers are nil.
	httpHandler := NewHTTPHandler(
		nil, // listPlansHandler
		nil,
		nil,
		nil,
		nil,
		nil, // adminGetHandler
		adminCreateHandler,
		nil, // adminListHandler
		nil, // adminUpdateHandler
		nil, // adminCancelHandler
		nil, // adminExtendHandler
		nil,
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
		mockCache:      mockCache,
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

				// --- Cache invalidation expectations ---
				app.mockCache.EXPECT().
					Delete(gomock.Any(), cache.BuildUserStatusKey("user-456")).
					Return(nil)
				app.mockCache.EXPECT().
					Delete(gomock.Any(), cache.BuildAdminGetKey("uuid-123")).
					Return(nil)
				app.mockCache.EXPECT().
					DeletePattern(gomock.Any(), cache.KeyPatternAdminListAll).
					Return(nil)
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

				// --- Cache invalidation expectations ---
				app.mockCache.EXPECT().
					Delete(gomock.Any(), cache.BuildUserStatusKey("user-789")).
					Return(nil)
				app.mockCache.EXPECT().
					Delete(gomock.Any(), cache.BuildAdminGetKey("uuid-456")).
					Return(nil)
				app.mockCache.EXPECT().
					DeletePattern(gomock.Any(), cache.KeyPatternAdminListAll).
					Return(nil)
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

	mockCache := cacheMocks.NewMockCache(ctrl)
	mockRepo := mocks.NewMockRepository(ctrl)
	mockPlanReader := mocks.NewMockPlanReader(ctrl)

	discardLogger := slog.New(slog.NewTextHandler(io.Discard, nil))

	adminGetHandler := subQueries.NewAdminGetSubscriptionHandler(
		mockPlanReader,
		mockCache,
		mockRepo,
		discardLogger,
	)

	httpHandler := NewHTTPHandler(
		nil, // listPlansHandler
		nil, // adminCreateHandler
		nil,
		nil,
		nil,
		nil,
		nil, // adminListHandler
		adminGetHandler,
		nil, // adminUpdateHandler
		nil, // adminCancelHandler
		nil, // adminExtendHandler
		nil,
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
		mockCache:      mockCache,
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

				key := cache.BuildAdminGetKey("550e8400-e29b-41d4-a716-446655440000")
				// Cache miss
				app.mockCache.EXPECT().
					Get(gomock.Any(), key).
					Return("", nil)

				app.mockRepo.EXPECT().
					GetByID(gomock.Any(), "550e8400-e29b-41d4-a716-446655440000").
					Return(sub, nil)

				app.mockPlanReader.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(plan, nil)

				// Cache set
				app.mockCache.EXPECT().
					Set(gomock.Any(), key, gomock.Any(), cache.TTLAdminGet).
					Return(nil)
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
				key := cache.BuildAdminGetKey("not-a-uuid")
				app.mockCache.EXPECT().
					Get(gomock.Any(), key).
					Return("", nil)
				app.mockRepo.EXPECT().
					GetByID(gomock.Any(), "not-a-uuid").
					Return(nil, domain.ErrInvalidSubscriptionID)
				// No cache set (error)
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
				key := cache.BuildAdminGetKey("550e8400-e29b-41d4-a716-446655440001")
				app.mockCache.EXPECT().
					Get(gomock.Any(), key).
					Return("", nil)
				app.mockRepo.EXPECT().
					GetByID(gomock.Any(), "550e8400-e29b-41d4-a716-446655440001").
					Return(nil, domain.ErrSubscriptionNotFound)
				// No cache set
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

				key := cache.BuildAdminGetKey("550e8400-e29b-41d4-a716-446655440002")
				app.mockCache.EXPECT().
					Get(gomock.Any(), key).
					Return("", nil)
				app.mockRepo.EXPECT().
					GetByID(gomock.Any(), "550e8400-e29b-41d4-a716-446655440002").
					Return(sub, nil)
				app.mockPlanReader.EXPECT().
					GetByID(gomock.Any(), int64(99)).
					Return(nil, domain.ErrPlanNotFound)
				// No cache set (error)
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
				key := cache.BuildAdminGetKey("550e8400-e29b-41d4-a716-446655440003")
				app.mockCache.EXPECT().
					Get(gomock.Any(), key).
					Return("", nil)
				app.mockRepo.EXPECT().
					GetByID(gomock.Any(), "550e8400-e29b-41d4-a716-446655440003").
					Return(nil, errors.New("database connection lost"))
				// No cache set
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

	mockCache := cacheMocks.NewMockCache(ctrl)
	mockRepo := mocks.NewMockRepository(ctrl)

	discardLogger := slog.New(slog.NewTextHandler(io.Discard, nil))

	// Build the admin list handler with the mocked repository.
	adminListHandler := subQueries.NewAdminListSubscriptionsHandler(mockRepo, mockCache, discardLogger)

	// Other handlers are nil.
	httpHandler := NewHTTPHandler(
		nil, // listPlansHandler
		nil, // adminCreateHandler
		nil, // adminGetHandler
		nil,
		nil,
		nil,
		nil,
		nil,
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
		mockCache:   mockCache,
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

				key := cache.BuildAdminListKey("", "", 0, 1, 10)
				app.mockCache.EXPECT().
					Get(gomock.Any(), key).
					Return("", nil) // cache miss

				app.mockRepo.EXPECT().
					ListSubscriptions(gomock.Any(), domain.ListFilters{
						UserID: "",
						Status: "",
						PlanID: 0,
						Offset: 0,
						Limit:  10,
					}).
					Return([]*domain.Subscription{sub1, sub2}, int64(2), nil)

				app.mockCache.EXPECT().
					Set(gomock.Any(), key, gomock.Any(), cache.TTLAdminList).
					Return(nil)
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

				key := cache.BuildAdminListKey("user-456", "", 0, 1, 10)
				app.mockCache.EXPECT().
					Get(gomock.Any(), key).
					Return("", nil)

				app.mockRepo.EXPECT().
					ListSubscriptions(gomock.Any(), domain.ListFilters{
						UserID: "user-456",
						Status: "",
						PlanID: 0,
						Offset: 0,
						Limit:  10,
					}).
					Return([]*domain.Subscription{sub}, int64(1), nil)

				app.mockCache.EXPECT().
					Set(gomock.Any(), key, gomock.Any(), cache.TTLAdminList).
					Return(nil)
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

				key := cache.BuildAdminListKey("", "active", 0, 1, 10)
				app.mockCache.EXPECT().
					Get(gomock.Any(), key).
					Return("", nil)

				app.mockRepo.EXPECT().
					ListSubscriptions(gomock.Any(), domain.ListFilters{
						UserID: "",
						Status: domain.StatusActive,
						PlanID: 0,
						Offset: 0,
						Limit:  10,
					}).
					Return([]*domain.Subscription{sub}, int64(1), nil)

				app.mockCache.EXPECT().
					Set(gomock.Any(), key, gomock.Any(), cache.TTLAdminList).
					Return(nil)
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

				key := cache.BuildAdminListKey("", "", 5, 1, 10)
				app.mockCache.EXPECT().
					Get(gomock.Any(), key).
					Return("", nil)

				app.mockRepo.EXPECT().
					ListSubscriptions(gomock.Any(), domain.ListFilters{
						UserID: "",
						Status: "",
						PlanID: 5,
						Offset: 0,
						Limit:  10,
					}).
					Return([]*domain.Subscription{sub}, int64(1), nil)

				app.mockCache.EXPECT().
					Set(gomock.Any(), key, gomock.Any(), cache.TTLAdminList).
					Return(nil)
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

				key := cache.BuildAdminListKey("", "", 0, 2, 2)
				app.mockCache.EXPECT().
					Get(gomock.Any(), key).
					Return("", nil)

				app.mockRepo.EXPECT().
					ListSubscriptions(gomock.Any(), domain.ListFilters{
						UserID: "",
						Status: "",
						PlanID: 0,
						Offset: 2,
						Limit:  2,
					}).
					Return([]*domain.Subscription{sub1, sub2}, int64(4), nil)

				app.mockCache.EXPECT().
					Set(gomock.Any(), key, gomock.Any(), cache.TTLAdminList).
					Return(nil)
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
				// The handler will fail during status parsing before reaching cache.
				// So no cache expectations.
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
				key := cache.BuildAdminListKey("", "", 0, 1, 10)
				app.mockCache.EXPECT().
					Get(gomock.Any(), key).
					Return("", nil)

				app.mockRepo.EXPECT().
					ListSubscriptions(gomock.Any(), domain.ListFilters{
						UserID: "",
						Status: "",
						PlanID: 0,
						Offset: 0,
						Limit:  10,
					}).
					Return(nil, int64(0), errors.New("database error"))
				// No cache Set because error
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

	mockCache := cacheMocks.NewMockCache(ctrl)
	mockRepo := mocks.NewMockRepository(ctrl)
	mockEventPub := mocks.NewMockEventPublisher(ctrl)
	mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
	mockTx := mocks.NewMockTx(ctrl)
	mockPlanReader := mocks.NewMockPlanReader(ctrl)

	discardLogger := slog.New(slog.NewTextHandler(io.Discard, nil))

	// Build the admin update handler with mocks.
	adminUpdateHandler := subCommands.NewAdminUpdateSubscriptionHandler(
		mockPlanReader,
		mockRepo,
		discardLogger,
		mockEventPub,
		mockTxStarter,
		mockCache,
	)

	// Other handlers are nil.
	httpHandler := NewHTTPHandler(
		nil, // listPlansHandler
		nil, // adminCreateHandler
		nil, // adminGetHandler
		nil,
		nil,
		nil,
		nil, // adminListHandler
		nil,
		nil,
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
		mockCache:      mockCache,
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
			body:   `{"plan_id": 2}`,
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

				// --- Cache invalidation expectations ---
				app.mockCache.EXPECT().
					Delete(gomock.Any(), cache.BuildUserStatusKey("user-456")).
					Return(nil)
				app.mockCache.EXPECT().
					Delete(gomock.Any(), cache.BuildAdminGetKey("550e8400-e29b-41d4-a716-446655440000")).
					Return(nil)
				app.mockCache.EXPECT().
					DeletePattern(gomock.Any(), cache.KeyPatternAdminListAll).
					Return(nil)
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
			body:   `{"start_date": "2025-01-01T00:00:00Z", "end_date": "2025-12-31T23:59:59Z"}`,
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

				// --- Cache invalidation expectations ---
				app.mockCache.EXPECT().
					Delete(gomock.Any(), cache.BuildUserStatusKey("user-456")).
					Return(nil)
				app.mockCache.EXPECT().
					Delete(gomock.Any(), cache.BuildAdminGetKey("550e8400-e29b-41d4-a716-446655440000")).
					Return(nil)
				app.mockCache.EXPECT().
					DeletePattern(gomock.Any(), cache.KeyPatternAdminListAll).
					Return(nil)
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
			body:   `{"payment_amount": 20000, "discount_applied": 15}`,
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

				// --- Cache invalidation expectations ---
				app.mockCache.EXPECT().
					Delete(gomock.Any(), cache.BuildUserStatusKey("user-456")).
					Return(nil)
				app.mockCache.EXPECT().
					Delete(gomock.Any(), cache.BuildAdminGetKey("550e8400-e29b-41d4-a716-446655440000")).
					Return(nil)
				app.mockCache.EXPECT().
					DeletePattern(gomock.Any(), cache.KeyPatternAdminListAll).
					Return(nil)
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
			body:   `{"auto_renew": false}`,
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

				// --- Cache invalidation expectations ---
				app.mockCache.EXPECT().
					Delete(gomock.Any(), cache.BuildUserStatusKey("user-456")).
					Return(nil)
				app.mockCache.EXPECT().
					Delete(gomock.Any(), cache.BuildAdminGetKey("550e8400-e29b-41d4-a716-446655440000")).
					Return(nil)
				app.mockCache.EXPECT().
					DeletePattern(gomock.Any(), cache.KeyPatternAdminListAll).
					Return(nil)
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

				// --- Cache invalidation expectations ---
				app.mockCache.EXPECT().
					Delete(gomock.Any(), cache.BuildUserStatusKey("user-456")).
					Return(nil)
				app.mockCache.EXPECT().
					Delete(gomock.Any(), cache.BuildAdminGetKey("550e8400-e29b-41d4-a716-446655440000")).
					Return(nil)
				app.mockCache.EXPECT().
					DeletePattern(gomock.Any(), cache.KeyPatternAdminListAll).
					Return(nil)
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

	mockCache := cacheMocks.NewMockCache(ctrl)
	mockRepo := mocks.NewMockRepository(ctrl)
	mockEventPub := mocks.NewMockEventPublisher(ctrl)
	mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
	mockTx := mocks.NewMockTx(ctrl)

	discardLogger := slog.New(slog.NewTextHandler(io.Discard, nil))

	adminExtendHandler := subCommands.NewAdminExtendSubscriptionHandler(
		mockRepo,
		mockEventPub,
		mockTxStarter,
		mockCache,
		discardLogger,
	)

	httpHandler := NewHTTPHandler(
		nil, // listPlansHandler
		nil,
		nil,
		nil,
		nil, // adminCreateHandler
		nil, // adminGetHandler
		nil,
		nil, // adminListHandler
		nil, // adminUpdateHandler
		nil, // adminCancelHandler
		nil,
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
		mockCache:     mockCache,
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

				// --- Cache invalidation expectations ---
				app.mockCache.EXPECT().
					Delete(gomock.Any(), cache.BuildUserStatusKey("user-456")).
					Return(nil)
				app.mockCache.EXPECT().
					Delete(gomock.Any(), cache.BuildAdminGetKey("550e8400-e29b-41d4-a716-446655440000")).
					Return(nil)
				app.mockCache.EXPECT().
					DeletePattern(gomock.Any(), cache.KeyPatternAdminListAll).
					Return(nil)
			},
			expectedStatus: fiber.StatusOK,
			expectedCode:   "",
			checkResponse: func(t *testing.T, resp map[string]interface{}) {
				data := resp["data"].(map[string]interface{})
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

// newTestSubscriptionAppForPurchase
func newTestSubscriptionAppForPurchase(t *testing.T, userID string) *testSubscriptionApp {
	ctrl := gomock.NewController(t)

	mockCache := cacheMocks.NewMockCache(ctrl)
	mockPlanReader := mocks.NewMockPlanReader(ctrl)
	mockRepo := mocks.NewMockRepository(ctrl)
	mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
	mockPayment := mocks.NewMockPaymentGateway(ctrl)
	mockEventPub := mocks.NewMockEventPublisher(ctrl)

	discardLogger := slog.New(slog.NewTextHandler(io.Discard, nil))

	purchaseHandler := subCommands.NewPurchaseSubscriptionHandler(
		mockPlanReader,
		mockRepo,
		mockTxStarter,
		mockPayment,
		mockEventPub,
		mockCache,
		discardLogger,
	)

	httpHandler := NewHTTPHandler(
		nil, // listPlansHandler
		purchaseHandler,
		nil,
		nil,
		nil,
		nil,
		nil, // adminCreateHandler
		nil, // adminGetHandler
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
	app.Post("/api/v1/subscriptions/purchase", httpHandler.Purchase)

	return &testSubscriptionApp{
		App:            app,
		ctrl:           ctrl,
		mockPlanReader: mockPlanReader,
		mockRepo:       mockRepo,
		mockTxStarter:  mockTxStarter,
		mockPayment:    mockPayment,
		mockEventPub:   mockEventPub,
		mockCache:      mockCache,
		httpHandler:    httpHandler,
	}
}

func TestHTTPHandler_Purchase(t *testing.T) {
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
			name:   "success",
			userID: "user-123",
			body:   `{"plan_id": 1, "auto_renew": true}`,
			setupMocks: func(app *testSubscriptionApp) {
				// 1. No active subscription
				app.mockRepo.EXPECT().
					GetActiveByUserID(gomock.Any(), "user-123").
					Return(nil, domain.ErrSubscriptionNotFound)

				// 2. Plan found
				plan := &infrastructure.PlanView{
					ID:          1,
					Title:       "Premium Plan",
					PriceAmount: 10000,
					IsActive:    true,
				}
				app.mockPlanReader.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(plan, nil)

				// 3. First transaction: save pending
				mockTx1 := mocks.NewMockTx(app.ctrl)
				app.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(mockTx1, nil)

				app.mockRepo.EXPECT().
					Save(gomock.Any(), mockTx1, gomock.Any()).
					DoAndReturn(func(_ context.Context, _ pgx.Tx, sub *domain.Subscription) (*domain.Subscription, error) {
						sub.SetID("uuid-123")
						return sub, nil
					})

				mockTx1.EXPECT().Commit(gomock.Any()).Return(nil)
				mockTx1.EXPECT().Rollback(gomock.Any()).Return(nil).AnyTimes()

				// 4. Payment gateway succeeds
				app.mockPayment.EXPECT().
					CreatePayment(gomock.Any(), "user-123", int64(10000), "Subscription plan: Premium Plan", gomock.Any()).
					Return("txn_456", "https://pay.example.com/456", nil)

				// 5. Second transaction: update transaction ID
				mockTx2 := mocks.NewMockTx(app.ctrl)
				app.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(mockTx2, nil)

				app.mockRepo.EXPECT().
					GetByID(gomock.Any(), "uuid-123").
					Return(&domain.Subscription{ID: "uuid-123"}, nil)

				app.mockRepo.EXPECT().
					Save(gomock.Any(), mockTx2, gomock.Any()).
					Return(&domain.Subscription{ID: "uuid-123"}, nil)

				mockTx2.EXPECT().Commit(gomock.Any()).Return(nil)
				mockTx2.EXPECT().Rollback(gomock.Any()).Return(nil).AnyTimes()

				// --- Cache invalidation expectations ---
				app.mockCache.EXPECT().
					Delete(gomock.Any(), cache.BuildUserStatusKey("user-123")).
					Return(nil)
				app.mockCache.EXPECT().
					Delete(gomock.Any(), cache.BuildAdminGetKey("uuid-123")).
					Return(nil)
				app.mockCache.EXPECT().
					DeletePattern(gomock.Any(), cache.KeyPatternAdminListAll).
					Return(nil)
			},
			expectedStatus: fiber.StatusCreated,
			expectedCode:   "",
			checkResponse: func(t *testing.T, resp map[string]interface{}) {
				data := resp["data"].(map[string]interface{})
				assert.Equal(t, "txn_456", data["transaction_id"])
				assert.Equal(t, "https://pay.example.com/456", data["redirect_url"])
			},
		},
		{
			name:           "error – missing user_id (unauthorized)",
			userID:         "",
			body:           `{"plan_id": 1}`,
			setupMocks:     func(app *testSubscriptionApp) {},
			expectedStatus: fiber.StatusForbidden,
			expectedCode:   "UNAUTHORIZED",
			checkResponse:  nil,
		},
		{
			name:           "error – invalid request body",
			userID:         "user-123",
			body:           `{"plan_id": 1`, // malformed JSON
			setupMocks:     func(app *testSubscriptionApp) {},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   "INVALID_REQUEST_BODY",
			checkResponse:  nil,
		},
		{
			name:   "error – user already has active subscription",
			userID: "user-123",
			body:   `{"plan_id": 1}`,
			setupMocks: func(app *testSubscriptionApp) {
				existing, _ := domain.NewSubscription("user-123", 1, true)
				existing.SetID("existing-uuid")
				app.mockRepo.EXPECT().
					GetActiveByUserID(gomock.Any(), "user-123").
					Return(existing, nil)
			},
			expectedStatus: fiber.StatusConflict,
			expectedCode:   "ACTIVE_SUBSCRIPTION_EXISTS",
			checkResponse:  nil,
		},
		{
			name:   "error – plan not found",
			userID: "user-123",
			body:   `{"plan_id": 999}`,
			setupMocks: func(app *testSubscriptionApp) {
				app.mockRepo.EXPECT().
					GetActiveByUserID(gomock.Any(), "user-123").
					Return(nil, domain.ErrSubscriptionNotFound)

				app.mockPlanReader.EXPECT().
					GetByID(gomock.Any(), int64(999)).
					Return(nil, domain.ErrPlanNotFound)
			},
			expectedStatus: fiber.StatusNotFound,
			expectedCode:   "PLAN_NOT_FOUND",
			checkResponse:  nil,
		},
		{
			name:   "error – plan is inactive",
			userID: "user-123",
			body:   `{"plan_id": 1}`,
			setupMocks: func(app *testSubscriptionApp) {
				plan := &infrastructure.PlanView{
					ID:       1,
					Title:    "Inactive Plan",
					IsActive: false,
				}
				app.mockRepo.EXPECT().
					GetActiveByUserID(gomock.Any(), "user-123").
					Return(nil, domain.ErrSubscriptionNotFound)

				app.mockPlanReader.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(plan, nil)
			},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   "PLAN_INACTIVE_OR_DELETED",
			checkResponse:  nil,
		},
		{
			name:   "error – GetActiveByUserID returns generic database error",
			userID: "user-123",
			body:   `{"plan_id": 1}`,
			setupMocks: func(app *testSubscriptionApp) {
				app.mockRepo.EXPECT().
					GetActiveByUserID(gomock.Any(), "user-123").
					Return(nil, errors.New("db connection lost"))
			},
			expectedStatus: fiber.StatusInternalServerError,
			expectedCode:   "INTERNAL_SERVER_ERROR",
			checkResponse:  nil,
		},
		{
			name:   "error – payment gateway fails and mark subscription failed succeeds",
			userID: "user-123",
			body:   `{"plan_id": 1}`,
			setupMocks: func(app *testSubscriptionApp) {
				// 1. No active subscription
				app.mockRepo.EXPECT().
					GetActiveByUserID(gomock.Any(), "user-123").
					Return(nil, domain.ErrSubscriptionNotFound)

				// 2. Plan found
				plan := &infrastructure.PlanView{
					ID:          1,
					Title:       "Premium Plan",
					PriceAmount: 10000,
					IsActive:    true,
				}
				app.mockPlanReader.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(plan, nil)

				// 3. First transaction: save pending
				mockTx1 := mocks.NewMockTx(app.ctrl)
				app.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(mockTx1, nil)

				app.mockRepo.EXPECT().
					Save(gomock.Any(), mockTx1, gomock.Any()).
					DoAndReturn(func(_ context.Context, _ pgx.Tx, sub *domain.Subscription) (*domain.Subscription, error) {
						sub.SetID("uuid-123")
						return sub, nil
					})

				mockTx1.EXPECT().Commit(gomock.Any()).Return(nil)
				mockTx1.EXPECT().Rollback(gomock.Any()).Return(nil).AnyTimes()

				// 4. Payment fails
				app.mockPayment.EXPECT().
					CreatePayment(gomock.Any(), "user-123", int64(10000), "Subscription plan: Premium Plan", gomock.Any()).
					Return("", "", errors.New("payment service unavailable"))

				// 5. markSubscriptionFailed: second transaction
				mockTx2 := mocks.NewMockTx(app.ctrl)
				app.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(mockTx2, nil)

				app.mockRepo.EXPECT().
					GetByID(gomock.Any(), "uuid-123").
					Return(&domain.Subscription{ID: "uuid-123", Status: domain.StatusPending}, nil)

				app.mockRepo.EXPECT().
					Save(gomock.Any(), mockTx2, gomock.Any()).
					Return(&domain.Subscription{ID: "uuid-123"}, nil)

				app.mockEventPub.EXPECT().
					PublishSubscriptionEvents(gomock.Any(), mockTx2, gomock.Any()).
					Return(nil)

				mockTx2.EXPECT().Commit(gomock.Any()).Return(nil)
				mockTx2.EXPECT().Rollback(gomock.Any()).Return(nil).AnyTimes()
			},
			expectedStatus: fiber.StatusInternalServerError,
			expectedCode:   "INTERNAL_SERVER_ERROR",
			checkResponse:  nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := newTestSubscriptionAppForPurchase(t, tt.userID)
			defer app.ctrl.Finish()

			tt.setupMocks(app)

			req := httptest.NewRequest("POST", "/api/v1/subscriptions/purchase", strings.NewReader(tt.body))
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

// newTestSubscriptionAppForGetStatus creates a test app with the GetStatus route.
func newTestSubscriptionAppForGetStatus(t *testing.T, userID string) *testSubscriptionApp {
	ctrl := gomock.NewController(t)

	mockCache := cacheMocks.NewMockCache(ctrl)
	mockRepo := mocks.NewMockRepository(ctrl)
	mockPlanReader := mocks.NewMockPlanReader(ctrl)

	discardLogger := slog.New(slog.NewTextHandler(io.Discard, nil))

	// Real GetSubscriptionStatusHandler with mocked dependencies.
	getStatusHandler := subQueries.NewGetSubscriptionStatusHandler(
		mockRepo, // order: repo first, then planReader (as per the actual constructor)
		mockPlanReader,
		mockCache,
		discardLogger,
	)

	// Other handlers are nil.
	httpHandler := NewHTTPHandler(
		nil, // listPlansHandler
		nil, // purchaseHandler
		getStatusHandler,
		nil,
		nil,
		nil,
		nil, // adminCreateHandler
		nil, // adminGetHandler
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
	app.Get("/api/v1/subscriptions/status", httpHandler.GetStatus)

	return &testSubscriptionApp{
		App:            app,
		ctrl:           ctrl,
		mockRepo:       mockRepo,
		mockPlanReader: mockPlanReader,
		mockCache:      mockCache,
		httpHandler:    httpHandler,
	}
}

func TestHTTPHandler_GetStatus(t *testing.T) {
	tests := []struct {
		name           string
		userID         string
		setupMocks     func(*testSubscriptionApp)
		expectedStatus int
		expectedCode   string
		checkResponse  func(*testing.T, map[string]interface{})
	}{
		{
			name:   "success – user has active subscription",
			userID: "user-123",
			setupMocks: func(app *testSubscriptionApp) {
				sub, _ := domain.NewSubscription("user-123", 1, true)
				sub.SetID("sub-uuid")
				sub.Status = domain.StatusActive
				sub.StartDate = time.Now().Add(-10 * 24 * time.Hour)
				sub.EndDate = time.Now().Add(5 * 24 * time.Hour)
				sub.PaymentAmount = 10000
				sub.AutoRenewEnabled = true

				plan := &infrastructure.PlanView{
					ID:    1,
					Title: "Premium Plan",
				}

				key := cache.BuildUserStatusKey("user-123")
				// Cache miss
				app.mockCache.EXPECT().
					Get(gomock.Any(), key).
					Return("", nil)
				// Repo fetch
				app.mockRepo.EXPECT().
					GetLatestByUserID(gomock.Any(), "user-123").
					Return(sub, nil)
				app.mockPlanReader.EXPECT().
					GetByID(gomock.Any(), sub.PlanID).
					Return(plan, nil)
				// Cache set
				app.mockCache.EXPECT().
					Set(gomock.Any(), key, gomock.Any(), cache.TTLStatus).
					Return(nil)
			},
			expectedStatus: fiber.StatusOK,
			expectedCode:   "",
			checkResponse: func(t *testing.T, resp map[string]interface{}) {
				data := resp["data"].(map[string]interface{})
				assert.Equal(t, true, data["has_subscription"])
				assert.Equal(t, "sub-uuid", data["id"])
				assert.Equal(t, "active", data["status"])
				assert.Equal(t, "Premium Plan", data["plan_title"])
				assert.Equal(t, true, data["auto_renew_enabled"])
				assert.Equal(t, float64(10000), data["payment_amount"])
				daysRemaining, ok := data["days_remaining"].(float64)
				assert.True(t, ok)
				assert.GreaterOrEqual(t, daysRemaining, float64(4))
				assert.LessOrEqual(t, daysRemaining, float64(5))
			},
		},
		{
			name:   "success – user has no subscription (returns nil from GetLatest)",
			userID: "user-456",
			setupMocks: func(app *testSubscriptionApp) {
				key := cache.BuildUserStatusKey("user-456")
				app.mockCache.EXPECT().
					Get(gomock.Any(), key).
					Return("", nil)
				app.mockRepo.EXPECT().
					GetLatestByUserID(gomock.Any(), "user-456").
					Return(nil, nil)
				// No cache set because there is no subscription.
			},
			expectedStatus: fiber.StatusOK,
			expectedCode:   "",
			checkResponse: func(t *testing.T, resp map[string]interface{}) {
				data := resp["data"].(map[string]interface{})
				assert.Equal(t, false, data["has_subscription"])
				assert.Equal(t, "No active subscription", data["message"])
			},
		},
		{
			name:   "success – user has expired subscription",
			userID: "user-expired",
			setupMocks: func(app *testSubscriptionApp) {
				sub, _ := domain.NewSubscription("user-expired", 1, true)
				sub.SetID("sub-uuid")
				sub.Status = domain.StatusExpired
				sub.StartDate = time.Now().Add(-30 * 24 * time.Hour)
				sub.EndDate = time.Now().Add(-1 * 24 * time.Hour)
				sub.PlanID = 0 // avoid plan fetch

				key := cache.BuildUserStatusKey("user-expired")
				app.mockCache.EXPECT().
					Get(gomock.Any(), key).
					Return("", nil)
				app.mockRepo.EXPECT().
					GetLatestByUserID(gomock.Any(), "user-expired").
					Return(sub, nil)
				// Cache set with the expired subscription
				app.mockCache.EXPECT().
					Set(gomock.Any(), key, gomock.Any(), cache.TTLStatus).
					Return(nil)
			},
			expectedStatus: fiber.StatusOK,
			expectedCode:   "",
			checkResponse: func(t *testing.T, resp map[string]interface{}) {
				data := resp["data"].(map[string]interface{})
				assert.Equal(t, true, data["has_subscription"])
				assert.Equal(t, "sub-uuid", data["id"])
				assert.Equal(t, "expired", data["status"])
				assert.Equal(t, true, data["is_expired"])
				assert.Equal(t, false, data["is_active"])
				assert.Equal(t, "اشتراک شما منقضی شده است. لطفاً برای استفاده مجدد از امکانات ویژه، اشتراک خود را تمدید کنید.", data["message"])
			},
		},
		{
			name:           "error – missing user_id",
			userID:         "",
			setupMocks:     func(app *testSubscriptionApp) {},
			expectedStatus: fiber.StatusForbidden,
			expectedCode:   "UNAUTHORIZED",
			checkResponse:  nil,
		},
		{
			name:   "error – repository error",
			userID: "user-789",
			setupMocks: func(app *testSubscriptionApp) {
				key := cache.BuildUserStatusKey("user-789")
				app.mockCache.EXPECT().
					Get(gomock.Any(), key).
					Return("", nil)
				app.mockRepo.EXPECT().
					GetLatestByUserID(gomock.Any(), "user-789").
					Return(nil, errors.New("database connection lost"))
				// No cache set because error
			},
			expectedStatus: fiber.StatusInternalServerError,
			expectedCode:   "INTERNAL_SERVER_ERROR",
			checkResponse:  nil,
		},
		{
			name:   "error – plan not found (still returns subscription with empty plan title)",
			userID: "user-plan-missing",
			setupMocks: func(app *testSubscriptionApp) {
				sub, _ := domain.NewSubscription("user-plan-missing", 99, true)
				sub.SetID("sub-uuid")
				sub.Status = domain.StatusActive
				sub.StartDate = time.Now().Add(-10 * 24 * time.Hour)
				sub.EndDate = time.Now().Add(5 * 24 * time.Hour)

				key := cache.BuildUserStatusKey("user-plan-missing")
				app.mockCache.EXPECT().
					Get(gomock.Any(), key).
					Return("", nil)
				app.mockRepo.EXPECT().
					GetLatestByUserID(gomock.Any(), "user-plan-missing").
					Return(sub, nil)
				app.mockPlanReader.EXPECT().
					GetByID(gomock.Any(), sub.PlanID).
					Return(nil, domain.ErrPlanNotFound)
				// Cache set still happens because we have a subscription
				app.mockCache.EXPECT().
					Set(gomock.Any(), key, gomock.Any(), cache.TTLStatus).
					Return(nil)
			},
			expectedStatus: fiber.StatusOK,
			expectedCode:   "",
			checkResponse: func(t *testing.T, resp map[string]interface{}) {
				data := resp["data"].(map[string]interface{})
				assert.Equal(t, true, data["has_subscription"])
				assert.Equal(t, "sub-uuid", data["id"])
				assert.Equal(t, "active", data["status"])
				assert.Equal(t, "", data["plan_title"])
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := newTestSubscriptionAppForGetStatus(t, tt.userID)
			defer app.ctrl.Finish()

			tt.setupMocks(app)

			req := httptest.NewRequest("GET", "/api/v1/subscriptions/status", nil)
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

// ============================================
// CancelAutoRenew tests
// ============================================

// newTestSubscriptionAppForCancelAutoRenew creates a test app with the CancelAutoRenew route.
func newTestSubscriptionAppForCancelAutoRenew(t *testing.T, userID string) *testSubscriptionApp {
	ctrl := gomock.NewController(t)

	mockCache := cacheMocks.NewMockCache(ctrl)
	mockRepo := mocks.NewMockRepository(ctrl)
	mockEventPub := mocks.NewMockEventPublisher(ctrl)
	mockTxStarter := mocks.NewMockTransactionStarter(ctrl)

	discardLogger := slog.New(slog.NewTextHandler(io.Discard, nil))

	cancelAutoRenewHandler := subCommands.NewCancelAutoRenewHandler(
		mockRepo,
		mockEventPub,
		mockTxStarter,
		mockCache,
		discardLogger,
	)

	httpHandler := NewHTTPHandler(
		nil, // listPlansHandler
		nil, // purchaseHandler
		nil, // getStatusHandler
		cancelAutoRenewHandler,
		nil, // getStatusHandler
		nil, // enableAutoRenewHandler
		nil, // adminCreateHandler
		nil, // adminGetHandler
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
	app.Post("/api/v1/subscriptions/auto-renew/cancel", httpHandler.CancelAutoRenew)

	return &testSubscriptionApp{
		App:           app,
		ctrl:          ctrl,
		mockRepo:      mockRepo,
		mockEventPub:  mockEventPub,
		mockTxStarter: mockTxStarter,
		mockCache:     mockCache,
		httpHandler:   httpHandler,
	}
}

func TestHTTPHandler_CancelAutoRenew(t *testing.T) {
	tests := []struct {
		name           string
		userID         string
		setupMocks     func(*testSubscriptionApp)
		expectedStatus int
		expectedCode   string
		checkResponse  func(*testing.T, map[string]interface{})
	}{
		{
			name:   "success",
			userID: "user-123",
			setupMocks: func(app *testSubscriptionApp) {
				sub, _ := domain.NewSubscription("user-123", 1, true)
				sub.SetID("sub-uuid")
				sub.Status = domain.StatusActive
				sub.AutoRenewEnabled = true
				sub.PaymentAmount = 10000

				mockTx := mocks.NewMockTx(app.ctrl)
				app.mockRepo.EXPECT().
					GetActiveByUserID(gomock.Any(), "user-123").
					Return(sub, nil)

				app.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(mockTx, nil)

				app.mockRepo.EXPECT().
					Save(gomock.Any(), mockTx, gomock.Any()).
					DoAndReturn(func(_ context.Context, _ pgx.Tx, s *domain.Subscription) (*domain.Subscription, error) {
						assert.False(t, s.AutoRenewEnabled)
						return s, nil
					})

				app.mockEventPub.EXPECT().
					PublishSubscriptionEvents(gomock.Any(), mockTx, gomock.Any()).
					DoAndReturn(func(_ context.Context, _ pgx.Tx, events ...domain.DomainEvent) error {
						assert.Len(t, events, 1)
						assert.Equal(t, "subscription.auto_renewal_disabled", events[0].EventType())
						return nil
					})

				mockTx.EXPECT().Commit(gomock.Any()).Return(nil)
				mockTx.EXPECT().Rollback(gomock.Any()).Return(nil).AnyTimes()

				// --- Cache invalidation expectations ---
				app.mockCache.EXPECT().
					Delete(gomock.Any(), cache.BuildUserStatusKey("user-123")).
					Return(nil)
				app.mockCache.EXPECT().
					Delete(gomock.Any(), cache.BuildAdminGetKey("sub-uuid")).
					Return(nil)
				app.mockCache.EXPECT().
					DeletePattern(gomock.Any(), cache.KeyPatternAdminListAll).
					Return(nil)
			},
			expectedStatus: fiber.StatusOK,
			expectedCode:   "",
			checkResponse: func(t *testing.T, resp map[string]interface{}) {
				data := resp["data"].(map[string]interface{})
				assert.Equal(t, "sub-uuid", data["id"])
				assert.Equal(t, "active", data["status"])
				assert.Equal(t, false, data["auto_renew_enabled"])
			},
		},
		{
			name:           "error – missing user_id",
			userID:         "",
			setupMocks:     func(app *testSubscriptionApp) {},
			expectedStatus: fiber.StatusForbidden,
			expectedCode:   "UNAUTHORIZED",
			checkResponse:  nil,
		},
		{
			name:   "error – no active subscription",
			userID: "user-456",
			setupMocks: func(app *testSubscriptionApp) {
				app.mockRepo.EXPECT().
					GetActiveByUserID(gomock.Any(), "user-456").
					Return(nil, nil)
			},
			expectedStatus: fiber.StatusOK,
			expectedCode:   "NO_ACTIVE_SUBSCRIPTION",
			checkResponse:  nil,
		},
		{
			name:   "error – auto-renew already disabled",
			userID: "user-789",
			setupMocks: func(app *testSubscriptionApp) {
				sub, _ := domain.NewSubscription("user-789", 1, true)
				sub.SetID("sub-uuid")
				sub.Status = domain.StatusActive
				sub.AutoRenewEnabled = false

				app.mockRepo.EXPECT().
					GetActiveByUserID(gomock.Any(), "user-789").
					Return(sub, nil)
			},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   "AUTO_RENEW_ALREADY_DISABLED",
			checkResponse:  nil,
		},
		{
			name:   "error – repository error",
			userID: "user-error",
			setupMocks: func(app *testSubscriptionApp) {
				app.mockRepo.EXPECT().
					GetActiveByUserID(gomock.Any(), "user-error").
					Return(nil, errors.New("db error"))
			},
			expectedStatus: fiber.StatusInternalServerError,
			expectedCode:   "INTERNAL_SERVER_ERROR",
			checkResponse:  nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := newTestSubscriptionAppForCancelAutoRenew(t, tt.userID)
			defer app.ctrl.Finish()

			tt.setupMocks(app)

			req := httptest.NewRequest("POST", "/api/v1/subscriptions/auto-renew/cancel", nil)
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

// ============================================
// EnableAutoRenew tests
// ============================================

// newTestSubscriptionAppForEnableAutoRenew creates a test app with the EnableAutoRenew route.
func newTestSubscriptionAppForEnableAutoRenew(t *testing.T, userID string) *testSubscriptionApp {
	ctrl := gomock.NewController(t)

	mockCache := cacheMocks.NewMockCache(ctrl)
	mockRepo := mocks.NewMockRepository(ctrl)
	mockEventPub := mocks.NewMockEventPublisher(ctrl)
	mockTxStarter := mocks.NewMockTransactionStarter(ctrl)

	discardLogger := slog.New(slog.NewTextHandler(io.Discard, nil))

	enableAutoRenewHandler := subCommands.NewEnableAutoRenewHandler(
		mockRepo,
		mockEventPub,
		mockTxStarter,
		mockCache,
		discardLogger,
	)

	httpHandler := NewHTTPHandler(
		nil, // listPlansHandler
		nil, // purchaseHandler
		nil, // getStatusHandler
		nil, // cancelAutoRenewHandler
		enableAutoRenewHandler,
		nil, // adminCreateHandler
		nil, // adminGetHandler
		nil, // adminListHandler
		nil, // adminUpdateHandler
		nil, // adminUpdateHandler
		nil, // adminCancelHandler
		nil, // adminExtendHandler
	)

	app := fiber.New()
	app.Use(func(c fiber.Ctx) error {
		c.Locals("user_id", userID)
		return c.Next()
	})
	app.Post("/api/v1/subscriptions/auto-renew/enable", httpHandler.EnableAutoRenew)

	return &testSubscriptionApp{
		App:           app,
		ctrl:          ctrl,
		mockRepo:      mockRepo,
		mockEventPub:  mockEventPub,
		mockTxStarter: mockTxStarter,
		mockCache:     mockCache,
		httpHandler:   httpHandler,
	}
}

func TestHTTPHandler_EnableAutoRenew(t *testing.T) {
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
			name:   "success",
			userID: "user-123",
			body:   `{}`,
			setupMocks: func(app *testSubscriptionApp) {
				sub, _ := domain.NewSubscription("user-123", 1, false)
				sub.SetID("sub-uuid")
				sub.Status = domain.StatusActive
				sub.AutoRenewEnabled = false
				sub.PaymentAmount = 10000

				mockTx := mocks.NewMockTx(app.ctrl)
				app.mockRepo.EXPECT().
					GetActiveByUserID(gomock.Any(), "user-123").
					Return(sub, nil)

				app.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(mockTx, nil)

				app.mockRepo.EXPECT().
					Save(gomock.Any(), mockTx, gomock.Any()).
					DoAndReturn(func(_ context.Context, _ pgx.Tx, s *domain.Subscription) (*domain.Subscription, error) {
						assert.True(t, s.AutoRenewEnabled)
						return s, nil
					})

				// EnableAutoRenew does not emit events, so we don't expect event publish.
				mockTx.EXPECT().Commit(gomock.Any()).Return(nil)
				mockTx.EXPECT().Rollback(gomock.Any()).Return(nil).AnyTimes()

				// --- Cache invalidation expectations ---
				app.mockCache.EXPECT().
					Delete(gomock.Any(), cache.BuildUserStatusKey("user-123")).
					Return(nil)
				app.mockCache.EXPECT().
					Delete(gomock.Any(), cache.BuildAdminGetKey("sub-uuid")).
					Return(nil)
				app.mockCache.EXPECT().
					DeletePattern(gomock.Any(), cache.KeyPatternAdminListAll).
					Return(nil)
			},
			expectedStatus: fiber.StatusOK,
			expectedCode:   "",
			checkResponse: func(t *testing.T, resp map[string]interface{}) {
				data := resp["data"].(map[string]interface{})
				assert.Equal(t, "sub-uuid", data["id"])
				assert.Equal(t, "active", data["status"])
				assert.Equal(t, true, data["auto_renew_enabled"])
			},
		},
		{
			name:           "error – missing user_id",
			userID:         "",
			body:           `{}`,
			setupMocks:     func(app *testSubscriptionApp) {},
			expectedStatus: fiber.StatusForbidden,
			expectedCode:   "UNAUTHORIZED",
			checkResponse:  nil,
		},
		{
			name:           "error – invalid request body",
			userID:         "user-123",
			body:           `{invalid}`,
			setupMocks:     func(app *testSubscriptionApp) {},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   "INVALID_REQUEST_BODY",
			checkResponse:  nil,
		},
		{
			name:   "error – no active subscription",
			userID: "user-456",
			body:   `{}`,
			setupMocks: func(app *testSubscriptionApp) {
				app.mockRepo.EXPECT().
					GetActiveByUserID(gomock.Any(), "user-456").
					Return(nil, nil)
			},
			expectedStatus: fiber.StatusOK,
			expectedCode:   "NO_ACTIVE_SUBSCRIPTION",
			checkResponse:  nil,
		},
		{
			name:   "error – auto-renew already enabled",
			userID: "user-789",
			body:   `{}`,
			setupMocks: func(app *testSubscriptionApp) {
				sub, _ := domain.NewSubscription("user-789", 1, true)
				sub.SetID("sub-uuid")
				sub.Status = domain.StatusActive
				sub.AutoRenewEnabled = true

				app.mockRepo.EXPECT().
					GetActiveByUserID(gomock.Any(), "user-789").
					Return(sub, nil)
			},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   "AUTO_RENEW_ALREADY_ENABLED",
			checkResponse:  nil,
		},
		{
			name:   "error – repository error",
			userID: "user-error",
			body:   `{}`,
			setupMocks: func(app *testSubscriptionApp) {
				app.mockRepo.EXPECT().
					GetActiveByUserID(gomock.Any(), "user-error").
					Return(nil, errors.New("db error"))
			},
			expectedStatus: fiber.StatusInternalServerError,
			expectedCode:   "INTERNAL_SERVER_ERROR",
			checkResponse:  nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := newTestSubscriptionAppForEnableAutoRenew(t, tt.userID)
			defer app.ctrl.Finish()

			tt.setupMocks(app)

			req := httptest.NewRequest("POST", "/api/v1/subscriptions/auto-renew/enable", strings.NewReader(tt.body))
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

// ============================================
// Renew handler tests
// ============================================

// newTestSubscriptionAppForRenew creates a test app with the Renew route.
func newTestSubscriptionAppForRenew(t *testing.T, userID string) *testSubscriptionApp {
	ctrl := gomock.NewController(t)

	mockCache := cacheMocks.NewMockCache(ctrl)
	mockPlanReader := mocks.NewMockPlanReader(ctrl)
	mockRepo := mocks.NewMockRepository(ctrl)
	mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
	mockPayment := mocks.NewMockPaymentGateway(ctrl)
	mockEventPub := mocks.NewMockEventPublisher(ctrl)

	discardLogger := slog.New(slog.NewTextHandler(io.Discard, nil))

	renewHandler := subCommands.NewRenewSubscriptionHandler(
		mockPlanReader,
		mockRepo,
		mockTxStarter,
		mockPayment,
		mockEventPub,
		mockCache,
		discardLogger,
	)

	httpHandler := NewHTTPHandler(
		nil, // listPlansHandler
		nil, // purchaseHandler
		nil, // getStatusHandler
		nil, // cancelAutoRenewHandler
		nil, // enableAutoRenewHandler
		renewHandler,
		nil, // adminCreateHandler
		nil, // adminGetHandler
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
	app.Post("/api/v1/subscriptions/renew", httpHandler.Renew)

	return &testSubscriptionApp{
		App:            app,
		ctrl:           ctrl,
		mockPlanReader: mockPlanReader,
		mockRepo:       mockRepo,
		mockTxStarter:  mockTxStarter,
		mockPayment:    mockPayment,
		mockEventPub:   mockEventPub,
		mockCache:      mockCache,
		httpHandler:    httpHandler,
	}
}

func TestHTTPHandler_Renew(t *testing.T) {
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
			name:   "success – renew with current plan",
			userID: "user-123",
			body:   `{}`,
			setupMocks: func(app *testSubscriptionApp) {
				sub, _ := domain.NewSubscription("user-123", 1, true)
				sub.SetID("sub-uuid")
				sub.Status = domain.StatusActive
				sub.StartDate = time.Now().Add(-30 * 24 * time.Hour)
				sub.EndDate = time.Now().Add(5 * 24 * time.Hour)
				sub.PaymentAmount = 10000

				plan := &infrastructure.PlanView{
					ID:              1,
					Title:           "Premium Plan",
					PriceAmount:     10000,
					IsActive:        true,
					RenewalDiscount: 10,
				}

				app.mockRepo.EXPECT().
					GetActiveByUserID(gomock.Any(), "user-123").
					Return(sub, nil)

				app.mockPlanReader.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(plan, nil)

				mockTx := mocks.NewMockTx(app.ctrl)
				app.mockPayment.EXPECT().
					CreatePayment(gomock.Any(), "user-123", int64(9000), "Renewal of Premium Plan", gomock.Any()).
					Return("txn-123", "https://pay.example.com/123", nil)

				app.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(mockTx, nil)

				app.mockRepo.EXPECT().
					Save(gomock.Any(), mockTx, gomock.Any()).
					Return(sub, nil)

				mockTx.EXPECT().Commit(gomock.Any()).Return(nil)
				mockTx.EXPECT().Rollback(gomock.Any()).Return(nil).AnyTimes()

				// --- Cache invalidation expectations ---
				app.mockCache.EXPECT().
					Delete(gomock.Any(), cache.BuildUserStatusKey("user-123")).
					Return(nil)
				app.mockCache.EXPECT().
					Delete(gomock.Any(), cache.BuildAdminGetKey("sub-uuid")).
					Return(nil)
				app.mockCache.EXPECT().
					DeletePattern(gomock.Any(), cache.KeyPatternAdminListAll).
					Return(nil)
			},
			expectedStatus: fiber.StatusOK,
			expectedCode:   "",
			checkResponse: func(t *testing.T, resp map[string]interface{}) {
				data := resp["data"].(map[string]interface{})
				assert.Equal(t, "txn-123", data["transaction_id"])
				assert.Equal(t, "https://pay.example.com/123", data["redirect_url"])
			},
		},
		{
			name:   "success – renew with different plan",
			userID: "user-123",
			body:   `{"plan_id": 2}`,
			setupMocks: func(app *testSubscriptionApp) {
				sub, _ := domain.NewSubscription("user-123", 1, true)
				sub.SetID("sub-uuid")
				sub.Status = domain.StatusActive
				sub.StartDate = time.Now().Add(-30 * 24 * time.Hour)
				sub.EndDate = time.Now().Add(5 * 24 * time.Hour)

				plan2 := &infrastructure.PlanView{
					ID:              2,
					Title:           "Pro Plan",
					PriceAmount:     15000,
					IsActive:        true,
					RenewalDiscount: 15,
				}

				app.mockRepo.EXPECT().
					GetActiveByUserID(gomock.Any(), "user-123").
					Return(sub, nil)

				app.mockPlanReader.EXPECT().
					GetByID(gomock.Any(), int64(2)).
					Return(plan2, nil)

				mockTx := mocks.NewMockTx(app.ctrl)
				app.mockPayment.EXPECT().
					CreatePayment(gomock.Any(), "user-123", int64(12750), "Renewal of Pro Plan", gomock.Any()).
					Return("txn-456", "https://pay.example.com/456", nil)

				app.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(mockTx, nil)

				app.mockRepo.EXPECT().
					Save(gomock.Any(), mockTx, gomock.Any()).
					Return(sub, nil)

				mockTx.EXPECT().Commit(gomock.Any()).Return(nil)
				mockTx.EXPECT().Rollback(gomock.Any()).Return(nil).AnyTimes()

				// --- Cache invalidation expectations ---
				app.mockCache.EXPECT().
					Delete(gomock.Any(), cache.BuildUserStatusKey("user-123")).
					Return(nil)
				app.mockCache.EXPECT().
					Delete(gomock.Any(), cache.BuildAdminGetKey("sub-uuid")).
					Return(nil)
				app.mockCache.EXPECT().
					DeletePattern(gomock.Any(), cache.KeyPatternAdminListAll).
					Return(nil)
			},
			expectedStatus: fiber.StatusOK,
			expectedCode:   "",
			checkResponse: func(t *testing.T, resp map[string]interface{}) {
				data := resp["data"].(map[string]interface{})
				assert.Equal(t, "txn-456", data["transaction_id"])
				assert.Equal(t, "https://pay.example.com/456", data["redirect_url"])
			},
		},
		{
			name:   "error – missing user_id",
			userID: "",
			body:   `{}`,
			setupMocks: func(app *testSubscriptionApp) {
				// No mocks expected
			},
			expectedStatus: fiber.StatusForbidden,
			expectedCode:   "UNAUTHORIZED",
			checkResponse:  nil,
		},
		{
			name:   "error – invalid request body",
			userID: "user-123",
			body:   `{invalid}`,
			setupMocks: func(app *testSubscriptionApp) {
				// No mocks expected
			},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   "INVALID_REQUEST_BODY",
			checkResponse:  nil,
		},
		{
			name:   "error – no active subscription",
			userID: "user-456",
			body:   `{}`,
			setupMocks: func(app *testSubscriptionApp) {
				app.mockRepo.EXPECT().
					GetActiveByUserID(gomock.Any(), "user-456").
					Return(nil, nil)
			},
			expectedStatus: fiber.StatusOK,
			expectedCode:   "NO_ACTIVE_SUBSCRIPTION",
			checkResponse:  nil,
		},
		{
			name:   "error – plan not found",
			userID: "user-789",
			body:   `{"plan_id": 999}`,
			setupMocks: func(app *testSubscriptionApp) {
				sub, _ := domain.NewSubscription("user-789", 1, true)
				sub.SetID("sub-uuid")
				sub.Status = domain.StatusActive
				sub.StartDate = time.Now().Add(-30 * 24 * time.Hour)
				sub.EndDate = time.Now().Add(5 * 24 * time.Hour)

				app.mockRepo.EXPECT().
					GetActiveByUserID(gomock.Any(), "user-789").
					Return(sub, nil)

				app.mockPlanReader.EXPECT().
					GetByID(gomock.Any(), int64(999)).
					Return(nil, planDomain.ErrPlanNotFound)
			},
			expectedStatus: fiber.StatusNotFound,
			expectedCode:   "PLAN_NOT_FOUND",
			checkResponse:  nil,
		},
		{
			name:   "error – plan inactive",
			userID: "user-101",
			body:   `{}`,
			setupMocks: func(app *testSubscriptionApp) {
				sub, _ := domain.NewSubscription("user-101", 1, true)
				sub.SetID("sub-uuid")
				sub.Status = domain.StatusActive
				sub.StartDate = time.Now().Add(-30 * 24 * time.Hour)
				sub.EndDate = time.Now().Add(5 * 24 * time.Hour)

				plan := &infrastructure.PlanView{
					ID:          1,
					Title:       "Inactive Plan",
					PriceAmount: 10000,
					IsActive:    false,
				}

				app.mockRepo.EXPECT().
					GetActiveByUserID(gomock.Any(), "user-101").
					Return(sub, nil)

				app.mockPlanReader.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(plan, nil)
			},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   "PLAN_INACTIVE_OR_DELETED",
			checkResponse:  nil,
		},
		{
			name:   "error – payment gateway fails",
			userID: "user-102",
			body:   `{}`,
			setupMocks: func(app *testSubscriptionApp) {
				sub, _ := domain.NewSubscription("user-102", 1, true)
				sub.SetID("sub-uuid")
				sub.Status = domain.StatusActive
				sub.StartDate = time.Now().Add(-30 * 24 * time.Hour)
				sub.EndDate = time.Now().Add(5 * 24 * time.Hour)

				plan := &infrastructure.PlanView{
					ID:          1,
					Title:       "Premium Plan",
					PriceAmount: 10000,
					IsActive:    true,
				}

				app.mockRepo.EXPECT().
					GetActiveByUserID(gomock.Any(), "user-102").
					Return(sub, nil)

				app.mockPlanReader.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(plan, nil)

				app.mockPayment.EXPECT().
					CreatePayment(gomock.Any(), "user-102", int64(10000), "Renewal of Premium Plan", gomock.Any()).
					Return("", "", errors.New("payment service unavailable"))
			},
			expectedStatus: fiber.StatusInternalServerError,
			expectedCode:   "INTERNAL_SERVER_ERROR",
			checkResponse:  nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := newTestSubscriptionAppForRenew(t, tt.userID)
			defer app.ctrl.Finish()

			tt.setupMocks(app)

			req := httptest.NewRequest("POST", "/api/v1/subscriptions/renew", strings.NewReader(tt.body))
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

// newTestSubscriptionAppForCancel creates a test app with the CancelSubscription route.
func newTestSubscriptionAppForCancel(t *testing.T, userID string) *testSubscriptionApp {
	ctrl := gomock.NewController(t)

	mockCache := cacheMocks.NewMockCache(ctrl)
	mockRepo := mocks.NewMockRepository(ctrl)
	mockEventPub := mocks.NewMockEventPublisher(ctrl)
	mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
	mockTx := mocks.NewMockTx(ctrl)

	discardLogger := slog.New(slog.NewTextHandler(io.Discard, nil))

	adminCancelHandler := subCommands.NewAdminCancelSubscriptionHandler(
		mockRepo,
		mockEventPub,
		mockTxStarter,
		mockCache,
		discardLogger,
	)

	httpHandler := NewHTTPHandler(
		nil, // listPlansHandler
		nil, // purchaseHandler
		nil, // getStatusHandler
		nil, // cancelAutoRenewHandler
		nil, // enableAutoRenewHandler
		nil, // renewHandler
		nil, // adminCreateHandler
		nil, // adminGetHandler
		nil, // adminListHandler
		nil, // adminUpdateHandler
		adminCancelHandler,
		nil, // adminExtendHandler
	)

	app := fiber.New()
	app.Use(func(c fiber.Ctx) error {
		c.Locals("user_id", userID)
		return c.Next()
	})
	app.Patch("/api/v1/admin/subscriptions/:id/cancel", httpHandler.CancelSubscription)

	return &testSubscriptionApp{
		App:           app,
		ctrl:          ctrl,
		mockRepo:      mockRepo,
		mockEventPub:  mockEventPub,
		mockTxStarter: mockTxStarter,
		mockTx:        mockTx,
		mockCache:     mockCache,
		httpHandler:   httpHandler,
	}
}

func TestHTTPHandler_CancelSubscription(t *testing.T) {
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

				app.mockRepo.EXPECT().
					GetByID(gomock.Any(), "550e8400-e29b-41d4-a716-446655440000").
					Return(sub, nil)

				app.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(app.mockTx, nil)

				app.mockRepo.EXPECT().
					Save(gomock.Any(), app.mockTx, gomock.Any()).
					DoAndReturn(func(_ context.Context, _ pgx.Tx, s *domain.Subscription) (*domain.Subscription, error) {
						assert.Equal(t, domain.StatusCancelled, s.Status)
						assert.NotNil(t, s.CancelledAt)
						return s, nil
					})

				app.mockEventPub.EXPECT().
					PublishSubscriptionEvents(gomock.Any(), app.mockTx, gomock.Any()).
					DoAndReturn(func(_ context.Context, _ pgx.Tx, events ...domain.DomainEvent) error {
						assert.Len(t, events, 1)
						assert.Equal(t, "subscription.cancelled", events[0].EventType())
						return nil
					})

				app.mockTx.EXPECT().Commit(gomock.Any()).Return(nil)
				app.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil).AnyTimes()

				// Cache invalidation expectations
				app.mockCache.EXPECT().
					Delete(gomock.Any(), cache.BuildUserStatusKey("user-456")).
					Return(nil)
				app.mockCache.EXPECT().
					Delete(gomock.Any(), cache.BuildAdminGetKey("550e8400-e29b-41d4-a716-446655440000")).
					Return(nil)
				app.mockCache.EXPECT().
					DeletePattern(gomock.Any(), cache.KeyPatternAdminListAll).
					Return(nil)
			},
			expectedStatus: fiber.StatusOK,
			expectedCode:   "",
			checkResponse: func(t *testing.T, resp map[string]interface{}) {
				data := resp["data"].(map[string]interface{})
				assert.Equal(t, "550e8400-e29b-41d4-a716-446655440000", data["id"])
				assert.Equal(t, "cancelled", data["status"])
				assert.NotNil(t, data["cancelled_at"])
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
			name:   "error – subscription not active",
			userID: "admin-123",
			subID:  "550e8400-e29b-41d4-a716-446655440000",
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
			name:   "error – BeginTx fails",
			userID: "admin-123",
			subID:  "550e8400-e29b-41d4-a716-446655440000",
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
					Return(sub, nil)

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
					Return(sub, nil)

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
			app := newTestSubscriptionAppForCancel(t, tt.userID)
			defer app.ctrl.Finish()

			tt.setupMocks(app)

			req := httptest.NewRequest("PATCH", "/api/v1/admin/subscriptions/"+tt.subID+"/cancel", nil)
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
