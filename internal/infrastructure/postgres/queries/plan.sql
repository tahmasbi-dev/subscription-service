-- name: CreatePlan :one
INSERT INTO plan (
    id, title, type, price_amount, price_currency, allowed_roles,
    renewal_discount, auto_renew_default, description, is_active,
    created_at, created_by, updated_at, updated_by, deleted_at, deleted_by
) VALUES (
             CASE WHEN $1 = 0 THEN nextval('plan_id_seq') ELSE $1 END,
             $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16
         ) ON CONFLICT (id) DO UPDATE SET
    title = EXCLUDED.title,
    type = EXCLUDED.type,
    price_amount = EXCLUDED.price_amount,
    price_currency = EXCLUDED.price_currency,
    allowed_roles = EXCLUDED.allowed_roles,
    renewal_discount = EXCLUDED.renewal_discount,
    auto_renew_default = EXCLUDED.auto_renew_default,
    description = EXCLUDED.description,
    is_active = EXCLUDED.is_active,
    updated_at = NOW(),
    updated_by = EXCLUDED.updated_by,
    deleted_at = EXCLUDED.deleted_at,
    deleted_by = EXCLUDED.deleted_by
    RETURNING *;

-- name: GetPlanByID :one
SELECT * FROM plan
WHERE id = $1
  AND deleted_at IS NULL;

-- name: GetPlanByTitle :one
SELECT * FROM plan
WHERE title = $1
  AND deleted_at IS NULL;

-- name: ListPlansByRoles :many
SELECT * FROM plan
WHERE is_active = true
  AND deleted_at IS NULL
  AND allowed_roles && $1::text[]
ORDER BY id ASC;

-- name: ListAllPlans :many
SELECT * FROM plan
WHERE deleted_at IS NULL
ORDER BY id ASC;

-- name: ListAllPlansIncludingDeleted :many
SELECT * FROM plan
ORDER BY id ASC;

-- name: ExistsPlanByTitle :one
SELECT EXISTS(SELECT 1 FROM plan WHERE title = $1 AND deleted_at IS NULL);

-- name: SoftDeletePlan :exec
UPDATE plan
SET deleted_at = NOW(),
    deleted_by = $2
WHERE id = $1
  AND deleted_at IS NULL;

-- name: RestorePlan :execrows
UPDATE plan
SET deleted_at = NULL,
    deleted_by = NULL
WHERE id = $1
  AND deleted_at IS NOT NULL;