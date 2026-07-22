package fxmodule

import (
	"context"
	"log/slog"

	"github.com/redis/go-redis/v9"
	"go.uber.org/fx"

	"subscription-service/internal/common/cache"
	redisInfra "subscription-service/internal/infrastructure/redis"
)

type CacheParams struct {
	fx.In

	Lifecycle fx.Lifecycle
	Logger    *slog.Logger
	Config    *Config
}

type CacheResult struct {
	fx.Out

	Cache       cache.Cache
	RedisClient *redis.Client
}

func ProvideCache(params CacheParams) (CacheResult, error) {
	client := redisInfra.NewRedisClient(
		params.Config.Redis.Addr,
		params.Config.Redis.Password,
		params.Config.Redis.DB,
	)

	params.Lifecycle.Append(fx.Hook{
		OnStop: func(ctx context.Context) error {
			params.Logger.Info("closing Redis connection")
			return client.Close()
		},
	})

	params.Logger.Info("Redis connected", "addr", params.Config.Redis.Addr)

	return CacheResult{
		Cache:       redisInfra.NewRedisCache(client),
		RedisClient: client,
	}, nil
}

var CacheModule = fx.Module("cache",
	fx.Provide(ProvideCache),
)
