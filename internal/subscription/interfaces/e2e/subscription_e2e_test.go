package e2e

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"strconv"
	"strings"
	"subscription-service/internal/infrastructure/redis"
	planCommands "subscription-service/internal/plan/application/commands"
	planQueries "subscription-service/internal/plan/application/queries"
	subCommands "subscription-service/internal/subscription/application/commands"
	subQueries "subscription-service/internal/subscription/application/queries"
	subInfra "subscription-service/internal/subscription/infrastructure"
	appError "subscription-service/pkg/errors"
	"subscription-service/pkg/logger"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"subscription-service/internal/common/database"
	"subscription-service/internal/common/outbox"
	"subscription-service/internal/infrastructure/postgres"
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

func newTestApp(t *testing.T, paymentGateway subApp.PaymentGateway) *testApp {
	pool, _ := testutil.SetupPostgres(t)
	queries := postgres.New(pool)
	planRepo := planInfra.NewPlanRepository(queries)
	subRepo := subInfra.NewSubscriptionRepo(queries)
	outboxRepo := outbox.NewOutboxRepository(queries)
	planReader := subInfra.NewPlanReaderAdapter(planRepo)
	subOutbox := subInfra.NewOutboxAdapter(outboxRepo)
	poolTxStarter := database.NewPoolTxStarter(pool)
	log := logger.New(logger.Config{
		Level: "info",
	})
	discardLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
	outboxAdapter := planInfra.NewOutboxAdapter(outboxRepo)

	redisClient := testutil.SetupRedis(t)
	redisCache := redis.NewRedisCache(redisClient)

	createHandler := planCommands.NewCreatePlanHandler(planRepo, outboxAdapter, poolTxStarter, redisCache, discardLogger)
	updateHandler := planCommands.NewUpdatePlanHandler(planRepo, outboxAdapter, poolTxStarter, redisCache, discardLogger)
	deactivateHandler := planCommands.NewDeactivatePlanHandler(planRepo, outboxAdapter, poolTxStarter, redisCache, discardLogger)
	getHandler := planQueries.NewGetPlanHandler(planRepo, discardLogger)
	listHandler := planQueries.NewListPlansHandler(planRepo, redisCache, discardLogger)
	getByTitleHandler := planQueries.NewGetPlanByTitleHandler(planRepo, discardLogger)
	restoreHandler := planCommands.NewRestorePlanHandler(planRepo, outboxAdapter, poolTxStarter, redisCache, discardLogger)

	adminCreateHandler := subCommands.NewAdminCreateSubscriptionHandler(planReader, subRepo, subOutbox, poolTxStarter, redisCache, log)
	adminGetHandler := subQueries.NewAdminGetSubscriptionHandler(planReader, redisCache, subRepo, log)
	adminListHandler := subQueries.NewAdminListSubscriptionsHandler(subRepo, redisCache, log)
	adminUpdateHandler := subCommands.NewAdminUpdateSubscriptionHandler(planReader, subRepo, log, subOutbox, poolTxStarter, redisCache)
	adminCancelHandler := subCommands.NewAdminCancelSubscriptionHandler(subRepo, subOutbox, poolTxStarter, redisCache, log)
	adminExtendHandler := subCommands.NewAdminExtendSubscriptionHandler(subRepo, subOutbox, poolTxStarter, redisCache, log)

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

	var purchaseHandler *subCommands.PurchaseSubscriptionHandler
	if paymentGateway != nil {
		purchaseHandler = subCommands.NewPurchaseSubscriptionHandler(
			planReader,
			subRepo,
			poolTxStarter,
			paymentGateway,
			subOutbox,
			redisCache,
			log,
		)
	}
	getSubscriptionStatus := subQueries.NewGetSubscriptionStatusHandler(subRepo, planReader, redisCache, log)
	enableAutoRewnew := subCommands.NewEnableAutoRenewHandler(subRepo, subOutbox, poolTxStarter, redisCache, log)
	cancelAutoRenew := subCommands.NewCancelAutoRenewHandler(subRepo, subOutbox, poolTxStarter, redisCache, log)
	renew := subCommands.NewRenewSubscriptionHandler(planReader, subRepo, poolTxStarter, paymentGateway, subOutbox, redisCache, log)
	// Subscription handlers
	subListPlansHandler := subQueries.NewListPlansHandler(planReader, redisCache, discardLogger)
	subHTTP := subInterfaces.NewHTTPHandler(subListPlansHandler, purchaseHandler, getSubscriptionStatus, cancelAutoRenew, enableAutoRewnew, renew, adminCreateHandler, adminGetHandler, adminListHandler, adminUpdateHandler, adminCancelHandler, adminExtendHandler)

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
		"description":        "Test Plan",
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
	ta := newTestApp(t, nil)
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
		assert.ElementsMatch(t, []string{"Plan A", "Plan C"}, titles)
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
		assert.ElementsMatch(t, []string{"Plan B"}, titles)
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
		assert.ElementsMatch(t, []string{"Plan A", "Plan C"}, titles)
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

func TestPurchase_E2E(t *testing.T) {
	// Helper to create a plan and return its ID.
	createPlan := func(ta *testApp, title, planType string, price int64, roles []string) int64 {
		body := map[string]interface{}{
			"title":              title,
			"type":               planType,
			"price_amount":       price,
			"allowed_roles":      roles,
			"renewal_discount":   0,
			"auto_renew_default": true,
			"description":        "Test Plan",
		}
		jsonBody, _ := json.Marshal(body)
		req := httptest.NewRequest("POST", "/api/v1/admin/plans", strings.NewReader(string(jsonBody)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-ID", adminID)
		req.Header.Set("X-User-Roles", "admin")
		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		if resp.StatusCode != fiber.StatusOK {
			t.Fatalf("failed to create plan: %v", resp.Status)
		}
		var response map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&response)
		require.NoError(t, err)
		data := response["data"].(map[string]interface{})
		return int64(data["id"].(float64))
	}

	// Helper to get subscription from DB.
	getSubscription := func(ta *testApp, subID string) (userID string, status string, txID string, err error) {
		err = ta.pool.QueryRow(context.Background(),
			"SELECT user_id, status, payment_transaction_id FROM subscription WHERE id=$1 AND deleted_at IS NULL",
			subID).Scan(&userID, &status, &txID)
		return
	}

	t.Run("successful purchase", func(t *testing.T) {
		// Setup app with success stub.
		stub := &subInfra.PaymentStub{
			ShouldFail:    false,
			TransactionID: "txn_dummy_123",
			RedirectURL:   "https://pay.example.com/redirect",
		}
		ta := newTestApp(t, stub)
		ctx := context.Background()
		ta.truncateTables(ctx)

		// Create a plan.
		planID := createPlan(ta, "Purchase Plan", "yearly", 10000, []string{"customer"})

		userID := "user-purchase-1"
		reqBody := map[string]interface{}{
			"plan_id":    planID,
			"auto_renew": true,
		}
		jsonBody, _ := json.Marshal(reqBody)
		req := httptest.NewRequest("POST", "/api/v1/subscriptions/purchase", strings.NewReader(string(jsonBody)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-ID", userID)
		req.Header.Set("X-User-Roles", "customer") // not required but can be passed

		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusCreated, resp.StatusCode)

		var response map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&response)
		require.NoError(t, err)

		data := response["data"].(map[string]interface{})
		assert.Equal(t, "txn_dummy_123", data["transaction_id"])
		assert.Equal(t, "https://pay.example.com/redirect", data["redirect_url"])

		// Verify subscription in DB: pending, with transaction ID.
		// We need to fetch the subscription ID from somewhere – it's not returned in the response.
		// We can find it by querying the latest subscription for the user.
		var subID string
		err = ta.pool.QueryRow(ctx,
			"SELECT id FROM subscription WHERE user_id=$1 AND deleted_at IS NULL ORDER BY created_at DESC LIMIT 1",
			userID).Scan(&subID)
		require.NoError(t, err)
		assert.NotEmpty(t, subID)

		dbUser, status, txID, err := getSubscription(ta, subID)
		require.NoError(t, err)
		assert.Equal(t, userID, dbUser)
		assert.Equal(t, "pending", status)
		assert.Equal(t, "txn_dummy_123", txID)
	})

	t.Run("error – user already has active subscription", func(t *testing.T) {
		stub := &subInfra.PaymentStub{
			ShouldFail:    false,
			TransactionID: "txn_dummy_123",
			RedirectURL:   "https://pay.example.com/redirect",
		}
		ta := newTestApp(t, stub)
		ctx := context.Background()
		ta.truncateTables(ctx)

		planID := createPlan(ta, "Plan A", "yearly", 10000, []string{"customer"})
		userID := "user-dup"

		// First, create an active subscription via admin.
		adminCreateBody := map[string]interface{}{
			"user_id": userID,
			"plan_id": planID,
		}
		jsonBody, _ := json.Marshal(adminCreateBody)
		adminReq := httptest.NewRequest("POST", "/api/v1/admin/subscriptions", strings.NewReader(string(jsonBody)))
		adminReq.Header.Set("Content-Type", "application/json")
		adminReq.Header.Set("X-User-ID", adminID)
		adminReq.Header.Set("X-User-Roles", "admin")
		adminResp, err := ta.app.Test(adminReq)
		require.NoError(t, err)
		defer adminResp.Body.Close()
		assert.Equal(t, fiber.StatusCreated, adminResp.StatusCode)

		// Now try to purchase again.
		purchaseBody := map[string]interface{}{
			"plan_id": planID,
		}
		jsonBody2, _ := json.Marshal(purchaseBody)
		req := httptest.NewRequest("POST", "/api/v1/subscriptions/purchase", strings.NewReader(string(jsonBody2)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-ID", userID)
		req.Header.Set("X-User-Roles", "customer")

		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusConflict, resp.StatusCode)
		var errResp map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&errResp)
		require.NoError(t, err)
		assert.Equal(t, appError.ErrActiveSubscriptionExists, errResp["code"])
	})

	t.Run("error – plan not found", func(t *testing.T) {
		stub := &subInfra.PaymentStub{ShouldFail: false}
		ta := newTestApp(t, stub)
		ctx := context.Background()
		ta.truncateTables(ctx)

		userID := "user-no-plan"
		reqBody := map[string]interface{}{
			"plan_id": 99999,
		}
		jsonBody, _ := json.Marshal(reqBody)
		req := httptest.NewRequest("POST", "/api/v1/subscriptions/purchase", strings.NewReader(string(jsonBody)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-ID", userID)
		req.Header.Set("X-User-Roles", "customer")

		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusNotFound, resp.StatusCode)
		var errResp map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&errResp)
		require.NoError(t, err)
		assert.Equal(t, appError.ErrPlanNotFound, errResp["code"])
	})

	t.Run("error – plan inactive", func(t *testing.T) {
		stub := &subInfra.PaymentStub{ShouldFail: false}
		ta := newTestApp(t, stub)
		ctx := context.Background()
		ta.truncateTables(ctx)

		// Create a plan and then deactivate it.
		planID := createPlan(ta, "Inactive Plan", "yearly", 10000, []string{"customer"})
		// Deactivate via admin.
		deactivateReq := httptest.NewRequest("PATCH", "/api/v1/admin/plans/"+strconv.FormatInt(planID, 10)+"/deactivate", nil)
		deactivateReq.Header.Set("X-User-ID", adminID)
		deactivateReq.Header.Set("X-User-Roles", "admin")
		deactivateResp, err := ta.app.Test(deactivateReq)
		require.NoError(t, err)
		deactivateResp.Body.Close()
		assert.Equal(t, fiber.StatusOK, deactivateResp.StatusCode)

		userID := "user-inactive-plan"
		reqBody := map[string]interface{}{
			"plan_id": planID,
		}
		jsonBody, _ := json.Marshal(reqBody)
		req := httptest.NewRequest("POST", "/api/v1/subscriptions/purchase", strings.NewReader(string(jsonBody)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-ID", userID)
		req.Header.Set("X-User-Roles", "customer")

		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusNotFound, resp.StatusCode)
		var errResp map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&errResp)
		require.NoError(t, err)
		assert.Equal(t, appError.ErrPlanNotFound, errResp["code"])
	})

	t.Run("error – missing user_id (unauthorized)", func(t *testing.T) {
		stub := &subInfra.PaymentStub{ShouldFail: false}
		ta := newTestApp(t, stub)
		ctx := context.Background()
		ta.truncateTables(ctx)

		planID := createPlan(ta, "Plan for auth", "yearly", 10000, []string{"customer"})
		reqBody := map[string]interface{}{
			"plan_id": planID,
		}
		jsonBody, _ := json.Marshal(reqBody)
		req := httptest.NewRequest("POST", "/api/v1/subscriptions/purchase", strings.NewReader(string(jsonBody)))
		req.Header.Set("Content-Type", "application/json")
		// No X-User-ID header

		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusUnauthorized, resp.StatusCode)
		var errResp map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&errResp)
		require.NoError(t, err)
		assert.Equal(t, appError.ErrUnauthorized, errResp["code"])
	})

	t.Run("error – payment gateway fails (stub failure)", func(t *testing.T) {
		stub := &subInfra.PaymentStub{
			ShouldFail: true,
		}
		ta := newTestApp(t, stub)
		ctx := context.Background()
		ta.truncateTables(ctx)

		planID := createPlan(ta, "Payment Fail Plan", "yearly", 10000, []string{"customer"})
		userID := "user-payment-fail"
		reqBody := map[string]interface{}{
			"plan_id": planID,
		}
		jsonBody, _ := json.Marshal(reqBody)
		req := httptest.NewRequest("POST", "/api/v1/subscriptions/purchase", strings.NewReader(string(jsonBody)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-ID", userID)
		req.Header.Set("X-User-Roles", "customer")

		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		// Should return internal server error (or bad request) because payment failed.
		// The handler returns a generic error with status 500.
		assert.Equal(t, fiber.StatusInternalServerError, resp.StatusCode)
		var errResp map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&errResp)
		require.NoError(t, err)
		assert.Equal(t, appError.ErrInternalServerError, errResp["code"])

		// Also verify that subscription was marked as failed (status cancelled?).
		// We need to get the subscription ID.
		var subID string
		err = ta.pool.QueryRow(ctx,
			"SELECT id FROM subscription WHERE user_id=$1 AND deleted_at IS NULL ORDER BY created_at DESC LIMIT 1",
			userID).Scan(&subID)
		require.NoError(t, err)
		var status string
		err = ta.pool.QueryRow(ctx, "SELECT status FROM subscription WHERE id=$1", subID).Scan(&status)
		require.NoError(t, err)
		assert.Equal(t, "cancelled", status) // MarkAsFailed sets status to cancelled
	})
}

func TestGetStatus_E2E(t *testing.T) {
	ta := newTestApp(t, nil)
	ctx := context.Background()
	ta.truncateTables(ctx)

	// Helper to create a plan via admin API and return its ID.
	createPlan := func(title, planType string, price int64, roles []string) int64 {
		body := map[string]interface{}{
			"title":              title,
			"type":               planType,
			"price_amount":       price,
			"allowed_roles":      roles,
			"renewal_discount":   0,
			"auto_renew_default": true,
			"description":        "Test Plan",
		}
		jsonBody, _ := json.Marshal(body)
		req := httptest.NewRequest("POST", "/api/v1/admin/plans", strings.NewReader(string(jsonBody)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-ID", adminID)
		req.Header.Set("X-User-Roles", "admin")
		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		if resp.StatusCode != fiber.StatusOK {
			t.Fatalf("failed to create plan: %v", resp.Status)
		}
		var response map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&response)
		require.NoError(t, err)
		data := response["data"].(map[string]interface{})
		// Plan returns a DTO with lowercase tags.
		return int64(data["id"].(float64))
	}

	// Helper to create a subscription via admin API and return its ID.
	// Handles both possible JSON keys: "ID" (domain) or "id" (DTO).
	createSubscription := func(userID string, planID int64) string {
		body := map[string]interface{}{
			"user_id": userID,
			"plan_id": planID,
		}
		jsonBody, _ := json.Marshal(body)
		req := httptest.NewRequest("POST", "/api/v1/admin/subscriptions", strings.NewReader(string(jsonBody)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-ID", adminID)
		req.Header.Set("X-User-Roles", "admin")
		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		if resp.StatusCode != fiber.StatusCreated {
			t.Fatalf("failed to create subscription: %v", resp.Status)
		}
		var response map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&response)
		require.NoError(t, err)
		data := response["data"].(map[string]interface{})
		// Try both uppercase and lowercase keys.
		if id, ok := data["ID"]; ok {
			return id.(string)
		}
		if id, ok := data["id"]; ok {
			return id.(string)
		}
		t.Fatalf("could not find ID in response: %+v", data)
		return ""
	}

	planID := createPlan("Test Plan", "monthly", 1000, []string{"customer"})

	t.Run("active subscription", func(t *testing.T) {
		userID := uuid.NewString()
		subID := createSubscription(userID, planID)

		req := httptest.NewRequest("GET", "/api/v1/subscriptions/status", nil)
		req.Header.Set("X-User-ID", userID)
		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusOK, resp.StatusCode)

		var response map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&response)
		require.NoError(t, err)
		data := response["data"].(map[string]interface{})

		assert.Equal(t, true, data["has_subscription"])
		assert.Equal(t, subID, data["id"])
		assert.Equal(t, "active", data["status"])
		assert.Equal(t, "Test Plan", data["plan_title"])
		assert.Equal(t, false, data["auto_renew_enabled"])
		assert.Equal(t, float64(1000), data["payment_amount"])
		assert.True(t, data["is_active"].(bool))
		assert.False(t, data["is_expired"].(bool))
		assert.False(t, data["is_cancelled"].(bool))
		daysRemaining, ok := data["days_remaining"].(float64)
		assert.True(t, ok)
		assert.Greater(t, daysRemaining, float64(0))
	})

	t.Run("expired subscription", func(t *testing.T) {
		userID := uuid.NewString()
		subID := createSubscription(userID, planID)

		// Update start_date, end_date, and status to 'expired'
		_, err := ta.pool.Exec(ctx, "UPDATE subscription SET start_date = NOW() - interval '2 days', end_date = NOW() - interval '1 day', status = 'expired' WHERE id = $1", subID)
		require.NoError(t, err)

		req := httptest.NewRequest("GET", "/api/v1/subscriptions/status", nil)
		req.Header.Set("X-User-ID", userID)
		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusOK, resp.StatusCode)

		var response map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&response)
		require.NoError(t, err)
		data := response["data"].(map[string]interface{})

		assert.Equal(t, true, data["has_subscription"])
		assert.Equal(t, true, data["is_expired"])
		assert.Equal(t, false, data["is_active"])
		assert.Equal(t, false, data["is_cancelled"])
		assert.Equal(t, "اشتراک شما منقضی شده است. لطفاً برای استفاده مجدد از امکانات ویژه، اشتراک خود را تمدید کنید.", data["message"])
	})

	t.Run("cancelled subscription", func(t *testing.T) {
		userID := uuid.NewString()
		subID := createSubscription(userID, planID)

		cancelReq := httptest.NewRequest("PATCH", "/api/v1/admin/subscriptions/"+subID+"/cancel", nil)
		cancelReq.Header.Set("X-User-ID", adminID)
		cancelReq.Header.Set("X-User-Roles", "admin")
		cancelResp, err := ta.app.Test(cancelReq)
		require.NoError(t, err)
		defer cancelResp.Body.Close()
		assert.Equal(t, fiber.StatusOK, cancelResp.StatusCode)

		req := httptest.NewRequest("GET", "/api/v1/subscriptions/status", nil)
		req.Header.Set("X-User-ID", userID)
		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusOK, resp.StatusCode)

		var response map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&response)
		require.NoError(t, err)
		data := response["data"].(map[string]interface{})

		assert.Equal(t, true, data["has_subscription"])
		assert.Equal(t, true, data["is_cancelled"])
		assert.Equal(t, false, data["is_active"])
		assert.Equal(t, false, data["is_expired"])
		assert.Equal(t, "اشتراک شما لغو شده است.", data["message"])
	})

	t.Run("no subscription", func(t *testing.T) {
		userID := uuid.NewString()
		req := httptest.NewRequest("GET", "/api/v1/subscriptions/status", nil)
		req.Header.Set("X-User-ID", userID)
		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusOK, resp.StatusCode)

		var response map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&response)
		require.NoError(t, err)
		data := response["data"].(map[string]interface{})

		assert.Equal(t, false, data["has_subscription"])
		assert.Equal(t, "No active subscription", data["message"])
	})

	t.Run("missing user_id", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/subscriptions/status", nil)
		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusUnauthorized, resp.StatusCode)
		var errResp map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&errResp)
		require.NoError(t, err)
		assert.Equal(t, appError.ErrUnauthorized, errResp["code"])
	})

	t.Run("plan not found", func(t *testing.T) {
		planID2 := createPlan("Temp Plan", "monthly", 500, []string{"customer"})
		userID := uuid.NewString()
		_ = createSubscription(userID, planID2)

		deactivateReq := httptest.NewRequest("PATCH", "/api/v1/admin/plans/"+strconv.FormatInt(planID2, 10)+"/deactivate", nil)
		deactivateReq.Header.Set("X-User-ID", adminID)
		deactivateReq.Header.Set("X-User-Roles", "admin")
		deactivateResp, err := ta.app.Test(deactivateReq)
		require.NoError(t, err)
		defer deactivateResp.Body.Close()
		assert.Equal(t, fiber.StatusOK, deactivateResp.StatusCode)

		req := httptest.NewRequest("GET", "/api/v1/subscriptions/status", nil)
		req.Header.Set("X-User-ID", userID)
		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusOK, resp.StatusCode)

		var response map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&response)
		require.NoError(t, err)
		data := response["data"].(map[string]interface{})

		assert.Equal(t, true, data["has_subscription"])
		assert.Equal(t, "", data["plan_title"])
	})
}

