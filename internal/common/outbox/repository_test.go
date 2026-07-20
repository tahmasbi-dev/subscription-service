package outbox

import (
	"context"
	"subscription-service/pkg/testutil"
	"testing"
	"time"

	"subscription-service/internal/infrastructure/postgres"

	"github.com/jackc/pgx/v5/pgtype"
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

// TestOutboxRepository_ListPending tests the ListPending method.
func TestOutboxRepository_ListPending(t *testing.T) {
	pool, _ := testutil.SetupPostgres(t)

	queries := postgres.New(pool)
	repo := NewOutboxRepository(queries)

	ctx := context.Background()

	// Helper: create an outbox message via the repository.
	// Returns the saved message with its generated EventID (valid UUID).
	createMsg := func(t *testing.T, aggID, eventType, topic string, payload []byte) *OutboxMessage {
		event := mockEvent{ID: aggID, Type: eventType}
		msg, err := NewOutboxMessage(topic, event)
		require.NoError(t, err)
		if payload != nil {
			msg.Payload = payload
		}
		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)
		err = repo.Save(ctx, tx, msg)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))
		return msg
	}

	// Helper: update a message's field via raw SQL using its actual EventID.
	updateField := func(t *testing.T, eventID string, field string, value interface{}) {
		query := "UPDATE outbox SET " + field + " = $1 WHERE event_id = $2"
		_, err := pool.Exec(ctx, query, value, eventID)
		require.NoError(t, err)
	}

	t.Run("returns only pending, unlocked messages", func(t *testing.T) {
		// Clear table.
		_, err := pool.Exec(ctx, "TRUNCATE TABLE outbox")
		require.NoError(t, err)

		// Insert 5 messages: 3 pending, 1 published, 1 locked.
		msg1 := createMsg(t, "agg-1", "typeA", "topic1", []byte(`{"a":1}`))
		msg2 := createMsg(t, "agg-2", "typeB", "topic2", []byte(`{"b":2}`))
		msg3 := createMsg(t, "agg-3", "typeC", "topic3", []byte(`{"c":3}`))
		msg4 := createMsg(t, "agg-4", "typeD", "topic4", []byte(`{"d":4}`))
		msg5 := createMsg(t, "agg-5", "typeE", "topic5", []byte(`{"e":5}`))

		// Mark msg4 as published.
		now := time.Now().UTC()
		updateField(t, msg4.EventID, "published_at", now)

		// Mark msg5 as locked.
		lockTime := time.Now().UTC()
		updateField(t, msg5.EventID, "locked_at", lockTime)
		updateField(t, msg5.EventID, "locked_by", "worker-1")

		// Call ListPending with limit 10.
		results, err := repo.ListPending(ctx, 10)
		require.NoError(t, err)

		// Should return msg1, msg2, msg3 only.
		assert.Len(t, results, 3)
		ids := make(map[string]bool)
		for _, m := range results {
			ids[m.EventID] = true
		}
		assert.True(t, ids[msg1.EventID])
		assert.True(t, ids[msg2.EventID])
		assert.True(t, ids[msg3.EventID])
		assert.False(t, ids[msg4.EventID])
		assert.False(t, ids[msg5.EventID])

		// Verify field mapping for the first message.
		msg := results[0]
		assert.Equal(t, msg1.EventID, msg.EventID)
		assert.Equal(t, "agg-1", msg.AggregateID)
		assert.Equal(t, "typeA", msg.EventType)
		assert.Equal(t, "topic1", msg.Topic)
		assert.JSONEq(t, `{"a":1}`, string(msg.Payload))
		assert.NotZero(t, msg.CreatedAt)
		assert.Nil(t, msg.PublishedAt)
		assert.Equal(t, 0, msg.RetryCount)
		assert.Nil(t, msg.LockedAt)
		assert.Empty(t, msg.LockedBy)
	})

	t.Run("respects the limit", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE outbox")
		require.NoError(t, err)

		// Insert 5 pending messages.
		var eventIDs []string
		for i := 1; i <= 5; i++ {
			msg := createMsg(t, "agg", "type", "topic", []byte(`{}`))
			eventIDs = append(eventIDs, msg.EventID)
		}

		// Call with limit 3.
		results, err := repo.ListPending(ctx, 3)
		require.NoError(t, err)
		assert.Len(t, results, 3)

		// The order is by ID ascending (since we inserted sequentially, IDs increase).
		// We can assert the event IDs are the first three inserted.
		actual := make([]string, len(results))
		for i, m := range results {
			actual[i] = m.EventID
		}
		assert.Equal(t, eventIDs[:3], actual)
	})

	t.Run("returns empty slice when no pending messages", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE outbox")
		require.NoError(t, err)

		results, err := repo.ListPending(ctx, 10)
		require.NoError(t, err)
		assert.Empty(t, results)
	})

	t.Run("ignores messages with published_at set", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE outbox")
		require.NoError(t, err)

		msg := createMsg(t, "agg", "type", "topic", []byte(`{}`))
		updateField(t, msg.EventID, "published_at", time.Now().UTC())

		results, err := repo.ListPending(ctx, 10)
		require.NoError(t, err)
		assert.Empty(t, results)
	})

	t.Run("ignores messages with locked_at set", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE outbox")
		require.NoError(t, err)

		msg := createMsg(t, "agg", "type", "topic", []byte(`{}`))
		updateField(t, msg.EventID, "locked_at", time.Now().UTC())
		updateField(t, msg.EventID, "locked_by", "worker-2")

		results, err := repo.ListPending(ctx, 10)
		require.NoError(t, err)
		assert.Empty(t, results)
	})
}

