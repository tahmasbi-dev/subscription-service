package fxmodule

import (
	"context"
	"log/slog"
	"time"

	"go.uber.org/fx"

	"subscription-service/internal/subscription/application"
)

func RunCancelPending(lc fx.Lifecycle, handler *application.CancelPendingSubscriptionsHandler, logger *slog.Logger) {
	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			go func() {
				ticker := time.NewTicker(30 * time.Minute)
				defer ticker.Stop()
				for {
					select {
					case <-ticker.C:
						if err := handler.Run(ctx); err != nil {
							logger.Error("cancel pending cron failed", "error", err)
						}
					case <-ctx.Done():
						return
					}
				}
			}()
			return nil
		},
	})
}

func RunExpirationNotifications(lc fx.Lifecycle, handler *application.ExpirationNotificationHandler, logger *slog.Logger) {
	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			go func() {
				// Calculate next 09:00 AM
				now := time.Now()
				next := time.Date(now.Year(), now.Month(), now.Day(), 9, 0, 0, 0, now.Location())
				if now.After(next) {
					next = next.Add(24 * time.Hour)
				}
				time.Sleep(next.Sub(now))

				ticker := time.NewTicker(24 * time.Hour)
				defer ticker.Stop()
				for {
					select {
					case <-ticker.C:
						if err := handler.Run(ctx); err != nil {
							logger.Error("expiration notification cron failed", "error", err)
						}
					case <-ctx.Done():
						return
					}
				}
			}()
			return nil
		},
	})
}

func RunAutoRenew(lc fx.Lifecycle, handler *application.AutoRenewHandler, logger *slog.Logger) {
	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			go func() {
				// Wait until next midnight
				now := time.Now()
				nextMidnight := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location())
				time.Sleep(nextMidnight.Sub(now))

				ticker := time.NewTicker(24 * time.Hour)
				defer ticker.Stop()
				for {
					select {
					case <-ticker.C:
						if err := handler.Run(ctx); err != nil {
							logger.Error("auto-renew cron failed", "error", err)
						}
					case <-ctx.Done():
						return
					}
				}
			}()
			return nil
		},
	})
}

// CronModule invokes the cron starter
var CronModule = fx.Module("cron",
	fx.Invoke(RunAutoRenew),
	fx.Invoke(RunExpirationNotifications),
	fx.Invoke(RunCancelPending),
)
