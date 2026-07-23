package interfaces

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http/httptest"
	"net/url"
	"strings"
	"subscription-service/internal/common/cache"
	cacheMocks "subscription-service/internal/common/mocks"
	planCommands "subscription-service/internal/plan/application/commands"
	planQueries "subscription-service/internal/plan/application/queries"
	appError "subscription-service/pkg/errors"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"subscription-service/internal/plan/application/mocks"
	"subscription-service/internal/plan/domain"
)

// testApp holds the Fiber app and all mocks for testing.
type testApp struct {
	*fiber.App
	ctrl          *gomock.Controller
	mockRepo      *mocks.MockRepository
	mockEventPub  *mocks.MockEventPublisher
	mockTxStarter *mocks.MockTransactionStarter
	mockTx        *mocks.MockTx
	httpHandler   *HTTPHandler
	mockCache     *cacheMocks.MockCache
}

// newTestApp creates a test application with mocked dependencies.
// It returns the app and a cleanup function that should be deferred.
func newTestApp(t *testing.T, userID string) *testApp {
	ctrl := gomock.NewController(t)

	mockCache := cacheMocks.NewMockCache(ctrl)
	mockRepo := mocks.NewMockRepository(ctrl)
	mockEventPub := mocks.NewMockEventPublisher(ctrl)
	mockTxStarter := mocks.NewMockTransactionStarter(ctrl)
	mockTx := mocks.NewMockTx(ctrl)

	// Discard logger to keep test output clean.
	discardLogger := slog.New(slog.NewTextHandler(io.Discard, nil))

	// Build application handlers with mocks.
	createHandler := planCommands.NewCreatePlanHandler(mockRepo, mockEventPub, mockTxStarter, mockCache, discardLogger)
	deactivateHandler := planCommands.NewDeactivatePlanHandler(mockRepo, mockEventPub, mockTxStarter, mockCache, discardLogger)
	getHandler := planQueries.NewGetPlanHandler(mockRepo, discardLogger)
	listHandler := planQueries.NewListPlansHandler(mockRepo, mockCache, discardLogger)
	getByTitleHandler := planQueries.NewGetPlanByTitleHandler(mockRepo, discardLogger)
	updateHandler := planCommands.NewUpdatePlanHandler(mockRepo, mockEventPub, mockTxStarter, mockCache, discardLogger)
	restoreHandler := planCommands.NewRestorePlanHandler(mockRepo, mockEventPub, mockTxStarter, mockCache, discardLogger)

	httpHandler := NewHTTPHandler(
		createHandler,
		deactivateHandler,
		getHandler,
		listHandler,
		getByTitleHandler,
		updateHandler,
		restoreHandler,
		discardLogger,
	)

	app := fiber.New()

	// Middleware to inject user_id into locals.
	app.Use(func(c fiber.Ctx) error {
		c.Locals("user_id", userID)
		return c.Next()
	})

	// Register routes manually (only the ones we test).
	app.Post("/api/v1/admin/plans", httpHandler.CreatePlan)
	app.Get("/api/v1/admin/plans", httpHandler.ListPlans)
	app.Get("/api/v1/admin/plans/by-title", httpHandler.GetPlanByTitle)
	app.Get("/api/v1/admin/plans/:id", httpHandler.GetPlan)
	app.Put("/api/v1/admin/plans/:id", httpHandler.UpdatePlan)
	app.Patch("/api/v1/admin/plans/:id/deactivate", httpHandler.DeactivatePlan)
	app.Patch("/api/v1/admin/plans/:id/restore", httpHandler.RestorePlan)

	return &testApp{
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

// Helper to create a valid plan for mocking.
func createValidPlan(t *testing.T, id int64, title string) *domain.Plan {
	money, err := domain.NewMoney(10000, "IRR")
	require.NoError(t, err)
	discount, err := domain.NewDiscountPercent(10)
	require.NoError(t, err)
	plan, err := domain.NewPlan(
		title,
		domain.PlanTypeYearly,
		money,
		[]string{"customer"},
		discount,
		true,
		"description",
		"admin-123",
	)
	require.NoError(t, err)
	plan.SetID(id)
	return plan
}

func TestCreatePlan_Success(t *testing.T) {
	test := newTestApp(t, "admin-123")
	defer test.ctrl.Finish()

	plan := createValidPlan(t, 1, "Premium Plan")

	// Expectations
	test.mockTxStarter.EXPECT().
		BeginTx(gomock.Any(), pgx.TxOptions{}).
		Return(test.mockTx, nil)

	test.mockRepo.EXPECT().
		Save(gomock.Any(), test.mockTx, gomock.Any()).
		Return(plan, nil)

	test.mockEventPub.EXPECT().
		PublishPlanEvents(gomock.Any(), test.mockTx, gomock.Any()).
		Return(nil)

	test.mockTx.EXPECT().Commit(gomock.Any()).Return(nil)
	test.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil).AnyTimes()

	// Cache invalidation: DeletePattern for plan list cache
	test.mockCache.EXPECT().
		DeletePattern(gomock.Any(), cache.KeyPatternPlanListAll).
		Return(nil)

	body := `{
		"title": "Premium Plan",
		"type": "yearly",
		"price_amount": 10000,
		"currency":"IRR",
		"allowed_roles": ["customer"],
		"renewal_discount": 10,
		"auto_renew_default": true,
		"description": "Best plan"
	}`
	req := httptest.NewRequest("POST", "/api/v1/admin/plans", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := test.App.Test(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, fiber.StatusOK, resp.StatusCode)

	var response map[string]interface{}
	err = json.NewDecoder(resp.Body).Decode(&response)
	require.NoError(t, err)

	data, ok := response["data"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, float64(1), data["id"])
	assert.Equal(t, "Premium Plan", data["title"])
}

func TestCreatePlan_MissingUserID(t *testing.T) {
	// Override the userID to empty to simulate missing user_id.
	test := newTestApp(t, "")
	defer test.ctrl.Finish()

	// No expectations on mocks because the handler should return early.

	body := `{"title":"Plan","type":"yearly","price_amount":100,"allowed_roles":["customer"]}`
	req := httptest.NewRequest("POST", "/api/v1/admin/plans", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := test.App.Test(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, fiber.StatusBadRequest, resp.StatusCode)

	var errResp map[string]interface{}
	err = json.NewDecoder(resp.Body).Decode(&errResp)
	require.NoError(t, err)
	assert.Equal(t, appError.ErrInvalidUserID, errResp["code"])
	assert.Contains(t, errResp["message"], "شناسه کاربر نامعتبر است")
}

func TestCreatePlan_InvalidJSON(t *testing.T) {
	test := newTestApp(t, "admin-123")
	defer test.ctrl.Finish()

	// No mocks expectations – handler will return before calling use case.

	// Malformed JSON (missing closing brace)
	body := `{"title":"Plan","type":"yearly","price_amount":100,"allowed_roles":["customer"]`
	req := httptest.NewRequest("POST", "/api/v1/admin/plans", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := test.App.Test(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, fiber.StatusBadRequest, resp.StatusCode)

	var errResp map[string]interface{}
	err = json.NewDecoder(resp.Body).Decode(&errResp)
	require.NoError(t, err)
	assert.Equal(t, appError.ErrInvalidRequestBody, errResp["code"])
}

// Test domain validation errors that happen before repository interactions.
func TestCreatePlan_DomainValidationErrors(t *testing.T) {
	tests := []struct {
		name           string
		body           string
		expectedStatus int
		expectedCode   string
	}{
		{
			name:           "empty title",
			body:           `{"title":"","type":"yearly","price_amount":100,"allowed_roles":["customer"]}`,
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   appError.ErrPlanTitleEmpty,
		},
		{
			name:           "invalid plan type",
			body:           `{"title":"Plan","type":"quarterly","price_amount":100,"allowed_roles":["customer"]}`,
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   appError.ErrInvalidPlanTyPE, // The handler returns a generic validation error for invalid type because it's parsed in application layer.
		},
		{
			name:           "zero price",
			body:           `{"title":"Plan","type":"yearly","price_amount":0,"allowed_roles":["customer"]}`,
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   appError.ErrInvalidPrice,
		},
		{
			name:           "no allowed roles",
			body:           `{"title":"Plan","type":"yearly","price_amount":100,"allowed_roles":[]}`,
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   appError.ErrNoRoleSelected,
		},
		{
			name:           "invalid discount percent (out of range)",
			body:           `{"title":"Plan","type":"yearly","price_amount":100,"allowed_roles":["customer"],"renewal_discount":150}`,
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   appError.ErrInvalidDiscountPercent,
		},
		{
			name:           "title too short",
			body:           `{"title":"ab","type":"yearly","price_amount":100,"allowed_roles":["customer"]}`,
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   appError.ErrPlanTitleTooShort,
		},
		{
			name:           "title too long",
			body:           `{"title":"` + strings.Repeat("a", 101) + `","type":"yearly","price_amount":100,"allowed_roles":["customer"]}`,
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   appError.ErrPlanTitleTooLong,
		},
		{
			name:           "invalid role",
			body:           `{"title":"Plan","type":"yearly","price_amount":100,"allowed_roles":["invalid"]}`,
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   appError.ErrInvalidRole,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			test := newTestApp(t, "admin-123")
			defer test.ctrl.Finish()

			// No repository interactions expected because domain validation fails before Save.
			req := httptest.NewRequest("POST", "/api/v1/admin/plans", strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")

			resp, err := test.App.Test(req)
			require.NoError(t, err)
			defer resp.Body.Close()

			assert.Equal(t, tt.expectedStatus, resp.StatusCode)

			var errResp map[string]interface{}
			err = json.NewDecoder(resp.Body).Decode(&errResp)
			require.NoError(t, err)
			assert.Equal(t, tt.expectedCode, errResp["code"])
		})
	}
}

func TestCreatePlan_RepositoryError_DuplicateTitle(t *testing.T) {
	test := newTestApp(t, "admin-123")
	defer test.ctrl.Finish()

	// Simulate duplicate title error from repository Save.
	test.mockTxStarter.EXPECT().
		BeginTx(gomock.Any(), pgx.TxOptions{}).
		Return(test.mockTx, nil)

	test.mockRepo.EXPECT().
		Save(gomock.Any(), test.mockTx, gomock.Any()).
		Return(nil, domain.ErrDuplicatePlanTitle)

	test.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil)

	body := `{"title":"Existing","type":"yearly","price_amount":100,"allowed_roles":["customer"]}`
	req := httptest.NewRequest("POST", "/api/v1/admin/plans", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := test.App.Test(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, fiber.StatusConflict, resp.StatusCode)

	var errResp map[string]interface{}
	err = json.NewDecoder(resp.Body).Decode(&errResp)
	require.NoError(t, err)
	assert.Equal(t, appError.ErrDuplicatePlanTitle, errResp["code"])
	assert.Contains(t, errResp["message"], "قبلاً برای پکیج دیگری استفاده شده است")
}

func TestCreatePlan_TransactionError_BeginTxFails(t *testing.T) {
	test := newTestApp(t, "admin-123")
	defer test.ctrl.Finish()

	test.mockTxStarter.EXPECT().
		BeginTx(gomock.Any(), pgx.TxOptions{}).
		Return(nil, errors.New("connection failed"))

	// No further expectations; handler returns error.

	body := `{"title":"Plan","type":"yearly","price_amount":100,"allowed_roles":["customer"]}`
	req := httptest.NewRequest("POST", "/api/v1/admin/plans", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := test.App.Test(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	// Since the error is not a domain error, handleError maps it to 500.
	assert.Equal(t, fiber.StatusInternalServerError, resp.StatusCode)

	var errResp map[string]interface{}
	err = json.NewDecoder(resp.Body).Decode(&errResp)
	require.NoError(t, err)
	assert.Equal(t, appError.ErrInternalServerError, errResp["code"])
}

func TestCreatePlan_EventPublishFails(t *testing.T) {
	test := newTestApp(t, "admin-123")
	defer test.ctrl.Finish()

	plan := createValidPlan(t, 1, "Plan")

	test.mockTxStarter.EXPECT().
		BeginTx(gomock.Any(), pgx.TxOptions{}).
		Return(test.mockTx, nil)

	test.mockRepo.EXPECT().
		Save(gomock.Any(), test.mockTx, gomock.Any()).
		Return(plan, nil)

	test.mockEventPub.EXPECT().
		PublishPlanEvents(gomock.Any(), test.mockTx, gomock.Any()).
		Return(errors.New("outbox save failed"))

	test.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil)

	body := `{"title":"Plan","type":"yearly","price_amount":100,"allowed_roles":["customer"]}`
	req := httptest.NewRequest("POST", "/api/v1/admin/plans", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := test.App.Test(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, fiber.StatusInternalServerError, resp.StatusCode)

	var errResp map[string]interface{}
	err = json.NewDecoder(resp.Body).Decode(&errResp)
	require.NoError(t, err)
	assert.Equal(t, appError.ErrInternalServerError, errResp["code"])
}

func TestCreatePlan_CommitFails(t *testing.T) {
	test := newTestApp(t, "admin-123")
	defer test.ctrl.Finish()

	plan := createValidPlan(t, 1, "Plan")

	test.mockTxStarter.EXPECT().
		BeginTx(gomock.Any(), pgx.TxOptions{}).
		Return(test.mockTx, nil)

	test.mockRepo.EXPECT().
		Save(gomock.Any(), test.mockTx, gomock.Any()).
		Return(plan, nil)

	test.mockEventPub.EXPECT().
		PublishPlanEvents(gomock.Any(), test.mockTx, gomock.Any()).
		Return(nil)

	test.mockTx.EXPECT().Commit(gomock.Any()).Return(errors.New("commit failed"))
	test.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil)

	body := `{"title":"Plan","type":"yearly","price_amount":100,"allowed_roles":["customer"]}`
	req := httptest.NewRequest("POST", "/api/v1/admin/plans", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := test.App.Test(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, fiber.StatusInternalServerError, resp.StatusCode)

	var errResp map[string]interface{}
	err = json.NewDecoder(resp.Body).Decode(&errResp)
	require.NoError(t, err)
	assert.Equal(t, appError.ErrInternalServerError, errResp["code"])
}

func TestCreatePlan_Success_CacheFails(t *testing.T) {
	test := newTestApp(t, "admin-123")
	defer test.ctrl.Finish()

	plan := createValidPlan(t, 1, "Premium Plan")

	test.mockTxStarter.EXPECT().
		BeginTx(gomock.Any(), pgx.TxOptions{}).
		Return(test.mockTx, nil)

	test.mockRepo.EXPECT().
		Save(gomock.Any(), test.mockTx, gomock.Any()).
		Return(plan, nil)

	test.mockEventPub.EXPECT().
		PublishPlanEvents(gomock.Any(), test.mockTx, gomock.Any()).
		Return(nil)

	test.mockTx.EXPECT().Commit(gomock.Any()).Return(nil)
	test.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil).AnyTimes()

	// Cache invalidation fails – handler should still return success
	test.mockCache.EXPECT().
		DeletePattern(gomock.Any(), cache.KeyPatternPlanListAll).
		Return(errors.New("redis error"))

	body := `{
		"title": "Premium Plan",
		"type": "yearly",
		"price_amount": 10000,
		"currency":"IRR",
		"allowed_roles": ["customer"],
		"renewal_discount": 10,
		"auto_renew_default": true,
		"description": "Best plan"
	}`
	req := httptest.NewRequest("POST", "/api/v1/admin/plans", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := test.App.Test(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, fiber.StatusOK, resp.StatusCode)

	var response map[string]interface{}
	err = json.NewDecoder(resp.Body).Decode(&response)
	require.NoError(t, err)
	data, ok := response["data"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, float64(1), data["id"])
}

// ---------- ListPlans tests ----------
func TestListPlans(t *testing.T) {
	tests := []struct {
		name           string
		role           string // query param
		setupMocks     func(*mocks.MockRepository, *cacheMocks.MockCache)
		expectedStatus int
		expectedCount  int
	}{
		{
			name: "success without role",
			role: "",
			setupMocks: func(mockRepo *mocks.MockRepository, mockCache *cacheMocks.MockCache) {
				plans := []*domain.Plan{
					{ID: 1, Title: "Plan A"},
					{ID: 2, Title: "Plan B"},
				}
				// Cache miss
				mockCache.EXPECT().
					Get(gomock.Any(), gomock.Any()).
					Return("", nil)
				mockRepo.EXPECT().
					ListAll(gomock.Any()).
					Return(plans, nil)
				// Cache set
				mockCache.EXPECT().
					Set(gomock.Any(), gomock.Any(), gomock.Any(), cache.TTLPlanList).
					Return(nil)
			},
			expectedStatus: fiber.StatusOK,
			expectedCount:  2,
		},
		{
			name: "success with role filter",
			role: "customer",
			setupMocks: func(mockRepo *mocks.MockRepository, mockCache *cacheMocks.MockCache) {
				plans := []*domain.Plan{
					{ID: 1, Title: "Plan A"},
				}
				mockCache.EXPECT().
					Get(gomock.Any(), gomock.Any()).
					Return("", nil)
				mockRepo.EXPECT().
					ListByRoles(gomock.Any(), []string{"customer"}).
					Return(plans, nil)
				mockCache.EXPECT().
					Set(gomock.Any(), gomock.Any(), gomock.Any(), cache.TTLPlanList).
					Return(nil)
			},
			expectedStatus: fiber.StatusOK,
			expectedCount:  1,
		},
		{
			name: "empty list",
			role: "",
			setupMocks: func(mockRepo *mocks.MockRepository, mockCache *cacheMocks.MockCache) {
				mockCache.EXPECT().
					Get(gomock.Any(), gomock.Any()).
					Return("", nil)
				mockRepo.EXPECT().
					ListAll(gomock.Any()).
					Return([]*domain.Plan{}, nil)
				mockCache.EXPECT().
					Set(gomock.Any(), gomock.Any(), gomock.Any(), cache.TTLPlanList).
					Return(nil)
			},
			expectedStatus: fiber.StatusOK,
			expectedCount:  0,
		},
		{
			name: "repository error",
			role: "",
			setupMocks: func(mockRepo *mocks.MockRepository, mockCache *cacheMocks.MockCache) {
				mockCache.EXPECT().
					Get(gomock.Any(), gomock.Any()).
					Return("", nil)
				mockRepo.EXPECT().
					ListAll(gomock.Any()).
					Return(nil, errors.New("db connection lost"))
				// No cache.Set expected because of error
			},
			expectedStatus: fiber.StatusInternalServerError,
			expectedCount:  0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			test := newTestApp(t, "admin-123")
			defer test.ctrl.Finish()

			tt.setupMocks(test.mockRepo, test.mockCache)

			url := "/api/v1/admin/plans"
			if tt.role != "" {
				url += "?role=" + tt.role
			}
			req := httptest.NewRequest("GET", url, nil)
			resp, err := test.App.Test(req)
			require.NoError(t, err)
			defer resp.Body.Close()

			assert.Equal(t, tt.expectedStatus, resp.StatusCode)

			if tt.expectedStatus == fiber.StatusOK {
				var response map[string]interface{}
				err = json.NewDecoder(resp.Body).Decode(&response)
				require.NoError(t, err)

				data, ok := response["data"].([]interface{})
				require.True(t, ok)
				assert.Len(t, data, tt.expectedCount)
			} else {
				var errResp map[string]interface{}
				err = json.NewDecoder(resp.Body).Decode(&errResp)
				require.NoError(t, err)
				assert.Equal(t, appError.ErrInternalServerError, errResp["code"])
			}
		})
	}
}

// ---------- GetPlan tests ----------
func TestGetPlan(t *testing.T) {
	tests := []struct {
		name           string
		idParam        string
		setupMocks     func(*mocks.MockRepository)
		expectedStatus int
		expectedPlanID int64
	}{
		{
			name:    "success",
			idParam: "1",
			setupMocks: func(mockRepo *mocks.MockRepository) {
				plan := createValidPlan(t, 1, "Plan A")
				mockRepo.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(plan, nil)
			},
			expectedStatus: fiber.StatusOK,
			expectedPlanID: 1,
		},
		{
			name:    "invalid id (non-numeric)",
			idParam: "abc",
			setupMocks: func(mockRepo *mocks.MockRepository) {
				// No calls expected
			},
			expectedStatus: fiber.StatusBadRequest,
			expectedPlanID: 0,
		},
		{
			name:    "invalid id (zero)",
			idParam: "0",
			setupMocks: func(mockRepo *mocks.MockRepository) {
				// No calls expected
			},
			expectedStatus: fiber.StatusBadRequest,
			expectedPlanID: 0,
		},
		{
			name:    "invalid id (negative)",
			idParam: "-5",
			setupMocks: func(mockRepo *mocks.MockRepository) {
				// No calls expected
			},
			expectedStatus: fiber.StatusBadRequest,
			expectedPlanID: 0,
		},
		{
			name:    "plan not found",
			idParam: "999",
			setupMocks: func(mockRepo *mocks.MockRepository) {
				mockRepo.EXPECT().
					GetByID(gomock.Any(), int64(999)).
					Return(nil, domain.ErrPlanNotFound)
			},
			expectedStatus: fiber.StatusNotFound,
			expectedPlanID: 0,
		},
		{
			name:    "repository error",
			idParam: "2",
			setupMocks: func(mockRepo *mocks.MockRepository) {
				mockRepo.EXPECT().
					GetByID(gomock.Any(), int64(2)).
					Return(nil, errors.New("db connection lost"))
			},
			expectedStatus: fiber.StatusInternalServerError,
			expectedPlanID: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			test := newTestApp(t, "admin-123")
			defer test.ctrl.Finish()

			tt.setupMocks(test.mockRepo)

			url := "/api/v1/admin/plans/" + tt.idParam
			req := httptest.NewRequest("GET", url, nil)
			resp, err := test.App.Test(req)
			require.NoError(t, err)
			defer resp.Body.Close()

			assert.Equal(t, tt.expectedStatus, resp.StatusCode)

			if tt.expectedStatus == fiber.StatusOK {
				var response map[string]interface{}
				err = json.NewDecoder(resp.Body).Decode(&response)
				require.NoError(t, err)

				data, ok := response["data"].(map[string]interface{})
				require.True(t, ok)
				assert.Equal(t, float64(tt.expectedPlanID), data["id"])
				assert.Equal(t, "IRR", data["currency"])
			} else {
				// Error response
				var errResp map[string]interface{}
				err = json.NewDecoder(resp.Body).Decode(&errResp)
				require.NoError(t, err)
				// We can check error codes for known errors
				switch tt.name {
				case "invalid id (non-numeric)", "invalid id (zero)", "invalid id (negative)":
					assert.Equal(t, appError.ErrInvalidPlanID, errResp["code"])
				case "plan not found":
					assert.Equal(t, appError.ErrPlanNotFound, errResp["code"])
				default:
					assert.Equal(t, appError.ErrInternalServerError, errResp["code"])
				}
			}
		})
	}
}

// ---------- GetPlanByTitle tests ----------
func TestGetPlanByTitle(t *testing.T) {
	tests := []struct {
		name           string
		titleQuery     string // query param value
		setupMocks     func(*mocks.MockRepository)
		expectedStatus int
		expectedPlanID int64
		expectedError  string // optional error code check
	}{
		{
			name:       "success",
			titleQuery: "Plan A",
			setupMocks: func(mockRepo *mocks.MockRepository) {
				plan := createValidPlan(t, 1, "Plan A")
				mockRepo.EXPECT().
					GetByTitle(gomock.Any(), "plan a").
					Return(plan, nil)
			},
			expectedStatus: fiber.StatusOK,
			expectedPlanID: 1,
		},
		{
			name:           "missing title query",
			titleQuery:     "",
			setupMocks:     func(mockRepo *mocks.MockRepository) {},
			expectedStatus: fiber.StatusBadRequest,
			expectedPlanID: 0,
			expectedError:  appError.ErrMissingTitle,
		},
		{
			name:       "plan not found",
			titleQuery: "NonExistent",
			setupMocks: func(mockRepo *mocks.MockRepository) {
				mockRepo.EXPECT().
					GetByTitle(gomock.Any(), "nonexistent").
					Return(nil, domain.ErrPlanNotFound)
			},
			expectedStatus: fiber.StatusNotFound,
			expectedPlanID: 0,
			expectedError:  appError.ErrPlanNotFound,
		},
		{
			name:       "repository error",
			titleQuery: "Plan B",
			setupMocks: func(mockRepo *mocks.MockRepository) {
				mockRepo.EXPECT().
					GetByTitle(gomock.Any(), "plan b").
					Return(nil, errors.New("db connection lost"))
			},
			expectedStatus: fiber.StatusInternalServerError,
			expectedPlanID: 0,
			expectedError:  appError.ErrInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			test := newTestApp(t, "admin-123")
			defer test.ctrl.Finish()

			tt.setupMocks(test.mockRepo)

			query := url.Values{}
			if tt.titleQuery != "" {
				query.Set("title", tt.titleQuery)
			}
			fullURL := "/api/v1/admin/plans/by-title"
			if len(query) > 0 {
				fullURL += "?" + query.Encode()
			}
			req := httptest.NewRequest("GET", fullURL, nil)

			resp, err := test.App.Test(req)
			require.NoError(t, err)
			defer resp.Body.Close()

			assert.Equal(t, tt.expectedStatus, resp.StatusCode)

			if tt.expectedStatus == fiber.StatusOK {
				var response map[string]interface{}
				err = json.NewDecoder(resp.Body).Decode(&response)
				require.NoError(t, err)

				data, ok := response["data"].(map[string]interface{})
				require.True(t, ok)
				assert.Equal(t, float64(tt.expectedPlanID), data["id"])
				assert.Equal(t, tt.titleQuery, data["title"])
				assert.Equal(t, "IRR", data["currency"])
			} else {
				var errResp map[string]interface{}
				err = json.NewDecoder(resp.Body).Decode(&errResp)
				require.NoError(t, err)
				assert.Equal(t, tt.expectedError, errResp["code"])
			}
		})
	}
}

// ---------- UpdatePlan tests ----------
func TestUpdatePlan(t *testing.T) {
	// Helper to create a valid existing plan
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

	validBody := `{
        "title": "Updated Plan",
        "type": "yearly",
        "price_amount": 20000,
        "allowed_roles": ["customer", "seller_real"],
        "renewal_discount": 15,
        "auto_renew_default": false,
        "description": "Updated description"
    }`

	tests := []struct {
		name           string
		idParam        string
		body           string
		userID         string
		setupMocks     func(*testApp)
		expectedStatus int
		expectedCode   string
		checkResponse  func(*testing.T, map[string]interface{})
	}{
		{
			name:    "success",
			idParam: "1",
			body:    validBody,
			userID:  "admin-123",
			setupMocks: func(test *testApp) {
				existing := createExistingPlan(t)
				test.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(test.mockTx, nil)
				test.mockRepo.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(existing, nil)
				test.mockRepo.EXPECT().
					Save(gomock.Any(), test.mockTx, gomock.Any()).
					DoAndReturn(func(_ context.Context, _ pgx.Tx, plan *domain.Plan) (*domain.Plan, error) {
						plan.SetID(1)
						return plan, nil
					})
				test.mockEventPub.EXPECT().
					PublishPlanEvents(gomock.Any(), test.mockTx, gomock.Any()).
					Return(nil)
				test.mockTx.EXPECT().Commit(gomock.Any()).Return(nil)
				test.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil).AnyTimes()
				// --- Cache invalidation expectation ---
				test.mockCache.EXPECT().
					DeletePattern(gomock.Any(), cache.KeyPatternPlanListAll).
					Return(nil)
			},
			expectedStatus: fiber.StatusOK,
			expectedCode:   "",
			checkResponse: func(t *testing.T, resp map[string]interface{}) {
				data, ok := resp["data"].(map[string]interface{})
				require.True(t, ok)
				assert.Equal(t, "Updated Plan", data["title"])
				assert.Equal(t, "yearly", data["type"])
				assert.Equal(t, float64(20000), data["price_amount"])
				assert.Equal(t, float64(15), data["renewal_discount"])
				assert.Equal(t, false, data["auto_renew_default"])
				assert.Equal(t, "Updated description", data["description"])
				assert.Equal(t, []interface{}{"customer", "seller_real"}, data["allowed_roles"])
				assert.Equal(t, "IRR", data["currency"])
			},
		},
		{
			name:    "success – cache invalidation fails",
			idParam: "1",
			body:    validBody,
			userID:  "admin-123",
			setupMocks: func(test *testApp) {
				existing := createExistingPlan(t)
				test.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(test.mockTx, nil)
				test.mockRepo.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(existing, nil)
				test.mockRepo.EXPECT().
					Save(gomock.Any(), test.mockTx, gomock.Any()).
					DoAndReturn(func(_ context.Context, _ pgx.Tx, plan *domain.Plan) (*domain.Plan, error) {
						plan.SetID(1)
						return plan, nil
					})
				test.mockEventPub.EXPECT().
					PublishPlanEvents(gomock.Any(), test.mockTx, gomock.Any()).
					Return(nil)
				test.mockTx.EXPECT().Commit(gomock.Any()).Return(nil)
				test.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil).AnyTimes()
				// Cache invalidation fails – handler should still return success
				test.mockCache.EXPECT().
					DeletePattern(gomock.Any(), cache.KeyPatternPlanListAll).
					Return(errors.New("redis error"))
			},
			expectedStatus: fiber.StatusOK,
			expectedCode:   "",
			checkResponse: func(t *testing.T, resp map[string]interface{}) {
				data, ok := resp["data"].(map[string]interface{})
				require.True(t, ok)
				assert.Equal(t, "Updated Plan", data["title"])
			},
		},
		{
			name:    "missing user_id",
			idParam: "1",
			body:    validBody,
			userID:  "",
			setupMocks: func(test *testApp) {
				// No mocks – handler returns early
			},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   appError.ErrInvalidUserID,
			checkResponse:  nil,
		},

		{
			name:    "invalid id (non-numeric)",
			idParam: "abc",
			body:    validBody,
			userID:  "admin-123",
			setupMocks: func(test *testApp) {
				// No mocks
			},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   appError.ErrInvalidPlanID,
			checkResponse:  nil,
		},
		{
			name:    "invalid id (zero)",
			idParam: "0",
			body:    validBody,
			userID:  "admin-123",
			setupMocks: func(test *testApp) {
				// No mocks
			},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   appError.ErrInvalidPlanID,
			checkResponse:  nil,
		},
		{
			name:    "invalid id (negative)",
			idParam: "-5",
			body:    validBody,
			userID:  "admin-123",
			setupMocks: func(test *testApp) {
				// No mocks
			},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   appError.ErrInvalidPlanID,
			checkResponse:  nil,
		},
		{
			name:    "invalid JSON body",
			idParam: "1",
			body:    `{"title":"Plan", "type":"yearly"`,
			userID:  "admin-123",
			setupMocks: func(test *testApp) {
				// No mocks
			},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   appError.ErrInvalidRequestBody,
			checkResponse:  nil,
		},
		// Domain validation errors that occur before transaction
		{
			name:    "validation error: invalid plan type",
			idParam: "1",
			body:    `{"title":"Plan", "type":"quarterly", "price_amount":100, "allowed_roles":["customer"]}`,
			userID:  "admin-123",
			setupMocks: func(test *testApp) {
				// No mocks – validation fails before transaction
			},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   appError.ErrInvalidPlanTyPE,
			checkResponse:  nil,
		},
		{
			name:    "validation error: zero price",
			idParam: "1",
			body:    `{"title":"Plan", "type":"yearly", "price_amount":0, "allowed_roles":["customer"]}`,
			userID:  "admin-123",
			setupMocks: func(test *testApp) {
				// No mocks – validation fails before transaction
			},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   appError.ErrInvalidPrice,
			checkResponse:  nil,
		},
		{
			name:    "validation error: invalid discount",
			idParam: "1",
			body:    `{"title":"Plan", "type":"yearly", "price_amount":100, "allowed_roles":["customer"], "renewal_discount":150}`,
			userID:  "admin-123",
			setupMocks: func(test *testApp) {
				// No mocks – validation fails before transaction
			},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   appError.ErrInvalidDiscountPercent,
			checkResponse:  nil,
		},
		// Domain validation errors that occur after transaction starts
		{
			name:    "validation error: empty title",
			idParam: "1",
			body:    `{"title":"", "type":"yearly", "price_amount":100, "allowed_roles":["customer"]}`,
			userID:  "admin-123",
			setupMocks: func(test *testApp) {
				existing := createExistingPlan(t)
				test.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(test.mockTx, nil)
				test.mockRepo.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(existing, nil)
				test.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil)
			},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   appError.ErrPlanTitleEmpty,
			checkResponse:  nil,
		},
		{
			name:    "validation error: no allowed roles",
			idParam: "1",
			body:    `{"title":"Plan", "type":"yearly", "price_amount":100, "allowed_roles":[]}`,
			userID:  "admin-123",
			setupMocks: func(test *testApp) {
				existing := createExistingPlan(t)
				test.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(test.mockTx, nil)
				test.mockRepo.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(existing, nil)
				test.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil)
			},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   appError.ErrNoRoleSelected,
			checkResponse:  nil,
		},
		{
			name:    "validation error: title too short",
			idParam: "1",
			body:    `{"title":"ab", "type":"yearly", "price_amount":100, "allowed_roles":["customer"]}`,
			userID:  "admin-123",
			setupMocks: func(test *testApp) {
				existing := createExistingPlan(t)
				test.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(test.mockTx, nil)
				test.mockRepo.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(existing, nil)
				test.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil)
			},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   appError.ErrPlanTitleTooShort,
			checkResponse:  nil,
		},
		{
			name:    "validation error: title too long",
			idParam: "1",
			body:    `{"title":"` + strings.Repeat("a", 101) + `", "type":"yearly", "price_amount":100, "allowed_roles":["customer"]}`,
			userID:  "admin-123",
			setupMocks: func(test *testApp) {
				existing := createExistingPlan(t)
				test.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(test.mockTx, nil)
				test.mockRepo.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(existing, nil)
				test.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil)
			},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   appError.ErrPlanTitleTooLong,
			checkResponse:  nil,
		},
		{
			name:    "validation error: invalid role",
			idParam: "1",
			body:    `{"title":"Plan", "type":"yearly", "price_amount":100, "allowed_roles":["invalid"]}`,
			userID:  "admin-123",
			setupMocks: func(test *testApp) {
				existing := createExistingPlan(t)
				test.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(test.mockTx, nil)
				test.mockRepo.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(existing, nil)
				test.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil)
			},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   appError.ErrInvalidRole,
			checkResponse:  nil,
		},
		{
			name:    "plan not found",
			idParam: "999",
			body:    validBody,
			userID:  "admin-123",
			setupMocks: func(test *testApp) {
				test.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(test.mockTx, nil)
				test.mockRepo.EXPECT().
					GetByID(gomock.Any(), int64(999)).
					Return(nil, domain.ErrPlanNotFound)
				test.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil)
			},
			expectedStatus: fiber.StatusNotFound,
			expectedCode:   appError.ErrPlanNotFound,
			checkResponse:  nil,
		},
		{
			name:    "plan is inactive (domain update fails)",
			idParam: "1",
			body:    validBody,
			userID:  "admin-123",
			setupMocks: func(test *testApp) {
				existing := createExistingPlan(t)
				existing.IsActive = false
				test.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(test.mockTx, nil)
				test.mockRepo.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(existing, nil)
				test.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil)
			},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   appError.ErrPlanNotActivated,
			checkResponse:  nil,
		},
		{
			name:    "duplicate title (Save returns domain error)",
			idParam: "1",
			body:    validBody,
			userID:  "admin-123",
			setupMocks: func(test *testApp) {
				existing := createExistingPlan(t)
				test.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(test.mockTx, nil)
				test.mockRepo.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(existing, nil)
				test.mockRepo.EXPECT().
					Save(gomock.Any(), test.mockTx, gomock.Any()).
					Return(nil, domain.ErrDuplicatePlanTitle)
				test.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil)
			},
			expectedStatus: fiber.StatusConflict,
			expectedCode:   appError.ErrDuplicatePlanTitle,
			checkResponse:  nil,
		},
		{
			name:    "transaction begin fails",
			idParam: "1",
			body:    validBody,
			userID:  "admin-123",
			setupMocks: func(test *testApp) {
				test.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(nil, errors.New("connection failed"))
			},
			expectedStatus: fiber.StatusInternalServerError,
			expectedCode:   appError.ErrInternalServerError,
			checkResponse:  nil,
		},
		{
			name:    "Save fails (db error)",
			idParam: "1",
			body:    validBody,
			userID:  "admin-123",
			setupMocks: func(test *testApp) {
				existing := createExistingPlan(t)
				test.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(test.mockTx, nil)
				test.mockRepo.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(existing, nil)
				test.mockRepo.EXPECT().
					Save(gomock.Any(), test.mockTx, gomock.Any()).
					Return(nil, errors.New("db error"))
				test.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil)
			},
			expectedStatus: fiber.StatusInternalServerError,
			expectedCode:   appError.ErrInternalServerError,
			checkResponse:  nil,
		},
		{
			name:    "event publish fails",
			idParam: "1",
			body:    validBody,
			userID:  "admin-123",
			setupMocks: func(test *testApp) {
				existing := createExistingPlan(t)
				test.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(test.mockTx, nil)
				test.mockRepo.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(existing, nil)
				test.mockRepo.EXPECT().
					Save(gomock.Any(), test.mockTx, gomock.Any()).
					DoAndReturn(func(_ context.Context, _ pgx.Tx, plan *domain.Plan) (*domain.Plan, error) {
						plan.SetID(1)
						return plan, nil
					})
				test.mockEventPub.EXPECT().
					PublishPlanEvents(gomock.Any(), test.mockTx, gomock.Any()).
					Return(errors.New("outbox save failed"))
				test.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil)
			},
			expectedStatus: fiber.StatusInternalServerError,
			expectedCode:   appError.ErrInternalServerError,
			checkResponse:  nil,
		},
		{
			name:    "commit fails",
			idParam: "1",
			body:    validBody,
			userID:  "admin-123",
			setupMocks: func(test *testApp) {
				existing := createExistingPlan(t)
				test.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(test.mockTx, nil)
				test.mockRepo.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(existing, nil)
				test.mockRepo.EXPECT().
					Save(gomock.Any(), test.mockTx, gomock.Any()).
					DoAndReturn(func(_ context.Context, _ pgx.Tx, plan *domain.Plan) (*domain.Plan, error) {
						plan.SetID(1)
						return plan, nil
					})
				test.mockEventPub.EXPECT().
					PublishPlanEvents(gomock.Any(), test.mockTx, gomock.Any()).
					Return(nil)
				test.mockTx.EXPECT().Commit(gomock.Any()).Return(errors.New("commit failed"))
				test.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil)
			},
			expectedStatus: fiber.StatusInternalServerError,
			expectedCode:   appError.ErrInternalServerError,
			checkResponse:  nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			test := newTestApp(t, tt.userID)
			defer test.ctrl.Finish()

			tt.setupMocks(test)

			url := "/api/v1/admin/plans/" + tt.idParam
			req := httptest.NewRequest("PUT", url, strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")

			resp, err := test.App.Test(req)
			require.NoError(t, err)
			defer resp.Body.Close()

			assert.Equal(t, tt.expectedStatus, resp.StatusCode)

			if tt.expectedStatus == fiber.StatusOK {
				var response map[string]interface{}
				err = json.NewDecoder(resp.Body).Decode(&response)
				require.NoError(t, err)
				if tt.checkResponse != nil {
					tt.checkResponse(t, response)
				}
			} else {
				var errResp map[string]interface{}
				err = json.NewDecoder(resp.Body).Decode(&errResp)
				require.NoError(t, err)
				assert.Equal(t, tt.expectedCode, errResp["code"])
			}
		})
	}
}

