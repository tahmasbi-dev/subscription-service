package logger

import (
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/requestid"
)

// RequestLoggerMiddleware logs requests
func RequestLoggerMiddleware(logger *slog.Logger) fiber.Handler {
	return func(c fiber.Ctx) error {
		start := time.Now()

		// request ID get or create
		reqID := c.Locals("request_id")
		if reqID == nil {
			reqID = requestid.New()
			c.Locals("request_id", reqID)
		}

		// request_id
		reqLogger := WithRequestID(logger, reqID.(string))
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
