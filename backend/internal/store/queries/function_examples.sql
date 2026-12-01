-- Function-owned examples, unique by script within a Function.

-- name: UpsertFunctionExample :one
INSERT INTO function_examples (function_id, script, meaning, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (function_id, script) DO UPDATE SET
    meaning = EXCLUDED.meaning,
    updated_at = EXCLUDED.updated_at
RETURNING id, function_id, script, meaning, created_at, updated_at;

-- name: InsertFunctionExample :one
INSERT INTO function_examples (function_id, script, meaning, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, function_id, script, meaning, created_at, updated_at;

-- name: UpdateFunctionExample :one
UPDATE function_examples SET
    script = sqlc.arg('script'),
    meaning = sqlc.arg('meaning'),
    updated_at = sqlc.arg('updated_at')
WHERE id = sqlc.arg('id') AND function_id = sqlc.arg('function_id')
RETURNING id, function_id, script, meaning, created_at, updated_at;

-- name: DeleteFunctionExample :execrows
DELETE FROM function_examples WHERE id = $1 AND function_id = $2;

-- name: GetFunctionExample :one
SELECT id, function_id, script, meaning, created_at, updated_at
FROM function_examples
WHERE id = $1 AND function_id = $2;

-- name: ListFunctionExamples :many
SELECT id, function_id, script, meaning, created_at, updated_at
FROM function_examples
WHERE function_id = sqlc.arg('function_id')
ORDER BY id
LIMIT sqlc.arg('page_size')::bigint
OFFSET sqlc.arg('page_offset')::bigint;

-- name: CountFunctionExamples :one
SELECT COUNT(*) FROM function_examples WHERE function_id = $1;

-- name: ListAllFunctionExamples :many
SELECT e.id, e.function_id, f.source AS function_source,
       f.interface AS function_interface, f.name AS function_name,
       e.script, e.meaning, e.created_at, e.updated_at
FROM function_examples e
JOIN functions f ON f.id = e.function_id
ORDER BY e.id;
