package e2e

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	subInfra "subscription-service/internal/subscription/infrastructure"
	"subscription-service/pkg/logger"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"subscription-service/internal/common/database"
	"subscription-service/internal/common/outbox"
	"subscription-service/internal/infrastructure/postgres"
	planApp "subscription-service/internal/plan/application"
	planInfra "subscription-service/internal/plan/infrastructure"
	planInterfaces "subscription-service/internal/plan/interfaces"
	"subscription-service/internal/router"
	subApp "subscription-service/internal/subscription/application"
	subInterfaces "subscription-service/internal/subscription/interfaces"
	"subscription-service/pkg/testutil"
)

type testApp struct {
	app        *fiber.App
	pool       *pgxpool.Pool
	queries    *postgres.Queries
	planRepo   *planInfra.PlanRepository
	outboxRepo outbox.Repository
	planHTTP   *planInterfaces.HTTPHandler
	subHTTP    *subInterfaces.HTTPHandler
}

const adminID = "ee21a271-9f31-40b3-a27d-c18efa6af54b"

func newTestApp(t *testing.T) *testApp {
	pool, _ := testutil.SetupPostgres(t)
	queries := postgres.New(pool)
	planRepo := planInfra.NewPlanRepository(queries)
	subRepo := subInfra.NewSubscriptionRepo(queries)
	outboxRepo := outbox.NewOutboxRepository(queries)
	txStarter := database.NewPoolTxStarter(pool)
	planReader := subInfra.NewPlanReaderAdapter(planRepo)
	subOutbox := subInfra.NewOutboxAdapter(outboxRepo)
	poolTxStarter := database.NewPoolTxStarter(pool)
	log := logger.New(logger.Config{
		Level: "info",
	})
	discardLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
	outboxAdapter := planInfra.NewOutboxAdapter(outboxRepo)

	createHandler := planApp.NewCreatePlanHandler(planRepo, outboxAdapter, txStarter, discardLogger)
	updateHandler := planApp.NewUpdatePlanHandler(planRepo, outboxAdapter, txStarter, discardLogger)
	deactivateHandler := planApp.NewDeactivatePlanHandler(planRepo, outboxAdapter, txStarter, discardLogger)
	getHandler := planApp.NewGetPlanHandler(planRepo, discardLogger)
	listHandler := planApp.NewListPlansHandler(planRepo, discardLogger)
	getByTitleHandler := planApp.NewGetPlanByTitleHandler(planRepo, discardLogger)
	restoreHandler := planApp.NewRestorePlanHandler(planRepo, outboxAdapter, txStarter, discardLogger)

	adminCreateHandler := subApp.NewAdminCreateSubscriptionHandler(planReader, subRepo, subOutbox, poolTxStarter, log)
	adminGetHandler := subApp.NewAdminGetSubscriptionHandler(planReader, subRepo, log)
	adminListHandler := subApp.NewAdminListSubscriptionsHandler(subRepo, log)
	adminUpdateHandler := subApp.NewAdminUpdateSubscriptionHandler(planReader, subRepo, log, subOutbox, poolTxStarter)
	adminCancelHandler := subApp.NewAdminCancelSubscriptionHandler(subRepo, subOutbox, poolTxStarter, log)
	adminExtendHandler := subApp.NewAdminExtendSubscriptionHandler(subRepo, subOutbox, poolTxStarter, log)

	planHTTP := planInterfaces.NewHTTPHandler(
		createHandler,
		deactivateHandler,
		getHandler,
		listHandler,
		getByTitleHandler,
		updateHandler,
		restoreHandler,
		discardLogger,
	)

	// Subscription handlers
	subListPlansHandler := subApp.NewListPlansHandler(planReader, discardLogger)
	subHTTP := subInterfaces.NewHTTPHandler(subListPlansHandler, adminCreateHandler, adminGetHandler, adminListHandler, adminUpdateHandler, adminCancelHandler, adminExtendHandler)

	app := fiber.New()
	// Middleware to inject user_id and user_roles from headers.
	app.Use(func(c fiber.Ctx) error {
		userID := c.Get("X-User-ID")
		if userID != "" {
			c.Locals("user_id", userID)
		}
		roles := c.Get("X-User-Roles")
		if roles != "" {
			parts := strings.Split(roles, ",")
			roleSlice := make([]string, 0, len(parts))
			for _, r := range parts {
				trimmed := strings.TrimSpace(r)
				if trimmed != "" {
					roleSlice = append(roleSlice, trimmed)
				}
			}
			c.Locals("user_roles", roleSlice)
		}
		return c.Next()
	})

	router.Setup(app, planHTTP, subHTTP)

	return &testApp{
		app:        app,
		pool:       pool,
		queries:    queries,
		planRepo:   planRepo,
		outboxRepo: outboxRepo,
		planHTTP:   planHTTP,
		subHTTP:    subHTTP,
	}
}