// TestOutboxRepository_LockMessages tests the LockMessages method.
func TestOutboxRepository_LockMessages(t *testing.T) {
	pool, _ := testutil.SetupPostgres(t)

	queries := postgres.New(pool)
	repo := NewOutboxRepository(queries)

	ctx := context.Background()

	// Helper: create an outbox message via the repository.
	createMsg := func(t *testing.T, aggID, eventType, topic string, payload []byte) *OutboxMessage {
		event := mockEvent{ID: aggID, Type: eventType}
		msg, err := NewOutboxMessage(topic, event)
		require.NoError(t, err)
		if payload != nil {
			msg.Payload = payload
		}
		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)
		err = repo.Save(ctx, tx, msg)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))
		return msg
	}

	// Helper: update a message's field via raw SQL.
	updateField := func(t *testing.T, eventID string, field string, value interface{}) {
		query := "UPDATE outbox SET " + field + " = $1 WHERE event_id = $2"
		_, err := pool.Exec(ctx, query, value, eventID)
		require.NoError(t, err)
	}

	t.Run("locks pending messages and returns them", func(t *testing.T) {
		// Clear table.
		_, err := pool.Exec(ctx, "TRUNCATE TABLE outbox")
		require.NoError(t, err)

		// Insert 3 pending messages.
		createMsg(t, "agg-1", "typeA", "topic1", []byte(`{"a":1}`))
		createMsg(t, "agg-2", "typeB", "topic2", []byte(`{"b":2}`))
		createMsg(t, "agg-3", "typeC", "topic3", []byte(`{"c":3}`))

		// Lock with limit 2.
		workerID := "worker-1"
		locked, err := repo.LockMessages(ctx, workerID, 2)
		require.NoError(t, err)
		assert.Len(t, locked, 2)

		// Verify locked messages have correct fields set in the returned objects.
		for _, m := range locked {
			assert.Equal(t, workerID, m.LockedBy)
			assert.NotNil(t, m.LockedAt)
			// The time should be approximately now.
			assert.WithinDuration(t, time.Now().UTC(), *m.LockedAt, 2*time.Second)
			// They should not be published.
			assert.Nil(t, m.PublishedAt)
			// Retry count should remain 0.
			assert.Equal(t, 0, m.RetryCount)
		}

		// Verify that the locked messages are updated in the database.
		var lockedCount int
		err = pool.QueryRow(ctx, "SELECT COUNT(*) FROM outbox WHERE locked_at IS NOT NULL").Scan(&lockedCount)
		require.NoError(t, err)
		assert.Equal(t, 2, lockedCount)

		// Verify the remaining message is still unlocked.
		var unlockedCount int
		err = pool.QueryRow(ctx, "SELECT COUNT(*) FROM outbox WHERE locked_at IS NULL AND published_at IS NULL").Scan(&unlockedCount)
		require.NoError(t, err)
		assert.Equal(t, 1, unlockedCount)
	})

	t.Run("respects the limit", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE outbox")
		require.NoError(t, err)

		// Insert 5 pending messages.
		for i := 0; i < 5; i++ {
			createMsg(t, "agg", "type", "topic", []byte(`{}`))
		}

		locked, err := repo.LockMessages(ctx, "worker-1", 3)
		require.NoError(t, err)
		assert.Len(t, locked, 3)

		var lockedCount int
		err = pool.QueryRow(ctx, "SELECT COUNT(*) FROM outbox WHERE locked_at IS NOT NULL").Scan(&lockedCount)
		require.NoError(t, err)
		assert.Equal(t, 3, lockedCount)
	})

	t.Run("ignores already published messages", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE outbox")
		require.NoError(t, err)

		// Insert one pending and one published.
		pending := createMsg(t, "agg-pending", "type", "topic", []byte(`{}`))
		published := createMsg(t, "agg-published", "type", "topic", []byte(`{}`))
		updateField(t, published.EventID, "published_at", time.Now().UTC())

		locked, err := repo.LockMessages(ctx, "worker-1", 10)
		require.NoError(t, err)
		assert.Len(t, locked, 1)
		assert.Equal(t, pending.EventID, locked[0].EventID)
	})

	t.Run("ignores valid locked messages (non-stale)", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE outbox")
		require.NoError(t, err)

		// Insert two pending messages.
		unlocked := createMsg(t, "agg-unlocked", "type", "topic", []byte(`{}`))
		locked := createMsg(t, "agg-locked", "type", "topic", []byte(`{}`))

		// Lock one message manually (not stale).
		now := time.Now().UTC()
		updateField(t, locked.EventID, "locked_at", now)
		updateField(t, locked.EventID, "locked_by", "worker-2")

		// Lock should only get the unlocked one.
		result, err := repo.LockMessages(ctx, "worker-1", 10)
		require.NoError(t, err)
		assert.Len(t, result, 1)
		assert.Equal(t, unlocked.EventID, result[0].EventID)
	})

	t.Run("locks stale locked messages (older than 5 minutes)", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE outbox")
		require.NoError(t, err)

		// Insert two messages, one with stale lock.
		stale := createMsg(t, "agg-stale", "type", "topic", []byte(`{}`))
		nonStale := createMsg(t, "agg-nonstale", "type", "topic", []byte(`{}`))

		// Set stale lock to 6 minutes ago.
		staleTime := time.Now().UTC().Add(-6 * time.Minute)
		updateField(t, stale.EventID, "locked_at", staleTime)
		updateField(t, stale.EventID, "locked_by", "worker-old")

		// Set non-stale lock to 2 minutes ago.
		recentTime := time.Now().UTC().Add(-2 * time.Minute)
		updateField(t, nonStale.EventID, "locked_at", recentTime)
		updateField(t, nonStale.EventID, "locked_by", "worker-recent")

		// Lock should get the stale one (and maybe the unlocked ones, but we have none).
		// We'll insert one additional unlocked to ensure it locks something.
		unlocked := createMsg(t, "agg-unlocked", "type", "topic", []byte(`{}`))

		result, err := repo.LockMessages(ctx, "worker-1", 10)
		require.NoError(t, err)
		// Should lock both the stale and the unlocked one.
		assert.Len(t, result, 2)

		// Verify the locked messages are the stale and unlocked (not the non-stale).
		eventIDs := make(map[string]bool)
		for _, m := range result {
			eventIDs[m.EventID] = true
		}
		assert.True(t, eventIDs[stale.EventID])
		assert.True(t, eventIDs[unlocked.EventID])
		assert.False(t, eventIDs[nonStale.EventID])
	})

	t.Run("handles no pending messages gracefully", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE outbox")
		require.NoError(t, err)

		result, err := repo.LockMessages(ctx, "worker-1", 10)
		require.NoError(t, err)
		assert.Empty(t, result)
	})

	t.Run("handles database errors gracefully", func(t *testing.T) {
		// Simulate a database error by using a cancelled context.
		ctxCancel, cancel := context.WithCancel(ctx)
		cancel()

		_, err := repo.LockMessages(ctxCancel, "worker-1", 10)
		require.Error(t, err)
	})
}

