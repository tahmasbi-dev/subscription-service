package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"subscription-service/internal/infrastructure/redis"
	planCommands "subscription-service/internal/plan/application/commands"
	planQueries "subscription-service/internal/plan/application/queries"
	appError "subscription-service/pkg/errors"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"subscription-service/internal/common/database"
	"subscription-service/internal/common/outbox"
	"subscription-service/internal/infrastructure/postgres"
	planInfra "subscription-service/internal/plan/infrastructure"
	planInterfaces "subscription-service/internal/plan/interfaces"
	"subscription-service/internal/router"
	"subscription-service/pkg/testutil"
)

// testApp holds the Fiber app and real dependencies.
type testApp struct {
	app         *fiber.App
	pool        *pgxpool.Pool
	queries     *postgres.Queries
	repo        *planInfra.PlanRepository
	outboxRepo  outbox.Repository
	httpHandler *planInterfaces.HTTPHandler
}

const adminID = "ee21a271-9f31-40b3-a27d-c18efa6af54b"

// newTestApp builds a fully functional Fiber app with real dependencies.
func newTestApp(t *testing.T) *testApp {
	// 1. Start real Postgres container and run migrations.
	pool, _ := testutil.SetupPostgres(t)

	queries := postgres.New(pool)
	repo := planInfra.NewPlanRepository(queries)
	outboxRepo := outbox.NewOutboxRepository(queries)
	txStarter := database.NewPoolTxStarter(pool)

	redisClient := testutil.SetupRedis(t)
	redisCache := redis.NewRedisCache(redisClient)

	// 2. Discard logger to keep test output clean.
	discardLogger := slog.New(slog.NewTextHandler(io.Discard, nil))

	// 3. Build outbox adapter.
	outboxAdapter := planInfra.NewOutboxAdapter(outboxRepo)

	// 4. Build application handlers.
	createHandler := planCommands.NewCreatePlanHandler(repo, outboxAdapter, txStarter, redisCache, discardLogger)
	updateHandler := planCommands.NewUpdatePlanHandler(repo, outboxAdapter, txStarter, redisCache, discardLogger)
	deactivateHandler := planCommands.NewDeactivatePlanHandler(repo, outboxAdapter, txStarter, redisCache, discardLogger)
	getHandler := planQueries.NewGetPlanHandler(repo, discardLogger)
	listHandler := planQueries.NewListPlansHandler(repo, redisCache, discardLogger)
	getByTitleHandler := planQueries.NewGetPlanByTitleHandler(repo, discardLogger)
	restoreHandler := planCommands.NewRestorePlanHandler(repo, outboxAdapter, txStarter, redisCache, discardLogger)

	httpHandler := planInterfaces.NewHTTPHandler(
		createHandler,
		deactivateHandler,
		getHandler,
		listHandler,
		getByTitleHandler,
		updateHandler,
		restoreHandler,
		discardLogger,
	)

	// 5. Build Fiber app.
	app := fiber.New()

	// ⚠️ In production, the auth middleware sets user_id. In tests, we can either:
	//   a) Use the real auth middleware and pass headers.
	//   b) Bypass it by not registering it in tests.
	// We'll use the real router which includes auth, so we must pass headers.

	// 6. Register routes (use the same router.Setup as production).
	// Pass nil for subscription handler since we only test plan endpoints.
	router.Setup(app, httpHandler, nil)

	return &testApp{
		app:         app,
		pool:        pool,
		queries:     queries,
		repo:        repo,
		outboxRepo:  outboxRepo,
		httpHandler: httpHandler,
	}
}

// truncateTables clears all relevant tables between tests.
func (ta *testApp) truncateTables(ctx context.Context) {
	_, err := ta.pool.Exec(ctx, "TRUNCATE TABLE plan, outbox RESTART IDENTITY CASCADE")
	if err != nil {
		panic(err)
	}
}

// ---------- E2E Tests ----------

