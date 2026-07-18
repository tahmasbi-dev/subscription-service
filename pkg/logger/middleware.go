package logger

import (
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
)

// RequestLoggerMiddleware logs requests
func RequestLoggerMiddleware(logger *slog.Logger) fiber.Handler {
	return func(c fiber.Ctx) error {
		start := time.Now()

		// Get request ID from locals (set by requestid middleware)
		reqID, ok := c.Locals("request_id").(string)
		if !ok || reqID == "" {
			// Fallback: generate a new UUID
			reqID = uuid.New().String()
			c.Locals("request_id", reqID)
		}

		reqLogger := WithRequestID(logger, reqID)
		SetCtxLogger(c, reqLogger)

		err := c.Next()

		status := c.Response().StatusCode()
		latency := time.Since(start)

		attrs := []any{
			slog.String("method", c.Method()),
			slog.String("path", c.Path()),
			slog.Int("status", status),
			slog.Duration("latency", latency),
			slog.String("client_ip", c.IP()),
			slog.String("user_agent", c.Get("User-Agent")),
		}

		log := reqLogger.With(attrs...)
		switch {
		case status >= 500:
			log.Error("request failed")
		case status >= 400:
			log.Warn("client error")
		default:
			log.Info("request handled")
		}

		return err
	}
}
