-- name: GetFunction :one
SELECT * FROM functions WHERE id = $1;

-- name: LockFunctionRenameGroup :one
WITH locked AS MATERIALIZED (
    SELECT id, source, interface, name FROM functions
    WHERE id = sqlc.arg(id)
       OR (source = @old_source AND name = @old_name)
       OR (source = @new_source AND name = @new_name)
    ORDER BY id
    FOR UPDATE
)
SELECT id, source, interface, name FROM locked WHERE id = sqlc.arg(id);

-- name: ListFunctions :many
SELECT * FROM functions
WHERE (sqlc.narg('search')::text IS NULL
       OR strpos(lower(name || ' ' || description), lower(sqlc.narg('search')::text)) > 0)
  AND (sqlc.narg('source')::text IS NULL OR source = sqlc.narg('source')::text)
  AND (sqlc.narg('interface')::text IS NULL OR interface = sqlc.narg('interface')::text)
  AND (sqlc.narg('category')::text IS NULL OR category = sqlc.narg('category')::text)
  AND (sqlc.narg('execution_role')::text IS NULL OR execution_role = sqlc.narg('execution_role')::text)
  AND (sqlc.narg('execution_phase')::text IS NULL OR execution_phase = sqlc.narg('execution_phase')::text)
ORDER BY id;

-- name: ListFunctionsByNamePage :many
SELECT * FROM functions
WHERE (sqlc.narg('search')::text IS NULL
       OR strpos(lower(name || ' ' || description), lower(sqlc.narg('search')::text)) > 0)
  AND (sqlc.narg('source')::text IS NULL OR source = sqlc.narg('source')::text)
  AND (sqlc.narg('interface')::text IS NULL OR interface = sqlc.narg('interface')::text)
  AND (sqlc.narg('category')::text IS NULL OR category = sqlc.narg('category')::text)
  AND (sqlc.narg('execution_role')::text IS NULL OR execution_role = sqlc.narg('execution_role')::text)
  AND (sqlc.narg('execution_phase')::text IS NULL OR execution_phase = sqlc.narg('execution_phase')::text)
-- Match the Go comparator bytewise, keeping the stable ID order even in descending sort.
ORDER BY
    (CASE WHEN NOT sqlc.arg('sort_desc')::boolean THEN name END) COLLATE "C",
    (CASE WHEN NOT sqlc.arg('sort_desc')::boolean THEN source || interface || name END) COLLATE "C",
    (CASE WHEN sqlc.arg('sort_desc')::boolean THEN name END) COLLATE "C" DESC,
    (CASE WHEN sqlc.arg('sort_desc')::boolean THEN source || interface || name END) COLLATE "C" DESC,
    id
LIMIT sqlc.arg('page_size')::bigint OFFSET sqlc.arg('page_offset')::bigint;

-- name: ListFunctionsPage :many
SELECT * FROM functions
WHERE (sqlc.narg('search')::text IS NULL
       OR strpos(lower(name || ' ' || description), lower(sqlc.narg('search')::text)) > 0)
  AND (sqlc.narg('source')::text IS NULL OR source = sqlc.narg('source')::text)
  AND (sqlc.narg('interface')::text IS NULL OR interface = sqlc.narg('interface')::text)
  AND (sqlc.narg('category')::text IS NULL OR category = sqlc.narg('category')::text)
  AND (sqlc.narg('execution_role')::text IS NULL OR execution_role = sqlc.narg('execution_role')::text)
  AND (sqlc.narg('execution_phase')::text IS NULL OR execution_phase = sqlc.narg('execution_phase')::text)
-- Match the Go comparator bytewise: the sort column and its natural-key
-- tiebreak flip under descending sort, while the stable ID order stays.
-- An unknown sort column means no comparator in Go, so only the ID order.
ORDER BY
    (CASE WHEN sqlc.arg('sort_col')::text IN ('name', 'interface', 'source', 'updated_at')
              AND NOT sqlc.arg('sort_desc')::boolean
          THEN CASE sqlc.arg('sort_col')::text
               WHEN 'name' THEN name
               WHEN 'interface' THEN interface
               WHEN 'source' THEN source
               WHEN 'updated_at' THEN updated_at END
     END) COLLATE "C",
    (CASE WHEN sqlc.arg('sort_col')::text IN ('name', 'interface', 'source', 'updated_at')
              AND sqlc.arg('sort_desc')::boolean
          THEN CASE sqlc.arg('sort_col')::text
               WHEN 'name' THEN name
               WHEN 'interface' THEN interface
               WHEN 'source' THEN source
               WHEN 'updated_at' THEN updated_at END
     END) COLLATE "C" DESC,
    (CASE WHEN sqlc.arg('sort_col')::text IN ('name', 'interface', 'source', 'updated_at')
              AND NOT sqlc.arg('sort_desc')::boolean
          THEN source || interface || name END) COLLATE "C",
    (CASE WHEN sqlc.arg('sort_col')::text IN ('name', 'interface', 'source', 'updated_at')
              AND sqlc.arg('sort_desc')::boolean
          THEN source || interface || name END) COLLATE "C" DESC,
    id
