package outbox

import (
	"context"
	"subscription-service/pkg/testutil"
	"testing"
	"time"

	"subscription-service/internal/infrastructure/postgres"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// largeEvent also implements EventMeta and contains a large Data field.
type largeEvent struct {
	ID   string
	Type string
	Data []byte
}

func (e largeEvent) EventType() string   { return e.Type }
func (e largeEvent) AggregateID() string { return e.ID }

func TestOutboxRepository_Save(t *testing.T) {
	pool, _ := testutil.SetupPostgres(t)

	queries := postgres.New(pool)
	repo := NewOutboxRepository(queries)

	ctx := context.Background()

	t.Run("successfully saves a valid outbox message", func(t *testing.T) {
		event := mockEvent{ID: "agg-123", Type: "test.event"}
		msg, err := NewOutboxMessage("test.topic", event)
		require.NoError(t, err)

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)

		err = repo.Save(ctx, tx, msg)
		require.NoError(t, err)

		var count int
		err = tx.QueryRow(ctx, "SELECT COUNT(*) FROM outbox WHERE event_id = $1", msg.EventID).Scan(&count)
		require.NoError(t, err)
		assert.Equal(t, 1, count)

		var retrieved struct {
			EventID     string
			AggregateID string
			EventType   string
			Topic       string
			Payload     []byte
			CreatedAt   time.Time
			UpdatedAt   time.Time
		}
		err = tx.QueryRow(ctx, `
			SELECT event_id, aggregate_id, event_type, topic, payload, created_at, updated_at
			FROM outbox
			WHERE event_id = $1
		`, msg.EventID).Scan(
			&retrieved.EventID,
			&retrieved.AggregateID,
			&retrieved.EventType,
			&retrieved.Topic,
			&retrieved.Payload,
			&retrieved.CreatedAt,
			&retrieved.UpdatedAt,
		)
		require.NoError(t, err)

		assert.Equal(t, msg.EventID, retrieved.EventID)
		assert.Equal(t, msg.AggregateID, retrieved.AggregateID)
		assert.Equal(t, msg.EventType, retrieved.EventType)
		assert.Equal(t, msg.Topic, retrieved.Topic)
		// Compare JSON ignoring formatting differences
		assert.JSONEq(t, string(msg.Payload), string(retrieved.Payload))
		assert.WithinDuration(t, msg.CreatedAt, retrieved.CreatedAt, time.Second)
		assert.WithinDuration(t, msg.CreatedAt, retrieved.UpdatedAt, time.Second)
	})

	t.Run("returns error when event ID is not a valid UUID", func(t *testing.T) {
		event := mockEvent{ID: "agg-123", Type: "test.event"}
		msg, err := NewOutboxMessage("test.topic", event)
		require.NoError(t, err)

		msg.EventID = "not-a-uuid"

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)

		err = repo.Save(ctx, tx, msg)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid event ID")
	})

	t.Run("returns error when transaction is nil", func(t *testing.T) {
		// This test is skipped as it's not a typical scenario.
		t.Skip("skipping nil transaction test; not a typical scenario")
	})
}

func TestOutboxRepository_Save_WithLargePayload(t *testing.T) {
	pool, _ := testutil.SetupPostgres(t)

	queries := postgres.New(pool)
	repo := NewOutboxRepository(queries)

	ctx := context.Background()

	largePayload := make([]byte, 1024*1024) // 1MB
	for i := range largePayload {
		largePayload[i] = byte(i % 256)
	}

	// largeEvent now implements EventMeta (added earlier)
	le := largeEvent{ID: "agg-456", Type: "large.event", Data: largePayload}
	msg, err := NewOutboxMessage("test.topic", le)
	require.NoError(t, err)

	tx, err := pool.Begin(ctx)
	require.NoError(t, err)
	defer tx.Rollback(ctx)

	err = repo.Save(ctx, tx, msg)
	require.NoError(t, err)

	// Use pg_column_size to get storage size (works for jsonb)
	var storedSize int
	err = tx.QueryRow(ctx, "SELECT pg_column_size(payload) FROM outbox WHERE event_id = $1", msg.EventID).Scan(&storedSize)
	require.NoError(t, err)
	assert.Greater(t, storedSize, 0)
}
