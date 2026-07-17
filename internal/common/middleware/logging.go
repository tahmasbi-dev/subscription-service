package middleware

import (
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/requestid"

	"subscription-service/pkg/logger"
)

// RequestLogger returns a Fiber middleware that logs incoming requests.
func RequestLogger(log *slog.Logger) fiber.Handler {
	return func(c fiber.Ctx) error {
		start := time.Now()

		// Generate or retrieve request ID from Fiber's requestid middleware
		reqID := c.Locals("request_id")
		if reqID == nil {
			reqID = requestid.New() // fallback if middleware not used
			c.Locals("request_id", reqID)
		}

		// Create a logger with request ID for this request
		reqLogger := logger.WithRequestID(log, reqID.(string))

		// Store logger in context for downstream handlers
		c.Locals("logger", reqLogger)

		// Process request
		err := c.Next()

		// Log after response
		status := c.Response().StatusCode()
		latency := time.Since(start)

		// Build log attributes
		attrs := []any{
			slog.String("method", c.Method()),
			slog.String("path", c.Path()),
			slog.Int("status", status),
			slog.Duration("latency", latency),
			slog.String("client_ip", c.IP()),
			slog.String("user_agent", c.Get("User-Agent")),
		}

		// Log with appropriate level based on status
		logger := reqLogger.With(attrs...)
		switch {
		case status >= 500:
			logger.Error("request failed")
		case status >= 400:
			logger.Warn("client error")
		default:
			logger.Info("request handled")
		}

		return err
	}
}
