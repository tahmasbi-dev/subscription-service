package fxmodule

import (
	"context"
	"log/slog"
	"os"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"go.uber.org/fx"
)

func RunMigrations(lc fx.Lifecycle, cfg *Config, logger *slog.Logger) {
	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			if cfg.Environment.Development || os.Getenv("SKIP_MIGRATIONS") == "true" {
				logger.Info("skipping migrations")
				return nil
			}

			logger.Info("running database migrations")

			m, err := migrate.New("file://migrations", cfg.Database.URL)
			if err != nil {
				logger.Error("failed to create migration instance", "error", err)
				return err
			}
			defer m.Close()

			if err := m.Up(); err != nil && err != migrate.ErrNoChange {
				logger.Error("migration failed", "error", err)
				return err
			}

			logger.Info("migrations applied successfully")
			return nil
		},
	})
}

var MigrationModule = fx.Module("migration",
	fx.Invoke(RunMigrations),
)