// CancelAutoRenew E2E tests

func TestCancelAutoRenew_E2E(t *testing.T) {
	ta := newTestApp(t, nil)
	ctx := context.Background()
	ta.truncateTables(ctx)

	// Helper to create a plan and return its ID.
	createPlan := func(title, planType string, price int64, roles []string) int64 {
		body := map[string]interface{}{
			"title":              title,
			"type":               planType,
			"price_amount":       price,
			"allowed_roles":      roles,
			"renewal_discount":   0,
			"auto_renew_default": true,
			"description":        "Test Plan",
		}
		jsonBody, _ := json.Marshal(body)
		req := httptest.NewRequest("POST", "/api/v1/admin/plans", strings.NewReader(string(jsonBody)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-ID", adminID)
		req.Header.Set("X-User-Roles", "admin")
		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		if resp.StatusCode != fiber.StatusOK {
			t.Fatalf("failed to create plan: %v", resp.Status)
		}
		var response map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&response)
		require.NoError(t, err)
		data := response["data"].(map[string]interface{})
		return int64(data["id"].(float64))
	}

	// Helper to create a subscription with explicit auto-renew setting.
	createSubscriptionWithAutoRenew := func(userID string, planID int64, autoRenew bool) string {
		body := map[string]interface{}{
			"user_id":    userID,
			"plan_id":    planID,
			"auto_renew": autoRenew,
		}
		jsonBody, _ := json.Marshal(body)
		req := httptest.NewRequest("POST", "/api/v1/admin/subscriptions", strings.NewReader(string(jsonBody)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-ID", adminID)
		req.Header.Set("X-User-Roles", "admin")
		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		if resp.StatusCode != fiber.StatusCreated {
			t.Fatalf("failed to create subscription: %v", resp.Status)
		}
		var response map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&response)
		require.NoError(t, err)
		data := response["data"].(map[string]interface{})
		return data["id"].(string)
	}

	planID := createPlan("Test Plan", "monthly", 1000, []string{"customer"})

	t.Run("success – cancel auto-renew", func(t *testing.T) {
		userID := uuid.NewString()
		subID := createSubscriptionWithAutoRenew(userID, planID, true) // enabled

		// Verify initially enabled
		var enabled bool
		err := ta.pool.QueryRow(ctx, "SELECT auto_renew_enabled FROM subscription WHERE id=$1", subID).Scan(&enabled)
		require.NoError(t, err)
		assert.True(t, enabled)

		req := httptest.NewRequest("POST", "/api/v1/subscriptions/auto-renew/cancel", nil)
		req.Header.Set("X-User-ID", userID)
		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusOK, resp.StatusCode)

		var response map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&response)
		require.NoError(t, err)
		data := response["data"].(map[string]interface{})
		assert.Equal(t, subID, data["id"])
		assert.Equal(t, false, data["auto_renew_enabled"])

		// Verify DB
		err = ta.pool.QueryRow(ctx, "SELECT auto_renew_enabled FROM subscription WHERE id=$1", subID).Scan(&enabled)
		require.NoError(t, err)
		assert.False(t, enabled)

		// Check outbox event
		var count int
		err = ta.pool.QueryRow(ctx, "SELECT COUNT(*) FROM outbox WHERE aggregate_id=$1 AND event_type='subscription.auto_renewal_disabled'", subID).Scan(&count)
		require.NoError(t, err)
		assert.Equal(t, 1, count)
	})

	t.Run("error – no active subscription", func(t *testing.T) {
		userID := uuid.NewString()
		req := httptest.NewRequest("POST", "/api/v1/subscriptions/auto-renew/cancel", nil)
		req.Header.Set("X-User-ID", userID)
		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusOK, resp.StatusCode)
		var errResp map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&errResp)
		require.NoError(t, err)
		assert.Equal(t, appError.ErrNoActiveSubscription, errResp["code"])
	})

	t.Run("error – auto-renew already disabled", func(t *testing.T) {
		userID := uuid.NewString()
		_ = createSubscriptionWithAutoRenew(userID, planID, false) // disabled

		req := httptest.NewRequest("POST", "/api/v1/subscriptions/auto-renew/cancel", nil)
		req.Header.Set("X-User-ID", userID)
		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusBadRequest, resp.StatusCode)
		var errResp map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&errResp)
		require.NoError(t, err)
		assert.Equal(t, appError.ErrAutoRenewAlreadyDisabled, errResp["code"])
	})

	t.Run("error – missing user_id", func(t *testing.T) {
		req := httptest.NewRequest("POST", "/api/v1/subscriptions/auto-renew/cancel", nil)
		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusUnauthorized, resp.StatusCode)
		var errResp map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&errResp)
		require.NoError(t, err)
		assert.Equal(t, appError.ErrUnauthorized, errResp["code"])
	})
}