func TestPlanE2E_CreatePlan(t *testing.T) {
	ta := newTestApp(t)

	ctx := context.Background()
	ta.truncateTables(ctx)

	t.Run("success", func(t *testing.T) {
		body := `{
			"title": "E2E Plan",
			"type": "yearly",
			"price_amount": 10000,
			"allowed_roles": ["customer", "seller_real"],
			"renewal_discount": 10,
			"auto_renew_default": true,
			"description": "E2E description"
		}`

		// ✅ Correct route: /api/v1/admin/plans (not /api/v1/...)
		req := httptest.NewRequest("POST", "/api/v1/admin/plans", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		// ✅ Required headers for auth middleware
		req.Header.Set("X-User-ID", adminID)
		req.Header.Set("X-User-Roles", "admin")

		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusOK, resp.StatusCode)

		var response map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&response)
		require.NoError(t, err)

		data := response["data"].(map[string]interface{})
		assert.Equal(t, "E2E Plan", data["title"])
		assert.Equal(t, float64(10000), data["price_amount"])
		assert.Equal(t, "IRR", data["currency"])
		assert.Equal(t, true, data["is_active"])

		// Verify outbox event exists.
		planID := int64(data["id"].(float64))
		var count int
		err = ta.pool.QueryRow(ctx, "SELECT COUNT(*) FROM outbox WHERE aggregate_id=$1", fmt.Sprintf("%d", planID)).Scan(&count)
		require.NoError(t, err)
		assert.Equal(t, 1, count)

		// Verify plan is actually in DB.
		var title string
		err = ta.pool.QueryRow(ctx, "SELECT title FROM plan WHERE id=$1 AND deleted_at IS NULL", planID).Scan(&title)
		require.NoError(t, err)
		assert.Equal(t, "E2E Plan", title)
	})

	t.Run("duplicate title returns 409", func(t *testing.T) {
		// First create a plan.
		body1 := `{"title":"Unique","type":"monthly","price_amount":500,"allowed_roles":["customer"]}`
		req1 := httptest.NewRequest("POST", "/api/v1/admin/plans", strings.NewReader(body1))
		req1.Header.Set("Content-Type", "application/json")
		req1.Header.Set("X-User-ID", adminID)
		req1.Header.Set("X-User-Roles", "admin")
		resp1, err := ta.app.Test(req1)
		require.NoError(t, err)
		resp1.Body.Close()
		assert.Equal(t, fiber.StatusOK, resp1.StatusCode)

		// Second create with same title.
		req2 := httptest.NewRequest("POST", "/api/v1/admin/plans", strings.NewReader(body1))
		req2.Header.Set("Content-Type", "application/json")
		req2.Header.Set("X-User-ID", adminID)
		req2.Header.Set("X-User-Roles", "admin")
		resp2, err := ta.app.Test(req2)
		require.NoError(t, err)
		defer resp2.Body.Close()

		assert.Equal(t, fiber.StatusConflict, resp2.StatusCode)
		var errResp map[string]interface{}
		err = json.NewDecoder(resp2.Body).Decode(&errResp)
		require.NoError(t, err)
		assert.Equal(t, appError.ErrDuplicatePlanTitle, errResp["code"])
	})

	t.Run("validation error: empty title", func(t *testing.T) {
		body := `{"title":"","type":"yearly","price_amount":100,"allowed_roles":["customer"]}`
		req := httptest.NewRequest("POST", "/api/v1/admin/plans", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-ID", adminID)
		req.Header.Set("X-User-Roles", "admin")
		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusBadRequest, resp.StatusCode)
		var errResp map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&errResp)
		require.NoError(t, err)
		assert.Equal(t, appError.ErrPlanTitleEmpty, errResp["code"])
	})
}