// ---------- DeactivatePlan tests ----------
func TestDeactivatePlan(t *testing.T) {
	// Helper to create a valid active plan
	createActivePlan := func(t *testing.T) *domain.Plan {
		money, err := domain.NewMoney(10000, "IRR")
		require.NoError(t, err)
		discount, err := domain.NewDiscountPercent(10)
		require.NoError(t, err)
		plan, err := domain.NewPlan(
			"Active Plan",
			domain.PlanTypeMonthly,
			money,
			[]string{"customer"},
			discount,
			true,
			"description",
			"admin-123",
		)
		require.NoError(t, err)
		plan.SetID(1)
		plan.IsActive = true
		return plan
	}

	tests := []struct {
		name           string
		idParam        string
		body           string
		userID         string
		setupMocks     func(*testApp)
		expectedStatus int
		expectedCode   string
		checkResponse  func(*testing.T, map[string]interface{})
	}{
		{
			name:    "success without reason",
			idParam: "1",
			body:    `{}`,
			userID:  "admin-456",
			setupMocks: func(test *testApp) {
				plan := createActivePlan(t)
				test.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(test.mockTx, nil)
				test.mockRepo.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(plan, nil)
				test.mockRepo.EXPECT().
					Save(gomock.Any(), test.mockTx, gomock.Any()).
					DoAndReturn(func(_ context.Context, _ pgx.Tx, p *domain.Plan) (*domain.Plan, error) {
						assert.False(t, p.IsActive)
						assert.Equal(t, "admin-456", p.UpdatedBy)
						return p, nil
					})
				test.mockEventPub.EXPECT().
					PublishPlanEvents(gomock.Any(), test.mockTx, gomock.Any()).
					Return(nil)
				test.mockTx.EXPECT().Commit(gomock.Any()).Return(nil)
				test.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil).AnyTimes()
				// --- Cache invalidation expectation ---
				test.mockCache.EXPECT().
					DeletePattern(gomock.Any(), cache.KeyPatternPlanListAll).
					Return(nil)
			},
			expectedStatus: fiber.StatusOK,
			expectedCode:   "",
			checkResponse: func(t *testing.T, resp map[string]interface{}) {
				data, ok := resp["data"].(map[string]interface{})
				require.True(t, ok)
				assert.Equal(t, false, data["is_active"])
				assert.Equal(t, "Active Plan", data["title"])
				assert.Equal(t, "IRR", data["currency"])
			},
		},
		{
			name:    "success with reason",
			idParam: "1",
			body:    `{"reason": "No longer needed"}`,
			userID:  "admin-456",
			setupMocks: func(test *testApp) {
				plan := createActivePlan(t)
				test.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(test.mockTx, nil)
				test.mockRepo.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(plan, nil)
				test.mockRepo.EXPECT().
					Save(gomock.Any(), test.mockTx, gomock.Any()).
					DoAndReturn(func(_ context.Context, _ pgx.Tx, p *domain.Plan) (*domain.Plan, error) {
						assert.False(t, p.IsActive)
						assert.Equal(t, "admin-456", p.UpdatedBy)
						return p, nil
					})
				test.mockEventPub.EXPECT().
					PublishPlanEvents(gomock.Any(), test.mockTx, gomock.Any()).
					Return(nil)
				test.mockTx.EXPECT().Commit(gomock.Any()).Return(nil)
				test.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil).AnyTimes()
				// --- Cache invalidation expectation ---
				test.mockCache.EXPECT().
					DeletePattern(gomock.Any(), cache.KeyPatternPlanListAll).
					Return(nil)
			},
			expectedStatus: fiber.StatusOK,
			expectedCode:   "",
			checkResponse: func(t *testing.T, resp map[string]interface{}) {
				data, ok := resp["data"].(map[string]interface{})
				require.True(t, ok)
				assert.Equal(t, false, data["is_active"])
				assert.Equal(t, "Active Plan", data["title"])
				assert.Equal(t, "IRR", data["currency"])
			},
		},
		{
			name:    "success – cache invalidation fails",
			idParam: "1",
			body:    `{}`,
			userID:  "admin-456",
			setupMocks: func(test *testApp) {
				plan := createActivePlan(t)
				test.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(test.mockTx, nil)
				test.mockRepo.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(plan, nil)
				test.mockRepo.EXPECT().
					Save(gomock.Any(), test.mockTx, gomock.Any()).
					Return(plan, nil)
				test.mockEventPub.EXPECT().
					PublishPlanEvents(gomock.Any(), test.mockTx, gomock.Any()).
					Return(nil)
				test.mockTx.EXPECT().Commit(gomock.Any()).Return(nil)
				test.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil).AnyTimes()
				// Cache invalidation fails – handler should still return success
				test.mockCache.EXPECT().
					DeletePattern(gomock.Any(), cache.KeyPatternPlanListAll).
					Return(errors.New("redis error"))
			},
			expectedStatus: fiber.StatusOK,
			expectedCode:   "",
			checkResponse: func(t *testing.T, resp map[string]interface{}) {
				data, ok := resp["data"].(map[string]interface{})
				require.True(t, ok)
				assert.Equal(t, false, data["is_active"])
			},
		},
		// --- Error cases (unchanged) ---
		{
			name:    "missing user_id",
			idParam: "1",
			body:    `{}`,
			userID:  "",
			setupMocks: func(test *testApp) {
				// No mocks
			},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   appError.ErrInvalidUserID,
			checkResponse:  nil,
		},
		{
			name:    "invalid id (non-numeric)",
			idParam: "abc",
			body:    `{}`,
			userID:  "admin-456",
			setupMocks: func(test *testApp) {
				// No mocks
			},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   appError.ErrInvalidPlanID,
			checkResponse:  nil,
		},
		{
			name:    "invalid id (zero)",
			idParam: "0",
			body:    `{}`,
			userID:  "admin-456",
			setupMocks: func(test *testApp) {
				// No mocks
			},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   appError.ErrInvalidPlanID,
			checkResponse:  nil,
		},
		{
			name:    "invalid id (negative)",
			idParam: "-5",
			body:    `{}`,
			userID:  "admin-456",
			setupMocks: func(test *testApp) {
				// No mocks
			},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   appError.ErrInvalidPlanID,
			checkResponse:  nil,
		},
		{
			name:    "plan not found",
			idParam: "999",
			body:    `{}`,
			userID:  "admin-456",
			setupMocks: func(test *testApp) {
				test.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(test.mockTx, nil)
				test.mockRepo.EXPECT().
					GetByID(gomock.Any(), int64(999)).
					Return(nil, domain.ErrPlanNotFound)
				test.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil)
			},
			expectedStatus: fiber.StatusNotFound,
			expectedCode:   appError.ErrPlanNotFound,
			checkResponse:  nil,
		},
		{
			name:    "plan already deactivated",
			idParam: "1",
			body:    `{}`,
			userID:  "admin-456",
			setupMocks: func(test *testApp) {
				plan := createActivePlan(t)
				plan.IsActive = false
				test.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(test.mockTx, nil)
				test.mockRepo.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(plan, nil)
				test.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil)
			},
			expectedStatus: fiber.StatusConflict,
			expectedCode:   appError.ErrPlanAlreadyDeactivated,
			checkResponse:  nil,
		},
		{
			name:    "transaction begin fails",
			idParam: "1",
			body:    `{}`,
			userID:  "admin-456",
			setupMocks: func(test *testApp) {
				test.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(nil, errors.New("connection failed"))
			},
			expectedStatus: fiber.StatusInternalServerError,
			expectedCode:   appError.ErrInternalServerError,
			checkResponse:  nil,
		},
		{
			name:    "Save fails (db error)",
			idParam: "1",
			body:    `{}`,
			userID:  "admin-456",
			setupMocks: func(test *testApp) {
				plan := createActivePlan(t)
				test.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(test.mockTx, nil)
				test.mockRepo.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(plan, nil)
				test.mockRepo.EXPECT().
					Save(gomock.Any(), test.mockTx, gomock.Any()).
					Return(nil, errors.New("db error"))
				test.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil)
			},
			expectedStatus: fiber.StatusInternalServerError,
			expectedCode:   appError.ErrInternalServerError,
			checkResponse:  nil,
		},
		{
			name:    "event publish fails",
			idParam: "1",
			body:    `{}`,
			userID:  "admin-456",
			setupMocks: func(test *testApp) {
				plan := createActivePlan(t)
				test.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(test.mockTx, nil)
				test.mockRepo.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(plan, nil)
				test.mockRepo.EXPECT().
					Save(gomock.Any(), test.mockTx, gomock.Any()).
					Return(plan, nil)
				test.mockEventPub.EXPECT().
					PublishPlanEvents(gomock.Any(), test.mockTx, gomock.Any()).
					Return(errors.New("outbox save failed"))
				test.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil)
			},
			expectedStatus: fiber.StatusInternalServerError,
			expectedCode:   appError.ErrInternalServerError,
			checkResponse:  nil,
		},
		{
			name:    "commit fails",
			idParam: "1",
			body:    `{}`,
			userID:  "admin-456",
			setupMocks: func(test *testApp) {
				plan := createActivePlan(t)
				test.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(test.mockTx, nil)
				test.mockRepo.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(plan, nil)
				test.mockRepo.EXPECT().
					Save(gomock.Any(), test.mockTx, gomock.Any()).
					Return(plan, nil)
				test.mockEventPub.EXPECT().
					PublishPlanEvents(gomock.Any(), test.mockTx, gomock.Any()).
					Return(nil)
				test.mockTx.EXPECT().Commit(gomock.Any()).Return(errors.New("commit failed"))
				test.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil)
			},
			expectedStatus: fiber.StatusInternalServerError,
			expectedCode:   appError.ErrInternalServerError,
			checkResponse:  nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			test := newTestApp(t, tt.userID)
			defer test.ctrl.Finish()

			tt.setupMocks(test)

			url := "/api/v1/admin/plans/" + tt.idParam + "/deactivate"
			req := httptest.NewRequest("PATCH", url, strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")

			resp, err := test.App.Test(req)
			require.NoError(t, err)
			defer resp.Body.Close()

			assert.Equal(t, tt.expectedStatus, resp.StatusCode)

			if tt.expectedStatus == fiber.StatusOK {
				var response map[string]interface{}
				err = json.NewDecoder(resp.Body).Decode(&response)
				require.NoError(t, err)
				if tt.checkResponse != nil {
					tt.checkResponse(t, response)
				}
			} else {
				var errResp map[string]interface{}
				err = json.NewDecoder(resp.Body).Decode(&errResp)
				require.NoError(t, err)
				assert.Equal(t, tt.expectedCode, errResp["code"])
			}
		})
	}
}

