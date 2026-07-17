package logger

import (
	"context"
	"log/slog"

	"github.com/gofiber/fiber/v3"
)

type contextKey string

const loggerKey contextKey = "logger"

// WithContext puts a logger in context (for non-fiber)
func WithContext(ctx context.Context, logger *slog.Logger) context.Context {
	return context.WithValue(ctx, loggerKey, logger)
}

// FromContext returns logger from context, or fallback if none exists.
func FromContext(ctx context.Context, fallback *slog.Logger) *slog.Logger {
	if logger, ok := ctx.Value(loggerKey).(*slog.Logger); ok {
		return logger
	}
	return fallback
}

// SetCtxLogger sets logger in fiber locals
func SetCtxLogger(c fiber.Ctx, logger *slog.Logger) {
	c.Locals("logger", logger)
}

// GetCtxLogger gets logger from fiber locals
func GetCtxLogger(c fiber.Ctx) *slog.Logger {
	if logger, ok := c.Locals("logger").(*slog.Logger); ok {
		return logger
	}
	return slog.Default()
}
