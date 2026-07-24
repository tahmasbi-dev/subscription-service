package fxmodule

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"subscription-service/pkg/logger"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humafiber"
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/recover"
	"github.com/gofiber/fiber/v3/middleware/requestid"
	"go.uber.org/fx"
)

// ServerParams defines dependencies for the server module.
type ServerParams struct {
	fx.In

	Lifecycle fx.Lifecycle
	Log       *slog.Logger
	Config    *Config
}

type ServerResult struct {
	fx.Out

	App *fiber.App
	API huma.API
}

// ProvideServer creates and manages the HTTP server.
func ProvideServer(params ServerParams) (ServerResult, error) {
	app := fiber.New(fiber.Config{
		ReadTimeout:  params.Config.Server.ReadTimeout,
		WriteTimeout: params.Config.Server.WriteTimeout,
		IdleTimeout:  params.Config.Server.IdleTimeout,
		ErrorHandler: func(c fiber.Ctx, err error) error {
			l := logger.GetCtxLogger(c)
			l.Error("unhandled error",
				slog.String("error", err.Error()),
				slog.String("path", c.Path()),
				slog.String("method", c.Method()),
			)
			if strings.EqualFold(err.Error(), "Not Found") {
				return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
					"code":    "NOT_FOUND",
					"message": "یافت نشد",
				})
			}
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"code":    "INTERNAL_SERVER_ERROR",
				"message": "خطای سیستمی رخ داده است",
			})
		},
	})

	// Middleware
	app.Use(requestid.New())
	app.Use(logger.RequestLoggerMiddleware(params.Log))
	app.Use(recover.New())

	// Create Huma API
	config := huma.DefaultConfig("Subscription Service API", "1.0.0")
	config.DocsPath = "/docs"
	config.OpenAPIPath = "/openapi.json"
	// security schemes for the required headers
	config.OpenAPI.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		"UserIDHeader": {
			Type:        "apiKey",
			In:          "header",
			Name:        "X-User-ID",
			Description: "User ID from API Gateway (e.g., user-123)",
		},
		"UserRolesHeader": {
			Type:        "apiKey",
			In:          "header",
			Name:        "X-User-Roles",
			Description: "Comma-separated roles (e.g., admin,customer)",
		},
	}
	config.OpenAPI.Security = []map[string][]string{
		{
			"UserIDHeader":    {},
			"UserRolesHeader": {},
		},
	}
	config.OpenAPI.Info.Title = "Subscription Service API"
	config.OpenAPI.Info.Description = "API for managing membership plans and subscriptions. Authentication is handled by the API Gateway, which sets X-User-ID and X-User-Roles headers."
	config.OpenAPI.Info.Contact = &huma.Contact{
		Name:  "Support",
		Email: "support@example.com",
	}
	config.Servers = []*huma.Server{
		{URL: "http://localhost:8080"},
	}

	api := humafiber.New(app, config)

	// Health check – Fiber route
	app.Get("/api/health", func(c fiber.Ctx) error {
		return c.JSON(fiber.Map{"status": "ok"})
	})

	params.Lifecycle.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			params.Log.Info("starting HTTP server", "port", params.Config.Server.Port)
			go func() {
				if err := app.Listen(fmt.Sprintf(":%s", params.Config.Server.Port)); err != nil && !errors.Is(err, http.ErrServerClosed) {
					params.Log.Error("server error", "error", err)
				}
			}()
			return nil
		},
		OnStop: func(ctx context.Context) error {
			params.Log.Info("shutting down HTTP server")
			return app.Shutdown()
		},
	})

	return ServerResult{
		App: app,
		API: api,
	}, nil
}

// ServerModule provides the HTTP server
var ServerModule = fx.Module(
	"server",
	fx.Provide(ProvideServer),
)