// ---------- RestorePlan tests ----------
func TestRestorePlan(t *testing.T) {
	// Helper to create a valid inactive (soft-deleted) plan
	createDeletedPlan := func(t *testing.T) *domain.Plan {
		money, err := domain.NewMoney(10000, "IRR")
		require.NoError(t, err)
		discount, err := domain.NewDiscountPercent(10)
		require.NoError(t, err)
		plan, err := domain.NewPlan(
			"Deleted Plan",
			domain.PlanTypeMonthly,
			money,
			[]string{"customer"},
			discount,
			true,
			"description",
			"admin-123",
		)
		require.NoError(t, err)
		plan.SetID(1)
		plan.IsActive = false
		now := time.Now()
		plan.DeletedAt = &now
		plan.DeletedBy = "deleter"
		return plan
	}

	tests := []struct {
		name           string
		idParam        string
		userID         string
		setupMocks     func(*testApp)
		expectedStatus int
		expectedCode   string
		checkResponse  func(*testing.T, map[string]interface{})
	}{
		{
			name:    "success",
			idParam: "1",
			userID:  "admin-456",
			setupMocks: func(test *testApp) {
				deletedPlan := createDeletedPlan(t)
				test.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(test.mockTx, nil)
				test.mockRepo.EXPECT().
					Restore(gomock.Any(), int64(1)).
					Return(nil)
				test.mockRepo.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(deletedPlan, nil)
				test.mockRepo.EXPECT().
					Save(gomock.Any(), test.mockTx, gomock.Any()).
					DoAndReturn(func(_ context.Context, _ pgx.Tx, p *domain.Plan) (*domain.Plan, error) {
						assert.True(t, p.IsActive)
						assert.Nil(t, p.DeletedAt)
						assert.Empty(t, p.DeletedBy)
						assert.Equal(t, "admin-456", p.UpdatedBy)
						return p, nil
					})
				test.mockEventPub.EXPECT().
					PublishPlanEvents(gomock.Any(), test.mockTx, gomock.Any()).
					Return(nil)
				test.mockTx.EXPECT().Commit(gomock.Any()).Return(nil)
				test.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil).AnyTimes()
				// --- Cache invalidation expectation ---
				test.mockCache.EXPECT().
					DeletePattern(gomock.Any(), cache.KeyPatternPlanListAll).
					Return(nil)
			},
			expectedStatus: fiber.StatusOK,
			expectedCode:   "",
			checkResponse: func(t *testing.T, resp map[string]interface{}) {
				data, ok := resp["data"].(map[string]interface{})
				require.True(t, ok)
				assert.Equal(t, true, data["is_active"])
				assert.Equal(t, "Deleted Plan", data["title"])
				assert.Equal(t, "IRR", data["currency"])
			},
		},
		{
			name:    "success – cache invalidation fails",
			idParam: "1",
			userID:  "admin-456",
			setupMocks: func(test *testApp) {
				deletedPlan := createDeletedPlan(t)
				test.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(test.mockTx, nil)
				test.mockRepo.EXPECT().
					Restore(gomock.Any(), int64(1)).
					Return(nil)
				test.mockRepo.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(deletedPlan, nil)
				test.mockRepo.EXPECT().
					Save(gomock.Any(), test.mockTx, gomock.Any()).
					Return(deletedPlan, nil)
				test.mockEventPub.EXPECT().
					PublishPlanEvents(gomock.Any(), test.mockTx, gomock.Any()).
					Return(nil)
				test.mockTx.EXPECT().Commit(gomock.Any()).Return(nil)
				test.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil).AnyTimes()
				// Cache invalidation fails – handler should still return success
				test.mockCache.EXPECT().
					DeletePattern(gomock.Any(), cache.KeyPatternPlanListAll).
					Return(errors.New("redis error"))
			},
			expectedStatus: fiber.StatusOK,
			expectedCode:   "",
			checkResponse: func(t *testing.T, resp map[string]interface{}) {
				data, ok := resp["data"].(map[string]interface{})
				require.True(t, ok)
				assert.Equal(t, true, data["is_active"])
			},
		},
		{
			name:    "missing user_id",
			idParam: "1",
			userID:  "",
			setupMocks: func(test *testApp) {
				// No mocks – handler returns early
			},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   appError.ErrInvalidUserID,
			checkResponse:  nil,
		},
		{
			name:    "invalid id (non-numeric)",
			idParam: "abc",
			userID:  "admin-456",
			setupMocks: func(test *testApp) {
				// No mocks
			},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   appError.ErrInvalidPlanID,
			checkResponse:  nil,
		},
		{
			name:    "invalid id (zero)",
			idParam: "0",
			userID:  "admin-456",
			setupMocks: func(test *testApp) {
				// No mocks
			},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   appError.ErrInvalidPlanID,
			checkResponse:  nil,
		},
		{
			name:    "invalid id (negative)",
			idParam: "-5",
			userID:  "admin-456",
			setupMocks: func(test *testApp) {
				// No mocks
			},
			expectedStatus: fiber.StatusBadRequest,
			expectedCode:   appError.ErrInvalidPlanID,
			checkResponse:  nil,
		},
		{
			name:    "plan not found during restore (Restore returns error)",
			idParam: "999",
			userID:  "admin-456",
			setupMocks: func(test *testApp) {
				test.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(test.mockTx, nil)
				test.mockRepo.EXPECT().
					Restore(gomock.Any(), int64(999)).
					Return(domain.ErrPlanNotFound)
				test.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil)
			},
			expectedStatus: fiber.StatusNotFound,
			expectedCode:   appError.ErrPlanNotFound,
			checkResponse:  nil,
		},
		{
			name:    "plan not found after restore (GetByID returns nil)",
			idParam: "1",
			userID:  "admin-456",
			setupMocks: func(test *testApp) {
				test.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(test.mockTx, nil)
				test.mockRepo.EXPECT().
					Restore(gomock.Any(), int64(1)).
					Return(nil)
				test.mockRepo.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(nil, nil)
				test.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil)
			},
			expectedStatus: fiber.StatusNotFound,
			expectedCode:   appError.ErrPlanNotFound,
			checkResponse:  nil,
		},
		{
			name:    "plan already active (domain.Restore fails)",
			idParam: "1",
			userID:  "admin-456",
			setupMocks: func(test *testApp) {
				plan := createDeletedPlan(t)
				plan.IsActive = true
				test.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(test.mockTx, nil)
				test.mockRepo.EXPECT().
					Restore(gomock.Any(), int64(1)).
					Return(nil)
				test.mockRepo.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(plan, nil)
				test.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil)
			},
			expectedStatus: fiber.StatusConflict,
			expectedCode:   appError.ErrPlanIsActive,
			checkResponse:  nil,
		},
		{
			name:    "transaction begin fails",
			idParam: "1",
			userID:  "admin-456",
			setupMocks: func(test *testApp) {
				test.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(nil, errors.New("connection failed"))
			},
			expectedStatus: fiber.StatusInternalServerError,
			expectedCode:   appError.ErrInternalServerError,
			checkResponse:  nil,
		},
		{
			name:    "Restore fails (db error)",
			idParam: "1",
			userID:  "admin-456",
			setupMocks: func(test *testApp) {
				test.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(test.mockTx, nil)
				test.mockRepo.EXPECT().
					Restore(gomock.Any(), int64(1)).
					Return(errors.New("db error"))
				test.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil)
			},
			expectedStatus: fiber.StatusInternalServerError,
			expectedCode:   appError.ErrInternalServerError,
			checkResponse:  nil,
		},
		{
			name:    "GetByID fails after restore",
			idParam: "1",
			userID:  "admin-456",
			setupMocks: func(test *testApp) {
				test.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(test.mockTx, nil)
				test.mockRepo.EXPECT().
					Restore(gomock.Any(), int64(1)).
					Return(nil)
				test.mockRepo.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(nil, errors.New("db error"))
				test.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil)
			},
			expectedStatus: fiber.StatusInternalServerError,
			expectedCode:   appError.ErrInternalServerError,
			checkResponse:  nil,
		},
		{
			name:    "Save fails after domain restore",
			idParam: "1",
			userID:  "admin-456",
			setupMocks: func(test *testApp) {
				deletedPlan := createDeletedPlan(t)
				test.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(test.mockTx, nil)
				test.mockRepo.EXPECT().
					Restore(gomock.Any(), int64(1)).
					Return(nil)
				test.mockRepo.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(deletedPlan, nil)
				test.mockRepo.EXPECT().
					Save(gomock.Any(), test.mockTx, gomock.Any()).
					Return(nil, errors.New("save error"))
				test.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil)
			},
			expectedStatus: fiber.StatusInternalServerError,
			expectedCode:   appError.ErrInternalServerError,
			checkResponse:  nil,
		},
		{
			name:    "event publish fails",
			idParam: "1",
			userID:  "admin-456",
			setupMocks: func(test *testApp) {
				deletedPlan := createDeletedPlan(t)
				test.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(test.mockTx, nil)
				test.mockRepo.EXPECT().
					Restore(gomock.Any(), int64(1)).
					Return(nil)
				test.mockRepo.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(deletedPlan, nil)
				test.mockRepo.EXPECT().
					Save(gomock.Any(), test.mockTx, gomock.Any()).
					Return(deletedPlan, nil)
				test.mockEventPub.EXPECT().
					PublishPlanEvents(gomock.Any(), test.mockTx, gomock.Any()).
					Return(errors.New("outbox save failed"))
				test.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil)
			},
			expectedStatus: fiber.StatusInternalServerError,
			expectedCode:   appError.ErrInternalServerError,
			checkResponse:  nil,
		},
		{
			name:    "commit fails",
			idParam: "1",
			userID:  "admin-456",
			setupMocks: func(test *testApp) {
				deletedPlan := createDeletedPlan(t)
				test.mockTxStarter.EXPECT().
					BeginTx(gomock.Any(), pgx.TxOptions{}).
					Return(test.mockTx, nil)
				test.mockRepo.EXPECT().
					Restore(gomock.Any(), int64(1)).
					Return(nil)
				test.mockRepo.EXPECT().
					GetByID(gomock.Any(), int64(1)).
					Return(deletedPlan, nil)
				test.mockRepo.EXPECT().
					Save(gomock.Any(), test.mockTx, gomock.Any()).
					Return(deletedPlan, nil)
				test.mockEventPub.EXPECT().
					PublishPlanEvents(gomock.Any(), test.mockTx, gomock.Any()).
					Return(nil)
				test.mockTx.EXPECT().Commit(gomock.Any()).Return(errors.New("commit failed"))
				test.mockTx.EXPECT().Rollback(gomock.Any()).Return(nil)
			},
			expectedStatus: fiber.StatusInternalServerError,
			expectedCode:   appError.ErrInternalServerError,
			checkResponse:  nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			test := newTestApp(t, tt.userID)
			defer test.ctrl.Finish()

			tt.setupMocks(test)

			url := "/api/v1/admin/plans/" + tt.idParam + "/restore"
			req := httptest.NewRequest("PATCH", url, nil)
			req.Header.Set("Content-Type", "application/json")

			resp, err := test.App.Test(req)
			require.NoError(t, err)
			defer resp.Body.Close()

			assert.Equal(t, tt.expectedStatus, resp.StatusCode)

			if tt.expectedStatus == fiber.StatusOK {
				var response map[string]interface{}
				err = json.NewDecoder(resp.Body).Decode(&response)
				require.NoError(t, err)
				if tt.checkResponse != nil {
					tt.checkResponse(t, response)
				}
			} else {
				var errResp map[string]interface{}
				err = json.NewDecoder(resp.Body).Decode(&errResp)
				require.NoError(t, err)
				assert.Equal(t, tt.expectedCode, errResp["code"])
			}
		})
	}
}
