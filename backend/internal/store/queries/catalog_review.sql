-- Review queue for legacy rows that could not be placed on exactly one
-- Function. item_key is the natural key: re-inserting an existing item is a
-- no-op so assigned/discarded items never reopen. The search filter takes a
-- likePattern-escaped term, matched literally via ESCAPE '\'.

-- name: InsertReviewItem :exec
INSERT INTO catalog_review_items (
    item_key, kind, reason, function_source, function_interface,
    function_name, device_name, name, payload, created_at, updated_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
ON CONFLICT (item_key) DO NOTHING;

-- name: GetReviewItem :one
SELECT id, item_key, kind, reason, status, function_source,
       function_interface, function_name, device_name, name, payload,
       resolved_function_id, resolved_at, created_at, updated_at
FROM catalog_review_items
WHERE id = $1;

-- name: ListReviewItems :many
SELECT id, item_key, kind, reason, status, function_source,
       function_interface, function_name, device_name, name, payload,
       resolved_function_id, resolved_at, created_at, updated_at
FROM catalog_review_items r
WHERE (sqlc.narg('kind')::text IS NULL OR r.kind = sqlc.narg('kind')::text)
  AND (sqlc.narg('reason')::text IS NULL OR r.reason = sqlc.narg('reason')::text)
  AND (sqlc.narg('status')::text IS NULL OR r.status = sqlc.narg('status')::text)
  AND (sqlc.narg('search')::text IS NULL
     OR lower(r.name) LIKE lower(sqlc.narg('search')::text) ESCAPE '\'
     OR lower(r.function_source) LIKE lower(sqlc.narg('search')::text) ESCAPE '\'
     OR lower(r.function_name) LIKE lower(sqlc.narg('search')::text) ESCAPE '\'
     OR lower(r.device_name) LIKE lower(sqlc.narg('search')::text) ESCAPE '\')
ORDER BY r.id
LIMIT sqlc.arg('page_size')::bigint
OFFSET sqlc.arg('page_offset')::bigint;

-- name: CountReviewItems :one
SELECT COUNT(*)
FROM catalog_review_items r
WHERE (sqlc.narg('kind')::text IS NULL OR r.kind = sqlc.narg('kind')::text)
  AND (sqlc.narg('reason')::text IS NULL OR r.reason = sqlc.narg('reason')::text)
  AND (sqlc.narg('status')::text IS NULL OR r.status = sqlc.narg('status')::text)
  AND (sqlc.narg('search')::text IS NULL
     OR lower(r.name) LIKE lower(sqlc.narg('search')::text) ESCAPE '\'
     OR lower(r.function_source) LIKE lower(sqlc.narg('search')::text) ESCAPE '\'
     OR lower(r.function_name) LIKE lower(sqlc.narg('search')::text) ESCAPE '\'
     OR lower(r.device_name) LIKE lower(sqlc.narg('search')::text) ESCAPE '\');

-- name: ResolveReviewItem :execrows
UPDATE catalog_review_items SET
    status = sqlc.arg('status'),
    resolved_function_id = sqlc.narg('resolved_function_id'),
    resolved_at = sqlc.arg('resolved_at'),
    updated_at = sqlc.arg('resolved_at')
WHERE id = sqlc.arg('id') AND status = 'pending';

-- name: DeleteAllReviewItems :exec
DELETE FROM catalog_review_items;

-- name: ListPendingReviewItems :many
SELECT id, item_key, kind, reason, status, function_source,
       function_interface, function_name, device_name, name, payload,
       resolved_function_id, resolved_at, created_at, updated_at
FROM catalog_review_items
WHERE status = 'pending'
ORDER BY id;

-- name: CountPendingReviewItems :one
SELECT COUNT(*) FROM catalog_review_items WHERE status = 'pending';

-- Global Functions (blank interface) are shown live in the review queue
-- until they are moved to a Device.
-- name: ListGlobalFunctions :many
SELECT id, source, interface, name, description, convention, category, execution_role, execution_phase, created_at, updated_at
FROM functions
WHERE interface = ''
ORDER BY source, name, id;

-- name: CountGlobalFunctions :one
SELECT COUNT(*) FROM functions WHERE interface = '';
