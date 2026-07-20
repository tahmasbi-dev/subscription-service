-- name: CreateOutboxMessage :one
INSERT INTO outbox (
    event_id, aggregate_id, event_type, topic, payload, created_at, updated_at
) VALUES (
             $1, $2, $3, $4, $5, $6, $7
         )
    RETURNING id;

-- name: ListPendingOutboxMessages :many
SELECT id, event_id, aggregate_id, event_type, topic, payload,
       created_at, published_at, retry_count, locked_at, locked_by
FROM outbox
WHERE published_at IS NULL
  AND locked_at IS NULL
ORDER BY created_at ASC
    LIMIT $1;

-- name: LockOutboxMessages :many
UPDATE outbox
SET locked_at = sqlc.arg('locked_at'), locked_by = sqlc.arg('locked_by')
WHERE id IN (
    SELECT o.id
    FROM outbox o
    WHERE o.published_at IS NULL
      AND (o.locked_at IS NULL OR o.locked_at < sqlc.arg('stale_cutoff'))
    ORDER BY o.created_at ASC
    LIMIT sqlc.arg('limit')
    FOR UPDATE SKIP LOCKED
            )
            RETURNING id, event_id, aggregate_id, event_type, topic, payload,
            created_at, published_at, retry_count, locked_at, locked_by;

-- name: MarkOutboxMessagePublished :exec
UPDATE outbox
SET published_at = $1
WHERE id = $2;

-- name: DeletePublishedOutboxMessages :exec
DELETE FROM outbox
WHERE published_at IS NOT NULL
  AND published_at < $1;

-- name: UnlockStaleOutboxMessages :exec
UPDATE outbox
SET locked_at = NULL, locked_by = NULL
WHERE locked_at IS NOT NULL
  AND locked_at < $1;

-- name: IncrementOutboxRetryCount :exec
UPDATE outbox
SET retry_count = retry_count + 1,
    locked_at = NULL,
    locked_by = NULL
WHERE id = $1;