LIMIT sqlc.arg('page_size')::bigint OFFSET sqlc.arg('page_offset')::bigint;

-- name: LocateFunction :one
WITH target AS (
    SELECT t.id,
           (CASE sqlc.arg('sort_col')::text
                WHEN 'name' THEN t.name
                WHEN 'interface' THEN t.interface
                WHEN 'source' THEN t.source
                WHEN 'updated_at' THEN t.updated_at END) COLLATE "C" AS sort_key,
           (t.source || t.interface || t.name) COLLATE "C" AS tie_key
    FROM functions AS t
    WHERE t.id = sqlc.arg('function_id')
    AND (sqlc.narg('search')::text IS NULL
         OR strpos(lower(t.name || ' ' || t.description), lower(sqlc.narg('search')::text)) > 0)
    AND (sqlc.narg('source')::text IS NULL OR t.source = sqlc.narg('source')::text)
    AND (sqlc.narg('interface')::text IS NULL OR t.interface = sqlc.narg('interface')::text)
    AND (sqlc.narg('category')::text IS NULL OR t.category = sqlc.narg('category')::text)
    AND (sqlc.narg('execution_role')::text IS NULL OR t.execution_role = sqlc.narg('execution_role')::text)
    AND (sqlc.narg('execution_phase')::text IS NULL OR t.execution_phase = sqlc.narg('execution_phase')::text)
)
SELECT (1 + (
    SELECT count(*)
    FROM functions AS d
    CROSS JOIN LATERAL (
        SELECT (CASE sqlc.arg('sort_col')::text
                    WHEN 'name' THEN d.name
                    WHEN 'interface' THEN d.interface
                    WHEN 'source' THEN d.source
                    WHEN 'updated_at' THEN d.updated_at END) COLLATE "C" AS sort_key,
               (d.source || d.interface || d.name) COLLATE "C" AS tie_key
    ) AS candidate
    WHERE (sqlc.narg('search')::text IS NULL
         OR strpos(lower(d.name || ' ' || d.description), lower(sqlc.narg('search')::text)) > 0)
    AND (sqlc.narg('source')::text IS NULL OR d.source = sqlc.narg('source')::text)
    AND (sqlc.narg('interface')::text IS NULL OR d.interface = sqlc.narg('interface')::text)
    AND (sqlc.narg('category')::text IS NULL OR d.category = sqlc.narg('category')::text)
    AND (sqlc.narg('execution_role')::text IS NULL OR d.execution_role = sqlc.narg('execution_role')::text)
    AND (sqlc.narg('execution_phase')::text IS NULL OR d.execution_phase = sqlc.narg('execution_phase')::text)
    AND CASE
        WHEN target.sort_key IS NULL THEN d.id < target.id
        WHEN candidate.sort_key = target.sort_key THEN
            CASE WHEN candidate.tie_key = target.tie_key THEN d.id < target.id
                 ELSE (candidate.tie_key > target.tie_key) = sqlc.arg('sort_desc')::boolean
            END
        ELSE (candidate.sort_key > target.sort_key) = sqlc.arg('sort_desc')::boolean
    END
))::bigint AS position
FROM target;

-- name: ListFunctionOptions :many
-- Match the catalog's ascending name sort, including its bytewise tiebreak.
SELECT id, name, source, interface FROM functions
ORDER BY name COLLATE "C", (source || interface || name) COLLATE "C", id;

-- name: CountFunctions :one
SELECT COUNT(*) FROM functions
WHERE (sqlc.narg('search')::text IS NULL
       OR strpos(lower(name || ' ' || description), lower(sqlc.narg('search')::text)) > 0)
  AND (sqlc.narg('source')::text IS NULL OR source = sqlc.narg('source')::text)
  AND (sqlc.narg('interface')::text IS NULL OR interface = sqlc.narg('interface')::text)
  AND (sqlc.narg('category')::text IS NULL OR category = sqlc.narg('category')::text)
  AND (sqlc.narg('execution_role')::text IS NULL OR execution_role = sqlc.narg('execution_role')::text)
  AND (sqlc.narg('execution_phase')::text IS NULL OR execution_phase = sqlc.narg('execution_phase')::text);

-- name: InsertFunction :one
INSERT INTO functions (
    source, interface, name, description, convention,
    category, execution_role, execution_phase, created_at, updated_at
) VALUES (
    @source, @interface, @name, @description, @convention,
    @category, @execution_role, @execution_phase, @created_at, @updated_at
) RETURNING *;

-- name: UpdateFunction :one
UPDATE functions SET
    description = @description,
    convention = @convention,
    category = @category,
    execution_role = @execution_role,
    execution_phase = @execution_phase,
    updated_at = @updated_at
WHERE id = @id
RETURNING *;

-- name: UpdateFunctionKey :one
UPDATE functions SET
    source = @source,
    interface = @interface,
    name = @name,
    updated_at = @updated_at
WHERE id = @id
RETURNING *;

-- name: DeleteFunction :execrows
DELETE FROM functions WHERE id = $1;
