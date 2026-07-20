package router

import (
	_ "subscription-service/docs"
	"subscription-service/internal/common/middleware"
	planHandler "subscription-service/internal/plan/interfaces"
	subHandler "subscription-service/internal/subscription/interfaces"

	"github.com/gofiber/fiber/v3"
)

// Setup configures all routes for the application.
func Setup(
	app *fiber.App,
	planHTTP *planHandler.HTTPHandler,
	subHTTP *subHandler.HTTPHandler,
) {

	// Swagger documentation

	// Serve the swagger.json file
	app.Get("/docs/swagger.json", func(c fiber.Ctx) error {
		return c.SendFile("./docs/swagger.json")
	})

	// Serve Swagger UI HTML
	app.Get("/swagger", func(c fiber.Ctx) error {
		html := `<!DOCTYPE html>
<html>
<head>
  <meta charset="UTF-8">
  <title>Subscription Service API</title>
  <link rel="stylesheet" type="text/css" href="https://cdn.jsdelivr.net/npm/swagger-ui-dist@5/swagger-ui.css">
  <script src="https://cdn.jsdelivr.net/npm/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
  <style>
    body { margin: 0; padding: 0; }
  </style>
</head>
<body>
  <div id="swagger-ui"></div>
  <script>
    window.onload = function() {
      SwaggerUIBundle({
        url: "/docs/swagger.json",
        dom_id: "#swagger-ui",
        presets: [SwaggerUIBundle.presets.apis],
        layout: "BaseLayout",
        deepLinking: true
      });
    };
  </script>
</body>
</html>`
		return c.Type("html").SendString(html)
	})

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
		user.Post("/purchase", subHTTP.Purchase)
		user.Get("/status", subHTTP.GetStatus)
		user.Post("/auto-renew/cancel", subHTTP.CancelAutoRenew)
		user.Post("/auto-renew/enable", subHTTP.EnableAutoRenew)
		user.Post("/renew", subHTTP.Renew)
	}
}