func TestPlanE2E_GetPlan(t *testing.T) {
	ta := newTestApp(t)

	ctx := context.Background()
	ta.truncateTables(ctx)

	// Create a plan via HTTP.
	createBody := `{"title":"Get Me","type":"yearly","price_amount":1000,"allowed_roles":["customer"]}`
	reqCreate := httptest.NewRequest("POST", "/api/v1/admin/plans", strings.NewReader(createBody))
	reqCreate.Header.Set("Content-Type", "application/json")
	reqCreate.Header.Set("X-User-ID", adminID)
	reqCreate.Header.Set("X-User-Roles", "admin")
	respCreate, err := ta.app.Test(reqCreate)
	require.NoError(t, err)
	defer respCreate.Body.Close()

	var createResp map[string]interface{}
	err = json.NewDecoder(respCreate.Body).Decode(&createResp)
	require.NoError(t, err)
	planID := int64(createResp["data"].(map[string]interface{})["id"].(float64))

	t.Run("success", func(t *testing.T) {
		req := httptest.NewRequest("GET", fmt.Sprintf("/api/v1/admin/plans/%d", planID), nil)
		req.Header.Set("X-User-ID", adminID)
		req.Header.Set("X-User-Roles", "admin")
		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusOK, resp.StatusCode)
		var response map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&response)
		require.NoError(t, err)

		data := response["data"].(map[string]interface{})
		assert.Equal(t, planID, int64(data["id"].(float64)))
		assert.Equal(t, "Get Me", data["title"])
	})

	t.Run("not found returns 404", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/admin/plans/99999", nil)
		req.Header.Set("X-User-ID", adminID)
		req.Header.Set("X-User-Roles", "admin")
		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusNotFound, resp.StatusCode)
	})
}

func TestPlanE2E_ListPlans(t *testing.T) {
	ta := newTestApp(t)

	ctx := context.Background()
	ta.truncateTables(ctx)

	// Create two plans.
	createBody1 := `{"title":"Plan A","type":"yearly","price_amount":100,"allowed_roles":["customer"]}`
	req1 := httptest.NewRequest("POST", "/api/v1/admin/plans", strings.NewReader(createBody1))
	req1.Header.Set("Content-Type", "application/json")
	req1.Header.Set("X-User-ID", adminID)
	req1.Header.Set("X-User-Roles", "admin")
	resp1, err := ta.app.Test(req1)
	require.NoError(t, err)
	resp1.Body.Close()

	createBody2 := `{"title":"Plan B","type":"monthly","price_amount":200,"allowed_roles":["seller_real"]}`
	req2 := httptest.NewRequest("POST", "/api/v1/admin/plans", strings.NewReader(createBody2))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("X-User-ID", adminID)
	req2.Header.Set("X-User-Roles", "admin")
	resp2, err := ta.app.Test(req2)
	require.NoError(t, err)
	resp2.Body.Close()

	t.Run("list all plans", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/admin/plans", nil)
		req.Header.Set("X-User-ID", adminID)
		req.Header.Set("X-User-Roles", "admin")
		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusOK, resp.StatusCode)
		var response map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&response)
		require.NoError(t, err)

		data := response["data"].([]interface{})
		assert.Len(t, data, 2)
	})

	t.Run("filter by role (list all since admin route doesn't filter)", func(t *testing.T) {
		// The admin list endpoint returns all, no role filter.
		// If you want to test role filtering, you'd need a separate user endpoint.
		req := httptest.NewRequest("GET", "/api/v1/admin/plans", nil)
		req.Header.Set("X-User-ID", adminID)
		req.Header.Set("X-User-Roles", "admin")
		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusOK, resp.StatusCode)
		var response map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&response)
		require.NoError(t, err)

		data := response["data"].([]interface{})
		assert.Len(t, data, 2) // both plans are returned
	})
}

