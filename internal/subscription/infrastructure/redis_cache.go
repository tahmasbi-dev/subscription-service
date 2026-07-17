package infrastructure

import (
	"context"
	"subscription-service/internal/subscription/domain"
	"time"

	"github.com/redis/go-redis/v9"
)

type RedisCache struct {
	client *redis.Client
	ttl    time.Duration
}

func NewRedisCache(client *redis.Client, ttl time.Duration) *RedisCache {
	return &RedisCache{client: client, ttl: ttl}
}

// Implements application.CachePort
func (c *RedisCache) GetSubscriptionStatus(ctx context.Context, userID string) (*domain.Subscription, error) {
	return &domain.Subscription{}, nil
}
