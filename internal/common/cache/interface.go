package cache

import "context"

//go:generate go run go.uber.org/mock/mockgen@latest -destination=../../common/mocks/mock_cache.go -package=mocks . Cache

// Cache defines the contract for caching operations.
type Cache interface {
	// Get retrieves a string value by key. Returns empty string and nil error if not found.
	Get(ctx context.Context, key string) (string, error)
	// Set stores a value with TTL (seconds). Value is marshaled to JSON.
	Set(ctx context.Context, key string, value interface{}, ttl int) error
	// Delete removes a specific key.
	Delete(ctx context.Context, key string) error
	// DeletePattern removes all keys matching a pattern (e.g., "user:123:*").
	DeletePattern(ctx context.Context, pattern string) error
}
