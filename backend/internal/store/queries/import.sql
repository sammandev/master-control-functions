-- name: UpsertFunctionNatural :one
INSERT INTO functions (
    source, interface, name, description, convention,
    category, execution_role, execution_phase, created_at, updated_at
) VALUES (
    @source, @interface, @name, @description, @convention,
    @category, @execution_role, @execution_phase, @created_at, @updated_at
)
ON CONFLICT (source, interface, name) DO UPDATE SET
    description = excluded.description,
    convention = excluded.convention,
    category = excluded.category,
    execution_role = excluded.execution_role,
    execution_phase = excluded.execution_phase,
    updated_at = excluded.updated_at
RETURNING *;

-- Reset import: Function-owned parameters, criteria and examples go with
-- their Function (ON DELETE CASCADE).
-- name: DeleteAllFunctionsCascade :exec
DELETE FROM functions;

-- name: InsertImportRun :one
INSERT INTO import_runs (
    file_name, reset, started_at, finished_at, counts, skipped
) VALUES (
    @file_name, @reset, @started_at, @finished_at, @counts, @skipped
)
RETURNING *;

-- name: ListImportRuns :many
SELECT * FROM import_runs ORDER BY id DESC LIMIT 50;

-- name: GetImportRun :one
SELECT * FROM import_runs WHERE id = $1;

-- name: InsertImportNormalization :exec
INSERT INTO import_normalizations (
    run_id, table_name, row_key, column_name, source_value, normalized_value, rule
) VALUES (
    @run_id, @table_name, @row_key, @column_name, @source_value, @normalized_value, @rule
);

-- name: ListImportNormalizations :many
SELECT * FROM import_normalizations WHERE run_id = $1 ORDER BY id;
