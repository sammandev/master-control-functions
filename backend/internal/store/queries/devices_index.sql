-- Device index query: the union of every distinct device_name value with
-- per-device counts. Kept in its own file: sqlc v1.31.1's analyzer mangles
-- multi-query files that combine this parameterless CTE with parameterized
-- queries (pre-existing latent breakage, exposed by the ticket-02 regen).

-- name: ListDeviceScopes :many
WITH all_names (device_name) AS (
    SELECT device_name FROM parameter_links
    UNION SELECT device_name FROM criteria_links
    UNION SELECT device_name FROM parameter_definitions
    UNION SELECT device_name FROM criteria_definitions
    UNION SELECT device_name FROM examples
    UNION SELECT name FROM devices
    UNION SELECT interface FROM functions
),
-- Each (device_name, function) pair exactly once: a Function counts toward a
-- Device when its interface matches or any link row names the pair. Links to
-- missing Functions do not count, so they join functions first, and pairs are
-- keyed by function id because (source, name) is not unique.
function_scopes (device_name, function_id) AS (
    SELECT f.interface, f.id FROM functions f
    UNION
    SELECT pl.device_name, f.id
    FROM parameter_links pl
    JOIN functions f ON f.source = pl.function_source AND f.name = pl.function_name
    UNION
    SELECT cl.device_name, f.id
    FROM criteria_links cl
    JOIN functions f ON f.source = cl.function_source AND f.name = cl.function_name
),
function_counts (device_name, function_count) AS (
    SELECT device_name, COUNT(*) FROM function_scopes GROUP BY device_name
),
parameter_counts (device_name, parameter_count) AS (
    SELECT device_name, COUNT(*) FROM parameter_definitions GROUP BY device_name
),
criteria_counts (device_name, criteria_count) AS (
    SELECT device_name, COUNT(*) FROM criteria_definitions GROUP BY device_name
),
example_counts (device_name, example_count) AS (
    SELECT device_name, COUNT(*) FROM examples GROUP BY device_name
)
SELECT
    v.device_name AS device_name,
    COALESCE(fc.function_count, 0) AS function_count,
    COALESCE(pc.parameter_count, 0) AS parameter_count,
    COALESCE(cc.criteria_count, 0) AS criteria_count,
    COALESCE(ec.example_count, 0) AS example_count
FROM all_names v
LEFT JOIN function_counts fc ON fc.device_name = v.device_name
LEFT JOIN parameter_counts pc ON pc.device_name = v.device_name
LEFT JOIN criteria_counts cc ON cc.device_name = v.device_name
LEFT JOIN example_counts ec ON ec.device_name = v.device_name
ORDER BY v.device_name;
