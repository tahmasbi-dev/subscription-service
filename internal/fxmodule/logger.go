package fxmodule

import (
	"log/slog"
	"subscription-service/pkg/logger"

	"go.uber.org/fx"
)

type LoggerParams struct {
	fx.In
	Config *Config
}

type LoggerResult struct {
	fx.Out
	Logger *slog.Logger
}

// ProvideLogger creates a structured logger.
func ProvideLogger(params LoggerParams) LoggerResult {
	log := logger.New(logger.Config{
		Level: params.Config.Logging.LogLevel,
	})
	log = log.With(slog.String("service", "subscription-service"))
	return LoggerResult{
		Logger: log,
	}
}

// LoggerModule provides the logger.
var LoggerModule = fx.Module("logger",
	fx.Provide(ProvideLogger),
)