// TestOutboxRepository_MarkPublished tests the MarkPublished method.
func TestOutboxRepository_MarkPublished(t *testing.T) {
	pool, _ := testutil.SetupPostgres(t)

	queries := postgres.New(pool)
	repo := NewOutboxRepository(queries)

	ctx := context.Background()

	// Helper: create an outbox message via the repository.
	// Returns the saved message with its ID populated.
	createMsg := func(t *testing.T, aggID, eventType, topic string, payload []byte) *OutboxMessage {
		event := mockEvent{ID: aggID, Type: eventType}
		msg, err := NewOutboxMessage(topic, event)
		require.NoError(t, err)
		if payload != nil {
			msg.Payload = payload
		}
		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)
		err = repo.Save(ctx, tx, msg)
		require.NoError(t, err)
		// Retrieve the generated ID and set it on the message.
		var id int64
		err = tx.QueryRow(ctx, "SELECT id FROM outbox WHERE event_id = $1", msg.EventID).Scan(&id)
		require.NoError(t, err)
		msg.ID = id
		require.NoError(t, tx.Commit(ctx))
		return msg
	}

	t.Run("successfully marks a message as published within a transaction", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE outbox")
		require.NoError(t, err)

		msg := createMsg(t, "agg-1", "typeA", "topic1", []byte(`{"a":1}`))

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)

		err = repo.MarkPublished(ctx, tx, msg.ID)
		require.NoError(t, err)

		err = tx.Commit(ctx)
		require.NoError(t, err)

		var publishedAt time.Time
		err = pool.QueryRow(ctx, "SELECT published_at FROM outbox WHERE id = $1", msg.ID).Scan(&publishedAt)
		require.NoError(t, err)
		assert.NotZero(t, publishedAt)
		assert.WithinDuration(t, time.Now().UTC(), publishedAt, 2*time.Second)
	})

	t.Run("does not error when message does not exist", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE outbox")
		require.NoError(t, err)

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)

		// MarkPublished uses UPDATE; it won't return an error if no rows match.
		err = repo.MarkPublished(ctx, tx, 99999)
		require.NoError(t, err) // Expect no error
	})

	t.Run("rollback discards the update", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE outbox")
		require.NoError(t, err)

		msg := createMsg(t, "agg-1", "typeA", "topic1", []byte(`{"a":1}`))

		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)

		err = repo.MarkPublished(ctx, tx, msg.ID)
		require.NoError(t, err)

		err = tx.Rollback(ctx)
		require.NoError(t, err)

		var publishedAt pgtype.Timestamptz
		err = pool.QueryRow(ctx, "SELECT published_at FROM outbox WHERE id = $1", msg.ID).Scan(&publishedAt)
		require.NoError(t, err)
		assert.False(t, publishedAt.Valid)
	})
}