// EnableAutoRenew E2E tests

func TestEnableAutoRenew_E2E(t *testing.T) {
	ta := newTestApp(t, nil)
	ctx := context.Background()
	ta.truncateTables(ctx)

	// Helpers (reuse from above or define within)
	createPlan := func(title, planType string, price int64, roles []string) int64 {
		body := map[string]interface{}{
			"title":              title,
			"type":               planType,
			"price_amount":       price,
			"allowed_roles":      roles,
			"renewal_discount":   0,
			"auto_renew_default": true,
			"description":        "Test Plan",
		}
		jsonBody, _ := json.Marshal(body)
		req := httptest.NewRequest("POST", "/api/v1/admin/plans", strings.NewReader(string(jsonBody)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-ID", adminID)
		req.Header.Set("X-User-Roles", "admin")
		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		if resp.StatusCode != fiber.StatusOK {
			t.Fatalf("failed to create plan: %v", resp.Status)
		}
		var response map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&response)
		require.NoError(t, err)
		data := response["data"].(map[string]interface{})
		return int64(data["id"].(float64))
	}

	createSubscriptionWithAutoRenew := func(userID string, planID int64, autoRenew bool) string {
		body := map[string]interface{}{
			"user_id":    userID,
			"plan_id":    planID,
			"auto_renew": autoRenew,
		}
		jsonBody, _ := json.Marshal(body)
		req := httptest.NewRequest("POST", "/api/v1/admin/subscriptions", strings.NewReader(string(jsonBody)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-ID", adminID)
		req.Header.Set("X-User-Roles", "admin")
		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		if resp.StatusCode != fiber.StatusCreated {
			t.Fatalf("failed to create subscription: %v", resp.Status)
		}
		var response map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&response)
		require.NoError(t, err)
		data := response["data"].(map[string]interface{})
		return data["id"].(string)
	}

	planID := createPlan("Test Plan", "monthly", 1000, []string{"customer"})

	t.Run("success – enable auto-renew", func(t *testing.T) {
		userID := uuid.NewString()
		subID := createSubscriptionWithAutoRenew(userID, planID, false) // disabled

		// Verify initially disabled
		var enabled bool
		err := ta.pool.QueryRow(ctx, "SELECT auto_renew_enabled FROM subscription WHERE id=$1", subID).Scan(&enabled)
		require.NoError(t, err)
		assert.False(t, enabled)

		body := map[string]interface{}{}
		jsonBody, _ := json.Marshal(body)
		req := httptest.NewRequest("POST", "/api/v1/subscriptions/auto-renew/enable", strings.NewReader(string(jsonBody)))
		req.Header.Set("X-User-ID", userID)
		req.Header.Set("Content-Type", "application/json")
		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusOK, resp.StatusCode)

		var response map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&response)
		require.NoError(t, err)
		data := response["data"].(map[string]interface{})
		assert.Equal(t, subID, data["id"])
		assert.Equal(t, true, data["auto_renew_enabled"])

		// Verify DB
		err = ta.pool.QueryRow(ctx, "SELECT auto_renew_enabled FROM subscription WHERE id=$1", subID).Scan(&enabled)
		require.NoError(t, err)
		assert.True(t, enabled)

		// No event should be emitted for enable (as per domain)
		var count int
		err = ta.pool.QueryRow(ctx, "SELECT COUNT(*) FROM outbox WHERE aggregate_id=$1", subID).Scan(&count)
		require.NoError(t, err)
		assert.Equal(t, 0, count)
	})

	t.Run("error – no active subscription", func(t *testing.T) {
		userID := uuid.NewString()
		body := map[string]interface{}{}
		jsonBody, _ := json.Marshal(body)
		req := httptest.NewRequest("POST", "/api/v1/subscriptions/auto-renew/enable", strings.NewReader(string(jsonBody)))
		req.Header.Set("X-User-ID", userID)
		req.Header.Set("Content-Type", "application/json")
		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusOK, resp.StatusCode)
		var errResp map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&errResp)
		require.NoError(t, err)
		assert.Equal(t, appError.ErrNoActiveSubscription, errResp["code"])
	})

	t.Run("error – auto-renew already enabled", func(t *testing.T) {
		userID := uuid.NewString()
		_ = createSubscriptionWithAutoRenew(userID, planID, true) // enabled

		body := map[string]interface{}{}
		jsonBody, _ := json.Marshal(body)
		req := httptest.NewRequest("POST", "/api/v1/subscriptions/auto-renew/enable", strings.NewReader(string(jsonBody)))
		req.Header.Set("X-User-ID", userID)
		req.Header.Set("Content-Type", "application/json")
		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusBadRequest, resp.StatusCode)
		var errResp map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&errResp)
		require.NoError(t, err)
		assert.Equal(t, appError.ErrAutoRenewAlreadyEnabled, errResp["code"])
	})

	t.Run("error – missing user_id", func(t *testing.T) {
		body := map[string]interface{}{}
		jsonBody, _ := json.Marshal(body)
		req := httptest.NewRequest("POST", "/api/v1/subscriptions/auto-renew/enable", strings.NewReader(string(jsonBody)))
		req.Header.Set("Content-Type", "application/json")
		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusUnauthorized, resp.StatusCode)
		var errResp map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&errResp)
		require.NoError(t, err)
		assert.Equal(t, appError.ErrUnauthorized, errResp["code"])
	})
}

