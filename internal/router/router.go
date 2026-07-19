package router

import (
	"github.com/gofiber/fiber/v3"

	"subscription-service/internal/common/middleware"
	planHandler "subscription-service/internal/plan/interfaces"
	subHandler "subscription-service/internal/subscription/interfaces"
)

// Setup configures all routes for the application.
func Setup(
	app *fiber.App,
	planHTTP *planHandler.HTTPHandler,
	subHTTP *subHandler.HTTPHandler,
) {
	api := app.Group("/api")

	// health check
	api.Get("/health", func(c fiber.Ctx) error {
		return c.JSON(fiber.Map{"status": "ok"})
	})

	v1 := api.Group("/v1")

	// admin routes
	admin := v1.Group("/admin", middleware.AuthMiddleware(), middleware.AdminMiddleware())
	{
		admin.Post("/plans", planHTTP.CreatePlan)
		admin.Get("/plans", planHTTP.ListPlans)
		admin.Get("/plans/by-title", planHTTP.GetPlanByTitle)
		admin.Get("/plans/:id<int>", planHTTP.GetPlan)
		admin.Put("/plans/:id<int>", planHTTP.UpdatePlan)
		admin.Patch("/plans/:id<int>/deactivate", planHTTP.DeactivatePlan)
		admin.Patch("/plans/:id<int>/restore", planHTTP.RestorePlan)

		admin.Post("/subscriptions", subHTTP.CreateSubscription)
		admin.Get("/subscriptions/:id", subHTTP.GetSubscription)
		admin.Get("/subscriptions", subHTTP.ListSubscriptions)
		admin.Put("/subscriptions/:id", subHTTP.UpdateSubscription)
		admin.Patch("/subscriptions/:id/cancel", subHTTP.CancelSubscription)
		admin.Patch("/subscriptions/:id/extend", subHTTP.ExtendSubscription)
	}

	// user routes
	user := v1.Group("/subscriptions", middleware.AuthMiddleware())

	{
		user.Get("/plans", subHTTP.ListPlans)
		//user.Get("/status", subHTTP.GetStatus)
		//user.Post("/purchase", subHTTP.Purchase)
		//user.Post("/renew", subHTTP.Renew)
		//user.Post("/auto-renew/cancel", subHTTP.CancelAutoRenew)
		//user.Post("/auto-renew/enable", subHTTP.EnableAutoRenew)
	}
}