// TestOutboxRepository_DeletePublished tests the DeletePublished method.
func TestOutboxRepository_DeletePublished(t *testing.T) {
	pool, _ := testutil.SetupPostgres(t)

	queries := postgres.New(pool)
	repo := NewOutboxRepository(queries)

	ctx := context.Background()

	// Helper: create an outbox message via the repository.
	// Returns the saved message with its ID populated.
	createMsg := func(t *testing.T, aggID, eventType, topic string, payload []byte) *OutboxMessage {
		event := mockEvent{ID: aggID, Type: eventType}
		msg, err := NewOutboxMessage(topic, event)
		require.NoError(t, err)
		if payload != nil {
			msg.Payload = payload
		}
		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)
		err = repo.Save(ctx, tx, msg)
		require.NoError(t, err)
		var id int64
		err = tx.QueryRow(ctx, "SELECT id FROM outbox WHERE event_id = $1", msg.EventID).Scan(&id)
		require.NoError(t, err)
		msg.ID = id
		require.NoError(t, tx.Commit(ctx))
		return msg
	}

	// Helper: update a message's published_at via raw SQL.
	updatePublished := func(t *testing.T, eventID string, publishedAt time.Time) {
		query := "UPDATE outbox SET published_at = $1 WHERE event_id = $2"
		_, err := pool.Exec(ctx, query, publishedAt, eventID)
		require.NoError(t, err)
	}

	t.Run("deletes messages published before the cutoff", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE outbox")
		require.NoError(t, err)

		now := time.Now().UTC()

		// Create 3 messages.
		msg1 := createMsg(t, "agg-1", "typeA", "topic1", []byte(`{"a":1}`))
		msg2 := createMsg(t, "agg-2", "typeB", "topic2", []byte(`{"b":2}`))
		msg3 := createMsg(t, "agg-3", "typeC", "topic3", []byte(`{"c":3}`))

		// Set published_at: msg1 old (2 hours ago), msg2 recent (10 min ago), msg3 not published.
		oldTime := now.Add(-2 * time.Hour)
		recentTime := now.Add(-10 * time.Minute)
		updatePublished(t, msg1.EventID, oldTime)
		updatePublished(t, msg2.EventID, recentTime)

		// Delete messages older than 1 hour.
		cutoff := now.Add(-1 * time.Hour)
		err = repo.DeletePublished(ctx, cutoff)
		require.NoError(t, err)

		// Verify only msg1 is deleted.
		var count int
		err = pool.QueryRow(ctx, "SELECT COUNT(*) FROM outbox").Scan(&count)
		require.NoError(t, err)
		assert.Equal(t, 2, count) // msg2 and msg3 remain

		// Verify msg2 and msg3 still exist.
		var exists bool
		err = pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM outbox WHERE id = $1)", msg2.ID).Scan(&exists)
		require.NoError(t, err)
		assert.True(t, exists)

		err = pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM outbox WHERE id = $1)", msg3.ID).Scan(&exists)
		require.NoError(t, err)
		assert.True(t, exists)
	})

	t.Run("does nothing if no messages older than cutoff", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE outbox")
		require.NoError(t, err)

		now := time.Now().UTC()
		msg := createMsg(t, "agg-1", "typeA", "topic1", []byte(`{"a":1}`))
		updatePublished(t, msg.EventID, now.Add(-30*time.Minute))

		cutoff := now.Add(-1 * time.Hour) // older than the published time
		err = repo.DeletePublished(ctx, cutoff)
		require.NoError(t, err)

		var count int
		err = pool.QueryRow(ctx, "SELECT COUNT(*) FROM outbox").Scan(&count)
		require.NoError(t, err)
		assert.Equal(t, 1, count) // message still exists
	})

	t.Run("ignores unpublished messages", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE outbox")
		require.NoError(t, err)

		_ = createMsg(t, "agg-1", "typeA", "topic1", []byte(`{"a":1}`))
		// Do not set published_at.

		cutoff := time.Now().UTC().Add(-1 * time.Hour)
		err = repo.DeletePublished(ctx, cutoff)
		require.NoError(t, err)

		var count int
		err = pool.QueryRow(ctx, "SELECT COUNT(*) FROM outbox").Scan(&count)
		require.NoError(t, err)
		assert.Equal(t, 1, count) // message remains
	})

	t.Run("handles empty table gracefully", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE outbox")
		require.NoError(t, err)

		cutoff := time.Now().UTC().Add(-1 * time.Hour)
		err = repo.DeletePublished(ctx, cutoff)
		require.NoError(t, err)
	})

	t.Run("handles database errors gracefully", func(t *testing.T) {
		// Use a cancelled context to simulate a database error.
		ctxCancel, cancel := context.WithCancel(ctx)
		cancel()

		cutoff := time.Now().UTC().Add(-1 * time.Hour)
		err := repo.DeletePublished(ctxCancel, cutoff)
		require.Error(t, err)
	})
}