// Renew E2E tests
func TestRenew_E2E(t *testing.T) {
	// Helper to create a plan and return its ID.
	createPlan := func(ta *testApp, title, planType string, price int64, roles []string) int64 {
		body := map[string]interface{}{
			"title":              title,
			"type":               planType,
			"price_amount":       price,
			"allowed_roles":      roles,
			"renewal_discount":   0,
			"auto_renew_default": true,
			"description":        "Test Plan",
		}
		jsonBody, _ := json.Marshal(body)
		req := httptest.NewRequest("POST", "/api/v1/admin/plans", strings.NewReader(string(jsonBody)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-ID", adminID)
		req.Header.Set("X-User-Roles", "admin")
		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		if resp.StatusCode != fiber.StatusOK {
			t.Fatalf("failed to create plan: %v", resp.Status)
		}
		var response map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&response)
		require.NoError(t, err)
		data := response["data"].(map[string]interface{})
		return int64(data["id"].(float64))
	}

	// Helper to create an active subscription via admin API.
	createActiveSubscription := func(ta *testApp, userID string, planID int64, autoRenew bool) string {
		body := map[string]interface{}{
			"user_id":    userID,
			"plan_id":    planID,
			"auto_renew": autoRenew,
		}
		jsonBody, _ := json.Marshal(body)
		req := httptest.NewRequest("POST", "/api/v1/admin/subscriptions", strings.NewReader(string(jsonBody)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-ID", adminID)
		req.Header.Set("X-User-Roles", "admin")
		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		if resp.StatusCode != fiber.StatusCreated {
			t.Fatalf("failed to create subscription: %v", resp.Status)
		}
		var response map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&response)
		require.NoError(t, err)
		data := response["data"].(map[string]interface{})
		return data["id"].(string)
	}

	// Helper to update subscription end_date to a specific offset (for discount testing).
	updateEndDate := func(ta *testApp, subID string, daysOffset int) {
		_, err := ta.pool.Exec(context.Background(),
			"UPDATE subscription SET end_date = NOW() + ($1 * INTERVAL '1 day') WHERE id = $2",
			daysOffset, subID)
		require.NoError(t, err)
	}

	t.Run("successful renewal with discount", func(t *testing.T) {
		// Setup app with success stub.
		stub := &subInfra.PaymentStub{
			ShouldFail:    false,
			TransactionID: "txn_renew_123",
			RedirectURL:   "https://pay.example.com/renew/123",
		}
		ta := newTestApp(t, stub)
		ctx := context.Background()
		ta.truncateTables(ctx)

		// Create a plan with discount.
		planID := createPlan(ta, "Renew Plan", "yearly", 10000, []string{"customer"})
		// Create an active subscription.
		userID := "user-renew-1"
		subID := createActiveSubscription(ta, userID, planID, true)

		// Set end date within discount window (5 days from now).
		updateEndDate(ta, subID, 5)

		// Call renew endpoint.
		reqBody := map[string]interface{}{} // plan_id omitted → use current plan
		jsonBody, _ := json.Marshal(reqBody)
		req := httptest.NewRequest("POST", "/api/v1/subscriptions/renew", strings.NewReader(string(jsonBody)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-ID", userID)
		req.Header.Set("X-User-Roles", "customer")

		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusOK, resp.StatusCode)

		var response map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&response)
		require.NoError(t, err)

		data := response["data"].(map[string]interface{})
		assert.Equal(t, "txn_renew_123", data["transaction_id"])
		assert.Equal(t, "https://pay.example.com/renew/123", data["redirect_url"])

		// Verify subscription in DB: payment_transaction_id updated.
		var txID string
		err = ta.pool.QueryRow(ctx, "SELECT payment_transaction_id FROM subscription WHERE id=$1", subID).Scan(&txID)
		require.NoError(t, err)
		assert.Equal(t, "txn_renew_123", txID)

		// Verify no outbox event yet (renewal not confirmed).
		var count int
		err = ta.pool.QueryRow(ctx, "SELECT COUNT(*) FROM outbox WHERE aggregate_id=$1 AND event_type='subscription.renewed'", subID).Scan(&count)
		require.NoError(t, err)
		assert.Equal(t, 0, count)
	})

	t.Run("successful renewal with different plan", func(t *testing.T) {
		stub := &subInfra.PaymentStub{
			ShouldFail:    false,
			TransactionID: "txn_renew_456",
			RedirectURL:   "https://pay.example.com/renew/456",
		}
		ta := newTestApp(t, stub)
		ctx := context.Background()
		ta.truncateTables(ctx)

		// Create two plans.
		plan1ID := createPlan(ta, "Plan Old", "monthly", 5000, []string{"customer"})
		plan2ID := createPlan(ta, "Plan New", "monthly", 8000, []string{"customer"})

		// Create active subscription with plan1.
		userID := "user-renew-2"
		subID := createActiveSubscription(ta, userID, plan1ID, true)

		// Set end date within discount window.
		updateEndDate(ta, subID, 5)

		// Renew with plan2.
		reqBody := map[string]interface{}{"plan_id": plan2ID}
		jsonBody, _ := json.Marshal(reqBody)
		req := httptest.NewRequest("POST", "/api/v1/subscriptions/renew", strings.NewReader(string(jsonBody)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-ID", userID)
		req.Header.Set("X-User-Roles", "customer")

		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusOK, resp.StatusCode)

		var response map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&response)
		require.NoError(t, err)

		data := response["data"].(map[string]interface{})
		assert.Equal(t, "txn_renew_456", data["transaction_id"])
		assert.Equal(t, "https://pay.example.com/renew/456", data["redirect_url"])

		// Verify subscription payment_transaction_id updated.
		var txID string
		err = ta.pool.QueryRow(ctx, "SELECT payment_transaction_id FROM subscription WHERE id=$1", subID).Scan(&txID)
		require.NoError(t, err)
		assert.Equal(t, "txn_renew_456", txID)

		// Plan ID should remain the old one until confirmation.
		var planID int64
		err = ta.pool.QueryRow(ctx, "SELECT plan_id FROM subscription WHERE id=$1", subID).Scan(&planID)
		require.NoError(t, err)
		assert.Equal(t, plan1ID, planID)
	})

	t.Run("error – no active subscription", func(t *testing.T) {
		stub := &subInfra.PaymentStub{ShouldFail: false}
		ta := newTestApp(t, stub)
		ctx := context.Background()
		ta.truncateTables(ctx)

		userID := "user-no-sub"
		reqBody := map[string]interface{}{}
		jsonBody, _ := json.Marshal(reqBody)
		req := httptest.NewRequest("POST", "/api/v1/subscriptions/renew", strings.NewReader(string(jsonBody)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-ID", userID)
		req.Header.Set("X-User-Roles", "customer")

		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusOK, resp.StatusCode)
		var errResp map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&errResp)
		require.NoError(t, err)
		assert.Equal(t, appError.ErrNoActiveSubscription, errResp["code"])
	})

	t.Run("error – subscription already expired", func(t *testing.T) {
		stub := &subInfra.PaymentStub{ShouldFail: false}
		ta := newTestApp(t, stub)
		ctx := context.Background()
		ta.truncateTables(ctx)

		planID := createPlan(ta, "Expired Plan", "monthly", 5000, []string{"customer"})
		userID := "user-expired"
		subID := createActiveSubscription(ta, userID, planID, true)

		// Set both start_date and end_date to past (end_date > start_date).
		_, err := ta.pool.Exec(ctx, "UPDATE subscription SET start_date = NOW() - interval '2 days', end_date = NOW() - interval '1 day' WHERE id = $1", subID)
		require.NoError(t, err)

		reqBody := map[string]interface{}{}
		jsonBody, _ := json.Marshal(reqBody)
		req := httptest.NewRequest("POST", "/api/v1/subscriptions/renew", strings.NewReader(string(jsonBody)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-ID", userID)
		req.Header.Set("X-User-Roles", "customer")

		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusBadRequest, resp.StatusCode)
		var errResp map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&errResp)
		require.NoError(t, err)
		assert.Equal(t, appError.ErrCannotRenewExpired, errResp["code"])
	})

	t.Run("error – plan not found", func(t *testing.T) {
		stub := &subInfra.PaymentStub{ShouldFail: false}
		ta := newTestApp(t, stub)
		ctx := context.Background()
		ta.truncateTables(ctx)

		planID := createPlan(ta, "Temp Plan", "monthly", 5000, []string{"customer"})
		userID := "user-plan-not-found"
		subID := createActiveSubscription(ta, userID, planID, true)

		// Set end date within window.
		updateEndDate(ta, subID, 5)

		// Renew with a non-existent plan.
		reqBody := map[string]interface{}{"plan_id": 99999}
		jsonBody, _ := json.Marshal(reqBody)
		req := httptest.NewRequest("POST", "/api/v1/subscriptions/renew", strings.NewReader(string(jsonBody)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-ID", userID)
		req.Header.Set("X-User-Roles", "customer")

		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusNotFound, resp.StatusCode)
		var errResp map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&errResp)
		require.NoError(t, err)
		assert.Equal(t, appError.ErrPlanNotFound, errResp["code"])
	})

	t.Run("error – plan inactive", func(t *testing.T) {
		stub := &subInfra.PaymentStub{ShouldFail: false}
		ta := newTestApp(t, stub)
		ctx := context.Background()
		ta.truncateTables(ctx)

		planID := createPlan(ta, "Inactive Plan", "monthly", 5000, []string{"customer"})
		userID := "user-inactive-plan"
		subID := createActiveSubscription(ta, userID, planID, true)

		// Set end date within discount window.
		updateEndDate(ta, subID, 5)

		// Deactivate the plan.
		deactivateReq := httptest.NewRequest("PATCH", "/api/v1/admin/plans/"+strconv.FormatInt(planID, 10)+"/deactivate", nil)
		deactivateReq.Header.Set("X-User-ID", adminID)
		deactivateReq.Header.Set("X-User-Roles", "admin")
		deactivateResp, err := ta.app.Test(deactivateReq)
		require.NoError(t, err)
		deactivateResp.Body.Close()
		assert.Equal(t, fiber.StatusOK, deactivateResp.StatusCode)

		// Try to renew.
		reqBody := map[string]interface{}{} // use current plan (which is inactive)
		jsonBody, _ := json.Marshal(reqBody)
		req := httptest.NewRequest("POST", "/api/v1/subscriptions/renew", strings.NewReader(string(jsonBody)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-ID", userID)
		req.Header.Set("X-User-Roles", "customer")

		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusNotFound, resp.StatusCode)
		var errResp map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&errResp)
		require.NoError(t, err)
		assert.Equal(t, appError.ErrPlanNotFound, errResp["code"])
	})

	t.Run("error – payment gateway fails", func(t *testing.T) {
		stub := &subInfra.PaymentStub{
			ShouldFail: true,
		}
		ta := newTestApp(t, stub)
		ctx := context.Background()
		ta.truncateTables(ctx)

		planID := createPlan(ta, "Payment Fail Plan", "monthly", 5000, []string{"customer"})
		userID := "user-payment-fail-renew"
		subID := createActiveSubscription(ta, userID, planID, true)
		updateEndDate(ta, subID, 5)

		reqBody := map[string]interface{}{}
		jsonBody, _ := json.Marshal(reqBody)
		req := httptest.NewRequest("POST", "/api/v1/subscriptions/renew", strings.NewReader(string(jsonBody)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-ID", userID)
		req.Header.Set("X-User-Roles", "customer")

		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusInternalServerError, resp.StatusCode)
		var errResp map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&errResp)
		require.NoError(t, err)
		assert.Equal(t, appError.ErrInternalServerError, errResp["code"])
	})

	t.Run("error – missing user_id", func(t *testing.T) {
		stub := &subInfra.PaymentStub{ShouldFail: false}
		ta := newTestApp(t, stub)
		ctx := context.Background()
		ta.truncateTables(ctx)

		reqBody := map[string]interface{}{}
		jsonBody, _ := json.Marshal(reqBody)
		req := httptest.NewRequest("POST", "/api/v1/subscriptions/renew", strings.NewReader(string(jsonBody)))
		req.Header.Set("Content-Type", "application/json")
		// No X-User-ID header

		resp, err := ta.app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, fiber.StatusUnauthorized, resp.StatusCode)
		var errResp map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&errResp)
		require.NoError(t, err)
		assert.Equal(t, appError.ErrUnauthorized, errResp["code"])
	})
}