func (ta *testApp) truncateTables(ctx context.Context) {
	_, err := ta.pool.Exec(ctx, "TRUNCATE TABLE plan, outbox RESTART IDENTITY CASCADE")
	if err != nil {
		panic(err)
	}
}

func (ta *testApp) createPlan(t *testing.T, title, planType string, price int64, roles []string) {
	body := map[string]interface{}{
		"title":              title,
		"type":               planType,
		"price_amount":       price,
		"allowed_roles":      roles,
		"renewal_discount":   0,
		"auto_renew_default": true,
		"description":        "test plan",
	}
	jsonBody, _ := json.Marshal(body)
	req := httptest.NewRequest("POST", "/api/v1/admin/plans", strings.NewReader(string(jsonBody)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-User-ID", adminID)
	req.Header.Set("X-User-Roles", "admin")
	resp, err := ta.app.Test(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)
}

func TestSubscriptionE2E_ListPlans(t *testing.T) {
	ta := newTestApp(t)
	ctx := context.Background()
	ta.truncateTables(ctx)

	// Create plans with valid roles.
	ta.createPlan(t, "Plan A", "yearly", 100, []string{"customer"})
	ta.createPlan(t, "Plan B", "monthly", 200, []string{"seller_real"})
	ta.createPlan(t, "Plan C", "yearly", 300, []string{"customer", "seller_corp"})

	// --- Test case: missing roles returns 403 ---
	t.Run("missing user_roles returns 403", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/subscriptions/plans", nil)
		req.Header.Set("X-User-ID", adminID) // no roles header
		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusForbidden, resp.StatusCode)
		var errResp map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&errResp)
		require.NoError(t, err)
		assert.Equal(t, "UNAUTHORIZED", errResp["code"])
	})

	// --- Test case: customer role sees Plan A and Plan C ---
	t.Run("user with customer role sees customer plans", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/subscriptions/plans", nil)
		req.Header.Set("X-User-ID", "user-1")
		req.Header.Set("X-User-Roles", "customer")
		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusOK, resp.StatusCode)
		var response map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&response)
		require.NoError(t, err)

		data := response["data"].([]interface{})
		assert.Len(t, data, 2)
		titles := extractTitles(data)
		// Titles are lowercased in response
		assert.ElementsMatch(t, []string{"plan a", "plan c"}, titles)
	})

	// --- Test case: seller_real role sees Plan B ---
	t.Run("user with seller_real role sees seller_real plans", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/subscriptions/plans", nil)
		req.Header.Set("X-User-ID", "user-2")
		req.Header.Set("X-User-Roles", "seller_real")
		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusOK, resp.StatusCode)
		var response map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&response)
		require.NoError(t, err)

		data := response["data"].([]interface{})
		assert.Len(t, data, 1)
		titles := extractTitles(data)
		assert.ElementsMatch(t, []string{"plan b"}, titles)
	})

	// --- Test case: multiple roles (customer, seller_corp) ---
	t.Run("user with multiple roles sees plans matching any role", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/subscriptions/plans", nil)
		req.Header.Set("X-User-ID", "user-3")
		req.Header.Set("X-User-Roles", "customer,seller_corp")
		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusOK, resp.StatusCode)
		var response map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&response)
		require.NoError(t, err)

		data := response["data"].([]interface{})
		assert.Len(t, data, 2)
		titles := extractTitles(data)
		assert.ElementsMatch(t, []string{"plan a", "plan c"}, titles)
	})

	// --- Test case: admin role (no plans with admin role) ---
	t.Run("user with admin role sees no plans", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/subscriptions/plans", nil)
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
		assert.Empty(t, data)
	})

	// --- Test case: nonexistent role returns empty list ---
	t.Run("user with role that has no matching plans returns empty list", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/subscriptions/plans", nil)
		req.Header.Set("X-User-ID", "user-4")
		req.Header.Set("X-User-Roles", "nonexistent")
		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusOK, resp.StatusCode)
		var response map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&response)
		require.NoError(t, err)

		data := response["data"].([]interface{})
		assert.Empty(t, data)
	})
}

func extractTitles(data []interface{}) []string {
	titles := make([]string, 0, len(data))
	for _, item := range data {
		plan := item.(map[string]interface{})
		titles = append(titles, plan["title"].(string))
	}
	return titles
}
