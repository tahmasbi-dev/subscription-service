package fxmodule

import (
	"context"
	"log/slog"
	"subscription-service/internal/subscription/application/commands"
	"time"

	"go.uber.org/fx"
)

func RunCancelPending(lc fx.Lifecycle, handler *commands.CancelPendingSubscriptionsHandler, logger *slog.Logger) {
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

// RunExpirationNotifications
func RunExpirationNotifications(lc fx.Lifecycle, handler *commands.ExpirationNotificationHandler, logger *slog.Logger) {
	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			go func() {
				now := time.Now()
				next := time.Date(now.Year(), now.Month(), now.Day(), 9, 0, 0, 0, now.Location())
				if now.After(next) {
					next = next.Add(24 * time.Hour)
				}
				// Wait until next 09:00 with interruptible timer
				timer := time.NewTimer(next.Sub(now))
				defer timer.Stop()
				select {
				case <-timer.C:
				case <-ctx.Done():
					return
				}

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

// RunAutoRenew – similar pattern
func RunAutoRenew(lc fx.Lifecycle, handler *commands.AutoRenewHandler, logger *slog.Logger) {
	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			go func() {
				now := time.Now()
				nextMidnight := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location())
				timer := time.NewTimer(nextMidnight.Sub(now))
				defer timer.Stop()
				select {
				case <-timer.C:
				case <-ctx.Done():
					return
				}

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
