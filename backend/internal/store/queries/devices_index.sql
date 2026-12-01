-- Device index query: every registered Device and Function interface with
-- per-device counts. Parameters, Criteria and Examples count toward the
-- interface of the Function that owns them; names that appear only on
-- review items are not Devices. The blank (Global) row therefore appears
-- only while Global Functions exist. Kept in its own file: sqlc v1.31.1's
-- analyzer mangles multi-query files that combine this parameterless CTE
-- with parameterized queries.

-- name: ListDeviceScopes :many
WITH all_names (device_name) AS (
    SELECT name FROM devices
    UNION SELECT interface FROM functions
),
function_counts (device_name, function_count) AS (
    SELECT interface, COUNT(*) FROM functions GROUP BY interface
),
parameter_counts (device_name, parameter_count) AS (
    SELECT f.interface, COUNT(*)
    FROM function_parameters p JOIN functions f ON f.id = p.function_id
    GROUP BY f.interface
),
criteria_counts (device_name, criteria_count) AS (
    SELECT f.interface, COUNT(*)
    FROM function_criteria c JOIN functions f ON f.id = c.function_id
    GROUP BY f.interface
),
example_counts (device_name, example_count) AS (
    SELECT f.interface, COUNT(*)
    FROM function_examples e JOIN functions f ON f.id = e.function_id
    GROUP BY f.interface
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
