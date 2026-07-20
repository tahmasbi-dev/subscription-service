-- name: UpsertSubscription :one
INSERT INTO subscription (
    id, user_id, plan_id, status, start_date, end_date,
    auto_renew_enabled, renewal_count, last_renewal_date,
    payment_amount,payment_transaction_id , discount_applied, cancelled_at,
    created_at, created_by, updated_at, updated_by,
    deleted_at, deleted_by
) VALUES (
             COALESCE($1, uuid_generate_v4()),  -- if ID is NULL/invalid, generate new UUID
             $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12,
             $13, $14, $15, $16, $17, $18,$19
         ) ON CONFLICT (id) DO UPDATE SET
    user_id = EXCLUDED.user_id,
    plan_id = EXCLUDED.plan_id,
    status = EXCLUDED.status,
    start_date = EXCLUDED.start_date,
    end_date = EXCLUDED.end_date,
    auto_renew_enabled = EXCLUDED.auto_renew_enabled,
    renewal_count = EXCLUDED.renewal_count,
    last_renewal_date = EXCLUDED.last_renewal_date,
    payment_amount = EXCLUDED.payment_amount,
    payment_transaction_id  = EXCLUDED.payment_transaction_id,
    discount_applied = EXCLUDED.discount_applied,
    cancelled_at = EXCLUDED.cancelled_at,
    updated_at = NOW(),
    updated_by = EXCLUDED.updated_by,
    deleted_at = EXCLUDED.deleted_at,
    deleted_by = EXCLUDED.deleted_by
    RETURNING *;

-- name: GetSubscriptionByID :one
SELECT
    id, user_id, plan_id, status, start_date, end_date,
    auto_renew_enabled, renewal_count, last_renewal_date,
    payment_amount,payment_transaction_id, discount_applied, cancelled_at,
    created_at, created_by, updated_at, updated_by,
    deleted_at, deleted_by
FROM subscription
WHERE id = $1
  AND deleted_at IS NULL;

-- name: GetActiveSubscriptionByUserID :one
SELECT
    id, user_id, plan_id, status, start_date, end_date,
    auto_renew_enabled, renewal_count, last_renewal_date,
    payment_amount,payment_transaction_id, discount_applied, cancelled_at,
    created_at, created_by, updated_at, updated_by,
    deleted_at, deleted_by
FROM subscription
WHERE user_id = $1
  AND status = 'active'
  AND deleted_at IS NULL
ORDER BY id DESC
    LIMIT 1;

-- name: GetLatestSubscriptionByUserID :one
SELECT
    id, user_id, plan_id, status, start_date, end_date,
    auto_renew_enabled, renewal_count, last_renewal_date,
    payment_amount,payment_transaction_id, discount_applied, cancelled_at,
    created_at, created_by, updated_at, updated_by,
    deleted_at, deleted_by
FROM subscription
WHERE user_id = $1
  AND deleted_at IS NULL
ORDER BY created_at DESC, id DESC
    LIMIT 1;

-- name: ListSubscriptionsByStatusAndEndDate :many
SELECT
    id, user_id, plan_id, status, start_date, end_date,
    auto_renew_enabled, renewal_count, last_renewal_date,
    payment_amount,payment_transaction_id, discount_applied, cancelled_at,
    created_at, created_by, updated_at, updated_by,
    deleted_at, deleted_by
FROM subscription
WHERE status = $1
  AND end_date = $2
  AND deleted_at IS NULL
ORDER BY id ASC;

-- name: ListExpiringInDays :many
SELECT
    id, user_id, plan_id, status, start_date, end_date,
    auto_renew_enabled, renewal_count, last_renewal_date,
    payment_amount,payment_transaction_id, discount_applied, cancelled_at,
    created_at, created_by, updated_at, updated_by,
    deleted_at, deleted_by
FROM subscription
WHERE status = 'active'
  AND deleted_at IS NULL
  AND DATE(end_date) = CURRENT_DATE + ($1::int || ' days')::interval
ORDER BY end_date ASC;

-- name: ListAutoRenewDue :many
SELECT
    id, user_id, plan_id, status, start_date, end_date,
    auto_renew_enabled, renewal_count, last_renewal_date,
    payment_amount,payment_transaction_id, discount_applied, cancelled_at,
    created_at, created_by, updated_at, updated_by,
    deleted_at, deleted_by
FROM subscription
WHERE status = 'active'
  AND deleted_at IS NULL
  AND auto_renew_enabled = true
  AND end_date <= (CURRENT_TIMESTAMP + INTERVAL '24 hours')
ORDER BY end_date ASC;

-- name: CountSubscriptionsWithFilters :one
SELECT COUNT(*) AS total
FROM subscription
WHERE deleted_at IS NULL
  AND (CASE WHEN $1::text = '' THEN true ELSE user_id = $1 END)
  AND (CASE WHEN $2::text = '' THEN true ELSE status = $2 END)
  AND (CASE WHEN $3::bigint = 0 THEN true ELSE plan_id = $3 END);

-- name: ListSubscriptionsWithFilters :many
SELECT
    id, user_id, plan_id, status, start_date, end_date,
    auto_renew_enabled, renewal_count, last_renewal_date,
    payment_amount,payment_transaction_id, discount_applied, cancelled_at,
    created_at, created_by, updated_at, updated_by,
    deleted_at, deleted_by
FROM subscription
WHERE deleted_at IS NULL
  AND (CASE WHEN $1::text = '' THEN true ELSE user_id = $1 END)
  AND (CASE WHEN $2::text = '' THEN true ELSE status = $2 END)
  AND (CASE WHEN $3::bigint = 0 THEN true ELSE plan_id = $3 END)
ORDER BY created_at DESC
    LIMIT $4 OFFSET $5;

-- name: ListPendingOlderThan :many
SELECT
    id, user_id, plan_id, status, start_date, end_date,
    auto_renew_enabled, renewal_count, last_renewal_date,
    payment_amount, payment_transaction_id, discount_applied, cancelled_at,
    created_at, created_by, updated_at, updated_by,
    deleted_at, deleted_by
FROM subscription
WHERE status = 'pending'
  AND deleted_at IS NULL
  AND created_at < $1
ORDER BY created_at ASC;