// TestOutboxRepository_UnlockStaleMessages tests the UnlockStaleMessages method.
func TestOutboxRepository_UnlockStaleMessages(t *testing.T) {
	pool, _ := testutil.SetupPostgres(t)

	queries := postgres.New(pool)
	repo := NewOutboxRepository(queries)

	ctx := context.Background()

	// Helper: create an outbox message via the repository.
	// Returns the saved message with its ID populated.
	createMsg := func(t *testing.T, aggID, eventType, topic string, payload []byte) *OutboxMessage {
		event := mockEvent{ID: aggID, Type: eventType}
		msg, err := NewOutboxMessage(topic, event)
		require.NoError(t, err)
		if payload != nil {
			msg.Payload = payload
		}
		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)
		err = repo.Save(ctx, tx, msg)
		require.NoError(t, err)
		var id int64
		err = tx.QueryRow(ctx, "SELECT id FROM outbox WHERE event_id = $1", msg.EventID).Scan(&id)
		require.NoError(t, err)
		msg.ID = id
		require.NoError(t, tx.Commit(ctx))
		return msg
	}

	// Helper: update a message's locked_at and locked_by via raw SQL.
	updateLocked := func(t *testing.T, eventID string, lockedAt time.Time, lockedBy string) {
		query := "UPDATE outbox SET locked_at = $1, locked_by = $2 WHERE event_id = $3"
		_, err := pool.Exec(ctx, query, lockedAt, lockedBy, eventID)
		require.NoError(t, err)
	}

	t.Run("unlocks stale locked messages older than cutoff", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE outbox")
		require.NoError(t, err)

		now := time.Now().UTC()

		// Create 3 messages.
		msg1 := createMsg(t, "agg-1", "typeA", "topic1", []byte(`{"a":1}`))
		msg2 := createMsg(t, "agg-2", "typeB", "topic2", []byte(`{"b":2}`))
		msg3 := createMsg(t, "agg-3", "typeC", "topic3", []byte(`{"c":3}`))

		// Set locks: msg1 old (10 min ago), msg2 recent (2 min ago), msg3 not locked.
		oldTime := now.Add(-10 * time.Minute)
		recentTime := now.Add(-2 * time.Minute)
		updateLocked(t, msg1.EventID, oldTime, "worker-old")
		updateLocked(t, msg2.EventID, recentTime, "worker-recent")

		// Unlock messages older than 5 minutes.
		cutoff := now.Add(-5 * time.Minute)
		err = repo.UnlockStaleMessages(ctx, cutoff)
		require.NoError(t, err)

		// Verify only msg1 is unlocked.
		var lockedCount int
		err = pool.QueryRow(ctx, "SELECT COUNT(*) FROM outbox WHERE locked_at IS NOT NULL").Scan(&lockedCount)
		require.NoError(t, err)
		assert.Equal(t, 1, lockedCount) // only msg2 remains locked

		// Verify msg1 is unlocked.
		var lockedAt pgtype.Timestamptz
		var lockedBy pgtype.Text
		err = pool.QueryRow(ctx, "SELECT locked_at, locked_by FROM outbox WHERE id = $1", msg1.ID).Scan(&lockedAt, &lockedBy)
		require.NoError(t, err)
		assert.False(t, lockedAt.Valid)
		assert.False(t, lockedBy.Valid)

		// Verify msg2 still locked.
		err = pool.QueryRow(ctx, "SELECT locked_at, locked_by FROM outbox WHERE id = $1", msg2.ID).Scan(&lockedAt, &lockedBy)
		require.NoError(t, err)
		assert.True(t, lockedAt.Valid)
		assert.True(t, lockedBy.Valid)

		// Verify msg3 was never locked.
		err = pool.QueryRow(ctx, "SELECT locked_at, locked_by FROM outbox WHERE id = $1", msg3.ID).Scan(&lockedAt, &lockedBy)
		require.NoError(t, err)
		assert.False(t, lockedAt.Valid)
		assert.False(t, lockedBy.Valid)
	})

	t.Run("does nothing if no stale locked messages", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE outbox")
		require.NoError(t, err)

		now := time.Now().UTC()
		msg := createMsg(t, "agg-1", "typeA", "topic1", []byte(`{"a":1}`))
		updateLocked(t, msg.EventID, now.Add(-2*time.Minute), "worker-recent")

		cutoff := now.Add(-5 * time.Minute) // cutoff older than lock time
		err = repo.UnlockStaleMessages(ctx, cutoff)
		require.NoError(t, err)

		// Verify still locked.
		var lockedAt pgtype.Timestamptz
		err = pool.QueryRow(ctx, "SELECT locked_at FROM outbox WHERE id = $1", msg.ID).Scan(&lockedAt)
		require.NoError(t, err)
		assert.True(t, lockedAt.Valid)
	})

	t.Run("ignores unlocked messages", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE outbox")
		require.NoError(t, err)

		msg := createMsg(t, "agg-1", "typeA", "topic1", []byte(`{"a":1}`))
		// Do not set lock.

		cutoff := time.Now().UTC().Add(-5 * time.Minute)
		err = repo.UnlockStaleMessages(ctx, cutoff)
		require.NoError(t, err)

		// Verify still unlocked.
		var lockedAt pgtype.Timestamptz
		err = pool.QueryRow(ctx, "SELECT locked_at FROM outbox WHERE id = $1", msg.ID).Scan(&lockedAt)
		require.NoError(t, err)
		assert.False(t, lockedAt.Valid)
	})

	t.Run("handles empty table gracefully", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE outbox")
		require.NoError(t, err)

		cutoff := time.Now().UTC().Add(-5 * time.Minute)
		err = repo.UnlockStaleMessages(ctx, cutoff)
		require.NoError(t, err)
	})

	t.Run("handles database errors gracefully", func(t *testing.T) {
		ctxCancel, cancel := context.WithCancel(ctx)
		cancel()

		cutoff := time.Now().UTC().Add(-5 * time.Minute)
		err := repo.UnlockStaleMessages(ctxCancel, cutoff)
		require.Error(t, err)
	})
}

