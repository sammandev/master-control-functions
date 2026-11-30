-- Device-scoped Function list. The scope predicate (the device's own
-- interface plus Functions its parameter/criteria links resolve to) is
-- shared by the count, page and selected-row lookups, each adding the
-- list filters: `search` matches name + description like the catalog,
-- `search_all` adds source, interface and category like the device
-- tab's client-side filter did.
-- name: CountFunctionsByDeviceScope :one
SELECT COUNT(*) FROM functions f
WHERE (f.interface = sqlc.arg(device)
  OR EXISTS (SELECT 1 FROM parameter_links pl
              WHERE pl.function_source = f.source AND pl.function_name = f.name
                AND pl.device_name = sqlc.arg(device))
   OR EXISTS (SELECT 1 FROM criteria_links cl
              WHERE cl.function_source = f.source AND cl.function_name = f.name
                AND cl.device_name = sqlc.arg(device)))
  AND (sqlc.narg('search')::text IS NULL
       OR strpos(lower(f.name || ' ' || f.description), lower(sqlc.narg('search')::text)) > 0)
  AND (sqlc.narg('search_all')::text IS NULL
       OR strpos(lower(f.name || ' ' || f.source || ' ' || f.interface || ' ' || f.description || ' ' || f.category), lower(sqlc.narg('search_all')::text)) > 0)
  AND (sqlc.narg('source')::text IS NULL OR f.source = sqlc.narg('source')::text)
  AND (sqlc.narg('interface_filter')::text IS NULL OR f.interface = sqlc.narg('interface_filter')::text)
  AND (sqlc.narg('category')::text IS NULL OR f.category = sqlc.narg('category')::text)
  AND (sqlc.narg('execution_role')::text IS NULL OR f.execution_role = sqlc.narg('execution_role')::text)
  AND (sqlc.narg('execution_phase')::text IS NULL OR f.execution_phase = sqlc.narg('execution_phase')::text);

-- name: ListFunctionsByDeviceScope :many
-- Explicit columns, not f.*: sqlc v1.31.1's star-expansion edit mis-splices
-- at this file's offsets ("edited query syntax is invalid"); the CTE index
-- query lives apart in devices_index.sql for the same reason.
SELECT f.id, f.source, f.interface, f.name, f.description, f.convention, f.category, f.execution_role, f.execution_phase, f.created_at, f.updated_at
FROM functions f
WHERE (f.interface = sqlc.arg(device)
  OR EXISTS (SELECT 1 FROM parameter_links pl
              WHERE pl.function_source = f.source AND pl.function_name = f.name
                AND pl.device_name = sqlc.arg(device))
   OR EXISTS (SELECT 1 FROM criteria_links cl
              WHERE cl.function_source = f.source AND cl.function_name = f.name
                AND cl.device_name = sqlc.arg(device)))
  AND (sqlc.narg('search')::text IS NULL
       OR strpos(lower(f.name || ' ' || f.description), lower(sqlc.narg('search')::text)) > 0)
  AND (sqlc.narg('search_all')::text IS NULL
       OR strpos(lower(f.name || ' ' || f.source || ' ' || f.interface || ' ' || f.description || ' ' || f.category), lower(sqlc.narg('search_all')::text)) > 0)
  AND (sqlc.narg('source')::text IS NULL OR f.source = sqlc.narg('source')::text)
  AND (sqlc.narg('interface_filter')::text IS NULL OR f.interface = sqlc.narg('interface_filter')::text)
  AND (sqlc.narg('category')::text IS NULL OR f.category = sqlc.narg('category')::text)
  AND (sqlc.narg('execution_role')::text IS NULL OR f.execution_role = sqlc.narg('execution_role')::text)
  AND (sqlc.narg('execution_phase')::text IS NULL OR f.execution_phase = sqlc.narg('execution_phase')::text)
ORDER BY f.name, f.source, f.interface
LIMIT sqlc.arg('page_size')::bigint OFFSET sqlc.arg('page_offset')::bigint;

-- name: DeviceFunctionInScope :one
-- The selected row: a Function id that belongs to the device's filtered
-- match set, used to keep the detail pane on a deep link or a bookmark
-- that sorts outside the visible page.
SELECT f.id, f.source, f.interface, f.name, f.description, f.convention, f.category, f.execution_role, f.execution_phase, f.created_at, f.updated_at
FROM functions f
WHERE f.id = sqlc.arg(function_id)
  AND (f.interface = sqlc.arg(device)
    OR EXISTS (SELECT 1 FROM parameter_links pl
                WHERE pl.function_source = f.source AND pl.function_name = f.name
                  AND pl.device_name = sqlc.arg(device))
     OR EXISTS (SELECT 1 FROM criteria_links cl
                WHERE cl.function_source = f.source AND cl.function_name = f.name
                  AND cl.device_name = sqlc.arg(device)))
  AND (sqlc.narg('search')::text IS NULL
       OR strpos(lower(f.name || ' ' || f.description), lower(sqlc.narg('search')::text)) > 0)
  AND (sqlc.narg('search_all')::text IS NULL
       OR strpos(lower(f.name || ' ' || f.source || ' ' || f.interface || ' ' || f.description || ' ' || f.category), lower(sqlc.narg('search_all')::text)) > 0)
  AND (sqlc.narg('source')::text IS NULL OR f.source = sqlc.narg('source')::text)
  AND (sqlc.narg('interface_filter')::text IS NULL OR f.interface = sqlc.narg('interface_filter')::text)
  AND (sqlc.narg('category')::text IS NULL OR f.category = sqlc.narg('category')::text)
  AND (sqlc.narg('execution_role')::text IS NULL OR f.execution_role = sqlc.narg('execution_role')::text)
  AND (sqlc.narg('execution_phase')::text IS NULL OR f.execution_phase = sqlc.narg('execution_phase')::text);