func TestPlanE2E_DeactivateAndRestore(t *testing.T) {
	ta := newTestApp(t)

	ctx := context.Background()
	ta.truncateTables(ctx)

	// ─── 1. Create first plan for deactivate & restore ───
	createBody := `{"title":"To Deactivate","type":"yearly","price_amount":1000,"allowed_roles":["customer"]}`
	reqCreate := httptest.NewRequest("POST", "/api/v1/admin/plans", strings.NewReader(createBody))
	reqCreate.Header.Set("Content-Type", "application/json")
	reqCreate.Header.Set("X-User-ID", adminID)
	reqCreate.Header.Set("X-User-Roles", "admin")
	respCreate, err := ta.app.Test(reqCreate)
	require.NoError(t, err)
	defer respCreate.Body.Close()

	var createResp map[string]interface{}
	err = json.NewDecoder(respCreate.Body).Decode(&createResp)
	require.NoError(t, err)
	planID := int64(createResp["data"].(map[string]interface{})["id"].(float64))

	// ─── 2. Create second plan for conflict test ───
	createBody2 := `{"title":"Second Plan","type":"monthly","price_amount":200,"allowed_roles":["customer"]}`
	reqCreate2 := httptest.NewRequest("POST", "/api/v1/admin/plans", strings.NewReader(createBody2))
	reqCreate2.Header.Set("Content-Type", "application/json")
	reqCreate2.Header.Set("X-User-ID", adminID)
	reqCreate2.Header.Set("X-User-Roles", "admin")
	respCreate2, err := ta.app.Test(reqCreate2)
	require.NoError(t, err)
	defer respCreate2.Body.Close()

	var createResp2 map[string]interface{}
	err = json.NewDecoder(respCreate2.Body).Decode(&createResp2)
	require.NoError(t, err)
	planID2 := int64(createResp2["data"].(map[string]interface{})["id"].(float64))

	// ─── Test 1: Deactivate ───
	t.Run("deactivate", func(t *testing.T) {
		req := httptest.NewRequest("PATCH", fmt.Sprintf("/api/v1/admin/plans/%d/deactivate", planID), strings.NewReader(`{"reason":"testing"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-ID", adminID)
		req.Header.Set("X-User-Roles", "admin")
		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusOK, resp.StatusCode)

		var isActive bool
		var deletedAt time.Time
		err = ta.pool.QueryRow(ctx, "SELECT is_active, deleted_at FROM plan WHERE id=$1", planID).Scan(&isActive, &deletedAt)
		require.NoError(t, err)
		assert.False(t, isActive)
		assert.NotZero(t, deletedAt)

		var count int
		err = ta.pool.QueryRow(ctx, "SELECT COUNT(*) FROM outbox WHERE aggregate_id=$1 AND event_type='plan.deactivated'", fmt.Sprintf("%d", planID)).Scan(&count)
		require.NoError(t, err)
		assert.Equal(t, 1, count)
	})

	// ─── Test 2: Restore ───
	t.Run("restore", func(t *testing.T) {
		req := httptest.NewRequest("PATCH", fmt.Sprintf("/api/v1/admin/plans/%d/restore", planID), nil)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-ID", adminID)
		req.Header.Set("X-User-Roles", "admin")
		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusOK, resp.StatusCode)

		var isActive bool
		var deletedAt *time.Time
		err = ta.pool.QueryRow(ctx, "SELECT is_active, deleted_at FROM plan WHERE id=$1", planID).Scan(&isActive, &deletedAt)
		require.NoError(t, err)
		assert.True(t, isActive)
		assert.Nil(t, deletedAt)

		var count int
		err = ta.pool.QueryRow(ctx, "SELECT COUNT(*) FROM outbox WHERE aggregate_id=$1 AND event_type='plan.restored'", fmt.Sprintf("%d", planID)).Scan(&count)
		require.NoError(t, err)
		assert.Equal(t, 1, count)
	})

	// ─── Test 3: Deactivate already deactivated → conflict ───
	t.Run("deactivate already deactivated returns 404", func(t *testing.T) {
		// First deactivate the second plan
		reqDeact := httptest.NewRequest("PATCH", fmt.Sprintf("/api/v1/admin/plans/%d/deactivate", planID2), strings.NewReader(`{"reason":"first"}`))
		reqDeact.Header.Set("Content-Type", "application/json")
		reqDeact.Header.Set("X-User-ID", adminID)
		reqDeact.Header.Set("X-User-Roles", "admin")
		respDeact, err := ta.app.Test(reqDeact)
		require.NoError(t, err)
		defer respDeact.Body.Close()
		assert.Equal(t, fiber.StatusOK, respDeact.StatusCode)

		// Now try to deactivate it again → should conflict
		reqConflict := httptest.NewRequest("PATCH", fmt.Sprintf("/api/v1/admin/plans/%d/deactivate", planID2), strings.NewReader(`{"reason":"again"}`))
		reqConflict.Header.Set("Content-Type", "application/json")
		reqConflict.Header.Set("X-User-ID", adminID)
		reqConflict.Header.Set("X-User-Roles", "admin")
		respConflict, err := ta.app.Test(reqConflict)
		require.NoError(t, err)
		defer respConflict.Body.Close()

		assert.Equal(t, fiber.StatusNotFound, respConflict.StatusCode)

		var errResp map[string]interface{}
		err = json.NewDecoder(respConflict.Body).Decode(&errResp)
		require.NoError(t, err)
		assert.Equal(t, appError.ErrPlanNotFound, errResp["code"])
	})
}
func TestPlanE2E_UpdatePlan(t *testing.T) {
	ta := newTestApp(t)

	ctx := context.Background()
	ta.truncateTables(ctx)

	// Create a plan.
	createBody := `{"title":"Old Title","type":"yearly","price_amount":1000,"allowed_roles":["customer"]}`
	reqCreate := httptest.NewRequest("POST", "/api/v1/admin/plans", strings.NewReader(createBody))
	reqCreate.Header.Set("Content-Type", "application/json")
	reqCreate.Header.Set("X-User-ID", adminID)
	reqCreate.Header.Set("X-User-Roles", "admin")
	respCreate, err := ta.app.Test(reqCreate)
	require.NoError(t, err)
	defer respCreate.Body.Close()

	var createResp map[string]interface{}
	err = json.NewDecoder(respCreate.Body).Decode(&createResp)
	require.NoError(t, err)
	planID := int64(createResp["data"].(map[string]interface{})["id"].(float64))

	t.Run("success", func(t *testing.T) {
		updateBody := `{"title":"New Title","type":"monthly","price_amount":2000,"allowed_roles":["seller_real"]}`
		req := httptest.NewRequest("PUT", fmt.Sprintf("/api/v1/admin/plans/%d", planID), strings.NewReader(updateBody))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-ID", adminID)
		req.Header.Set("X-User-Roles", "admin")
		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusOK, resp.StatusCode)

		var response map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&response)
		require.NoError(t, err)

		data := response["data"].(map[string]interface{})
		assert.Equal(t, "New Title", data["title"])
		assert.Equal(t, float64(2000), data["price_amount"])
		assert.Equal(t, "monthly", data["type"])
		assert.Equal(t, []interface{}{"seller_real"}, data["allowed_roles"])

		// Verify in DB.
		var title string
		var price int64
		err = ta.pool.QueryRow(ctx, "SELECT title, price_amount FROM plan WHERE id=$1", planID).Scan(&title, &price)
		require.NoError(t, err)
		assert.Equal(t, "New Title", title)
		assert.Equal(t, int64(2000), price)
	})

	t.Run("duplicate title returns 409", func(t *testing.T) {
		// Create another plan with a title we'll try to update to.
		otherBody := `{"title":"Another Plan","type":"yearly","price_amount":500,"allowed_roles":["customer"]}`
		reqOther := httptest.NewRequest("POST", "/api/v1/admin/plans", strings.NewReader(otherBody))
		reqOther.Header.Set("Content-Type", "application/json")
		reqOther.Header.Set("X-User-ID", adminID)
		reqOther.Header.Set("X-User-Roles", "admin")
		respOther, err := ta.app.Test(reqOther)
		require.NoError(t, err)
		respOther.Body.Close()

		// Try to update the first plan to a title that already exists.
		updateBody := `{"title":"Another Plan","type":"monthly","price_amount":300,"allowed_roles":["seller_real"]}`
		req := httptest.NewRequest("PUT", fmt.Sprintf("/api/v1/admin/plans/%d", planID), strings.NewReader(updateBody))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-ID", adminID)
		req.Header.Set("X-User-Roles", "admin")
		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusConflict, resp.StatusCode)
	})
}
