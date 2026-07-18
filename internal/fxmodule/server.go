package fxmodule

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	planInterfaces "subscription-service/internal/plan/interfaces"
	subInterfaces "subscription-service/internal/subscription/interfaces"
	"subscription-service/pkg/logger"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/recover"
	"github.com/gofiber/fiber/v3/middleware/requestid"
	"go.uber.org/fx"

	"subscription-service/internal/router"
)

// ServerParams defines dependencies for the server module.
type ServerParams struct {
	fx.In

	Lifecycle        fx.Lifecycle
	Log              *slog.Logger
	Config           *Config
	PlanHTTP         *planInterfaces.HTTPHandler
	SubscriptionHTTP *subInterfaces.HTTPHandler
}

// ProvideServer creates and manages the HTTP server.
func ProvideServer(params ServerParams) {
	// Create logger from config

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

	// Routes
	router.Setup(app, params.PlanHTTP, params.SubscriptionHTTP)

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
			//shutdownCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
			//defer cancel()
			return app.Shutdown()
		},
	})

}

// ServerModule provides the HTTP server.
var ServerModule = fx.Module("server",
	fx.Invoke(ProvideServer),
)
