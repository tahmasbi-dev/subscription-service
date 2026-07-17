-- name: CreateSubscription :one
INSERT INTO subscription (
    user_id, plan_id, status, start_date, end_date,
    auto_renew_enabled, renewal_count, last_renewal_date,
    payment_amount, discount_applied, cancelled_at,
    created_at, updated_at
) VALUES (
             $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13
         )
    RETURNING id, user_id, plan_id, status, start_date, end_date,
          auto_renew_enabled, renewal_count, last_renewal_date,
          payment_amount, discount_applied, cancelled_at,
          created_at, updated_at;

-- name: GetSubscriptionByID :one
SELECT id, user_id, plan_id, status, start_date, end_date,
       auto_renew_enabled, renewal_count, last_renewal_date,
       payment_amount, discount_applied, cancelled_at,
       created_at, updated_at
FROM subscription
WHERE id = $1;

-- name: GetActiveSubscriptionByUserID :one
SELECT id, user_id, plan_id, status, start_date, end_date,
       auto_renew_enabled, renewal_count, last_renewal_date,
       payment_amount, discount_applied, cancelled_at,
       created_at, updated_at
FROM subscription
WHERE user_id = $1
  AND status = 'active'
ORDER BY id DESC
    LIMIT 1;

-- name: GetLatestSubscriptionByUserID :one
SELECT id, user_id, plan_id, status, start_date, end_date,
       auto_renew_enabled, renewal_count, last_renewal_date,
       payment_amount, discount_applied, cancelled_at,
       created_at, updated_at
FROM subscription
WHERE user_id = $1
ORDER BY id DESC
    LIMIT 1;

-- name: ListSubscriptionsByStatusAndEndDate :many
SELECT id, user_id, plan_id, status, start_date, end_date,
       auto_renew_enabled, renewal_count, last_renewal_date,
       payment_amount, discount_applied, cancelled_at,
       created_at, updated_at
FROM subscription
WHERE status = $1
  AND end_date = $2;

-- name: ListExpiringInDays :many
SELECT id, user_id, plan_id, status, start_date, end_date,
       auto_renew_enabled, renewal_count, last_renewal_date,
       payment_amount, discount_applied, cancelled_at,
       created_at, updated_at
FROM subscription
WHERE status = 'active'
  AND DATE(end_date) = CURRENT_DATE + $1;

-- name: ListAutoRenewDue :many
SELECT id, user_id, plan_id, status, start_date, end_date,
       auto_renew_enabled, renewal_count, last_renewal_date,
       payment_amount, discount_applied, cancelled_at,
       created_at, updated_at
FROM subscription
WHERE status = 'active'
  AND auto_renew_enabled = true
  AND end_date <= (CURRENT_TIMESTAMP + INTERVAL '24 hours');

-- name: UpdateSubscription :exec
UPDATE subscription
SET status = $1,
    end_date = $2,
    auto_renew_enabled = $3,
    renewal_count = $4,
    last_renewal_date = $5,
    payment_amount = $6,
    discount_applied = $7,
    cancelled_at = $8,
    updated_at = $9
WHERE id = $10;