package redis

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupTestRedis(t *testing.T) (*RedisCache, *miniredis.Miniredis) {
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{
		Addr: mr.Addr(),
	})
	cache := NewRedisCache(client)
	return cache, mr
}

func TestRedisCache_Get(t *testing.T) {
	t.Run("returns value when key exists", func(t *testing.T) {
		cache, mr := setupTestRedis(t)
		ctx := context.Background()

		err := mr.Set("foo", "bar")
		require.NoError(t, err)

		val, err := cache.Get(ctx, "foo")
		require.NoError(t, err)
		assert.Equal(t, "bar", val)
	})

	t.Run("returns empty string and nil error when key not found", func(t *testing.T) {
		cache, _ := setupTestRedis(t)
		ctx := context.Background()

		val, err := cache.Get(ctx, "nonexistent")
		require.NoError(t, err)
		assert.Equal(t, "", val)
	})

	t.Run("returns error on Redis failure", func(t *testing.T) {
		cache, mr := setupTestRedis(t)
		mr.Close() // force connection error

		val, err := cache.Get(context.Background(), "foo")
		assert.Error(t, err)
		assert.Equal(t, "", val)
	})
}

func TestRedisCache_Set(t *testing.T) {
	t.Run("stores value with TTL", func(t *testing.T) {
		cache, mr := setupTestRedis(t)
		ctx := context.Background()

		err := cache.Set(ctx, "key", "value", 60)
		require.NoError(t, err)

		val, err := mr.Get("key")
		require.NoError(t, err)
		assert.Equal(t, `"value"`, val) // JSON marshaled

		ttl := mr.TTL("key")
		assert.Equal(t, 60*time.Second, ttl)
	})

	t.Run("stores complex struct", func(t *testing.T) {
		cache, mr := setupTestRedis(t)
		ctx := context.Background()

		type TestStruct struct {
			Name string `json:"name"`
			Age  int    `json:"age"`
		}
		obj := TestStruct{Name: "Alice", Age: 30}

		err := cache.Set(ctx, "obj", obj, 10)
		require.NoError(t, err)

		raw, err := mr.Get("obj")
		require.NoError(t, err)
		assert.JSONEq(t, `{"name":"Alice","age":30}`, raw)
	})

	t.Run("returns error on Redis failure", func(t *testing.T) {
		cache, mr := setupTestRedis(t)
		mr.Close()

		err := cache.Set(context.Background(), "key", "value", 60)
		assert.Error(t, err)
	})
}

func TestRedisCache_Delete(t *testing.T) {
	t.Run("deletes existing key", func(t *testing.T) {
		cache, mr := setupTestRedis(t)
		ctx := context.Background()

		mr.Set("key", "value")
		err := cache.Delete(ctx, "key")
		require.NoError(t, err)

		exists := mr.Exists("key")
		assert.False(t, exists)
	})

	t.Run("returns error on Redis failure", func(t *testing.T) {
		cache, mr := setupTestRedis(t)
		mr.Close()

		err := cache.Delete(context.Background(), "key")
		assert.Error(t, err)
	})
}

func TestRedisCache_DeletePattern(t *testing.T) {
	t.Run("deletes keys matching pattern", func(t *testing.T) {
		cache, mr := setupTestRedis(t)
		ctx := context.Background()

		mr.Set("user:1", "a")
		mr.Set("user:2", "b")
		mr.Set("admin:1", "c")

		err := cache.DeletePattern(ctx, "user:*")
		require.NoError(t, err)

		assert.False(t, mr.Exists("user:1"))
		assert.False(t, mr.Exists("user:2"))
		assert.True(t, mr.Exists("admin:1"))
	})

	t.Run("returns nil when no keys match", func(t *testing.T) {
		cache, _ := setupTestRedis(t)
		ctx := context.Background()

		err := cache.DeletePattern(ctx, "non-existent:*")
		require.NoError(t, err)
		// No error, just no keys deleted
	})

	t.Run("returns error on Redis failure", func(t *testing.T) {
		cache, mr := setupTestRedis(t)
		mr.Close()

		err := cache.DeletePattern(context.Background(), "*")
		assert.Error(t, err)
	})
}