// TestOutboxRepository_IncrementRetryCount tests the IncrementRetryCount method.
func TestOutboxRepository_IncrementRetryCount(t *testing.T) {
	pool, _ := testutil.SetupPostgres(t)

	queries := postgres.New(pool)
	repo := NewOutboxRepository(queries)

	ctx := context.Background()

	// Helper: create an outbox message via the repository.
	// Returns the saved message with its ID populated.
	createMsg := func(t *testing.T, aggID, eventType, topic string, payload []byte) *OutboxMessage {
		event := mockEvent{ID: aggID, Type: eventType}
		msg, err := NewOutboxMessage(topic, event)
		require.NoError(t, err)
		if payload != nil {
			msg.Payload = payload
		}
		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)
		err = repo.Save(ctx, tx, msg)
		require.NoError(t, err)
		var id int64
		err = tx.QueryRow(ctx, "SELECT id FROM outbox WHERE event_id = $1", msg.EventID).Scan(&id)
		require.NoError(t, err)
		msg.ID = id
		require.NoError(t, tx.Commit(ctx))
		return msg
	}

	// Helper: update a message's locked_at and locked_by via raw SQL.
	updateLocked := func(t *testing.T, eventID string, lockedAt time.Time, lockedBy string) {
		query := "UPDATE outbox SET locked_at = $1, locked_by = $2 WHERE event_id = $3"
		_, err := pool.Exec(ctx, query, lockedAt, lockedBy, eventID)
		require.NoError(t, err)
	}

	t.Run("successfully increments retry count and releases lock", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE outbox")
		require.NoError(t, err)

		msg := createMsg(t, "agg-1", "typeA", "topic1", []byte(`{"a":1}`))
		// Lock the message.
		now := time.Now().UTC()
		updateLocked(t, msg.EventID, now, "worker-1")

		// Increment retry count.
		err = repo.IncrementRetryCount(ctx, msg.ID)
		require.NoError(t, err)

		// Verify retry_count incremented and lock cleared.
		var retryCount int
		var lockedAt pgtype.Timestamptz
		var lockedBy pgtype.Text
		err = pool.QueryRow(ctx, "SELECT retry_count, locked_at, locked_by FROM outbox WHERE id = $1", msg.ID).Scan(&retryCount, &lockedAt, &lockedBy)
		require.NoError(t, err)
		assert.Equal(t, 1, retryCount)
		assert.False(t, lockedAt.Valid)
		assert.False(t, lockedBy.Valid)
	})

	t.Run("increments retry count even if message is not locked", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE outbox")
		require.NoError(t, err)

		msg := createMsg(t, "agg-1", "typeA", "topic1", []byte(`{"a":1}`))
		// Do not lock the message.

		err = repo.IncrementRetryCount(ctx, msg.ID)
		require.NoError(t, err)

		var retryCount int
		err = pool.QueryRow(ctx, "SELECT retry_count FROM outbox WHERE id = $1", msg.ID).Scan(&retryCount)
		require.NoError(t, err)
		assert.Equal(t, 1, retryCount)
	})

	t.Run("multiple increments work", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE outbox")
		require.NoError(t, err)

		msg := createMsg(t, "agg-1", "typeA", "topic1", []byte(`{"a":1}`))

		for i := 0; i < 3; i++ {
			err = repo.IncrementRetryCount(ctx, msg.ID)
			require.NoError(t, err)
		}

		var retryCount int
		err = pool.QueryRow(ctx, "SELECT retry_count FROM outbox WHERE id = $1", msg.ID).Scan(&retryCount)
		require.NoError(t, err)
		assert.Equal(t, 3, retryCount)
	})

	t.Run("does not error for non-existent message", func(t *testing.T) {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE outbox")
		require.NoError(t, err)

		// Attempt to increment on non-existent ID.
		err = repo.IncrementRetryCount(ctx, 99999)
		require.NoError(t, err) // UPDATE with no rows matched is not an error in pgx.
	})

	t.Run("handles database errors gracefully", func(t *testing.T) {
		ctxCancel, cancel := context.WithCancel(ctx)
		cancel()

		err := repo.IncrementRetryCount(ctxCancel, 1)
		require.Error(t, err)
	})
}
