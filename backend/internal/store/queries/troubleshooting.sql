-- Troubleshooting Playbook & AI Knowledge Base queries.
-- Multiple guides can share the same error_code or function_name to represent different
-- manifestations/solutions for the same problem.

-- name: InsertTroubleshootingGuide :one
INSERT INTO troubleshooting_guides (
    title, category, severity, device_name, function_name, error_code,
    symptom, root_cause, created_at, updated_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING id, title, category, severity, device_name, function_name, error_code,
          symptom, root_cause, created_at, updated_at;

-- name: UpdateTroubleshootingGuideMeta :exec
UPDATE troubleshooting_guides
SET title = $1,
    category = $2,
    severity = $3,
    device_name = $4,
    function_name = $5,
    error_code = $6,
    symptom = $7,
    root_cause = $8,
    updated_at = $9
WHERE id = $10;

-- name: DeleteTroubleshootingGuide :execrows
DELETE FROM troubleshooting_guides WHERE id = $1;

-- name: GetTroubleshootingGuide :one
SELECT id, title, category, severity, device_name, function_name, error_code,
       symptom, root_cause, created_at, updated_at
FROM troubleshooting_guides
WHERE id = $1;

-- name: ListTroubleshootingDeviceNames :many
SELECT DISTINCT device_name
FROM troubleshooting_guides
WHERE device_name <> ''
ORDER BY device_name;

-- name: CountTroubleshootingGuides :one
SELECT COUNT(*)
FROM troubleshooting_guides g
WHERE (sqlc.narg('search')::text IS NULL
       OR lower(g.title) LIKE lower(sqlc.narg('search')::text)
       OR lower(g.symptom) LIKE lower(sqlc.narg('search')::text)
       OR lower(g.root_cause) LIKE lower(sqlc.narg('search')::text)
       OR lower(g.error_code) LIKE lower(sqlc.narg('search')::text)
       OR lower(g.function_name) LIKE lower(sqlc.narg('search')::text))
  AND (sqlc.narg('category')::text IS NULL OR g.category = sqlc.narg('category')::text)
  AND (sqlc.narg('device_name')::text IS NULL OR g.device_name = sqlc.narg('device_name')::text)
  AND (sqlc.narg('error_code')::text IS NULL OR lower(g.error_code) = lower(sqlc.narg('error_code')::text));

-- name: ListTroubleshootingGuides :many
-- related_count is pre-aggregated with window functions: guides sharing the same
-- non-empty lower(error_code) or lower(function_name), deduplicated by subtracting
-- the overlap, replaces a per-row correlated subquery that rescanned the table.
SELECT b.id, b.title, b.category, b.severity, b.device_name, b.function_name,
       b.error_code, b.symptom, b.root_cause, b.created_at, b.updated_at,
       (SELECT COUNT(*) FROM troubleshooting_steps s WHERE s.guide_id = b.id) AS step_count,
       b.related_count
FROM (
    SELECT g.id, g.title, g.category, g.severity, g.device_name, g.function_name,
           g.error_code, g.symptom, g.root_cause, g.created_at, g.updated_at,
           (CASE WHEN g.error_code <> ''
                THEN COUNT(*) OVER (PARTITION BY lower(g.error_code)) - 1
                ELSE 0 END
         + CASE WHEN g.function_name <> ''
                THEN COUNT(*) OVER (PARTITION BY lower(g.function_name)) - 1
                ELSE 0 END
         - CASE WHEN g.error_code <> '' AND g.function_name <> ''
                THEN COUNT(*) OVER (PARTITION BY lower(g.error_code), lower(g.function_name)) - 1
                ELSE 0 END)::bigint AS related_count
    FROM troubleshooting_guides g
) b
JOIN troubleshooting_severities taxonomy_severity ON taxonomy_severity.key = b.severity
JOIN troubleshooting_categories taxonomy_category ON taxonomy_category.key = b.category
WHERE (sqlc.narg('search')::text IS NULL
       OR lower(b.title) LIKE lower(sqlc.narg('search')::text)
       OR lower(b.symptom) LIKE lower(sqlc.narg('search')::text)
       OR lower(b.root_cause) LIKE lower(sqlc.narg('search')::text)
       OR lower(b.error_code) LIKE lower(sqlc.narg('search')::text)
       OR lower(b.function_name) LIKE lower(sqlc.narg('search')::text))
  AND (sqlc.narg('category')::text IS NULL OR b.category = sqlc.narg('category')::text)
  AND (sqlc.narg('device_name')::text IS NULL OR b.device_name = sqlc.narg('device_name')::text)
  AND (sqlc.narg('error_code')::text IS NULL OR lower(b.error_code) = lower(sqlc.narg('error_code')::text))
ORDER BY taxonomy_severity.sort_order,
         taxonomy_category.sort_order,
         lower(b.title),
         b.id
LIMIT sqlc.arg('limit')::bigint OFFSET sqlc.arg('offset')::bigint;

-- name: ListTroubleshootingExportGuides :many
SELECT g.id, g.title, g.category, g.severity, g.device_name, g.function_name,
       g.error_code, g.symptom, g.root_cause
FROM troubleshooting_guides g
JOIN troubleshooting_severities taxonomy_severity ON taxonomy_severity.key = g.severity
JOIN troubleshooting_categories taxonomy_category ON taxonomy_category.key = g.category
WHERE (sqlc.narg('search')::text IS NULL
       OR lower(g.title) LIKE lower(sqlc.narg('search')::text)
       OR lower(g.symptom) LIKE lower(sqlc.narg('search')::text)
       OR lower(g.root_cause) LIKE lower(sqlc.narg('search')::text)
       OR lower(g.error_code) LIKE lower(sqlc.narg('search')::text)
       OR lower(g.function_name) LIKE lower(sqlc.narg('search')::text))
  AND (sqlc.narg('category')::text IS NULL OR g.category = sqlc.narg('category')::text)
  AND (sqlc.narg('device_name')::text IS NULL OR g.device_name = sqlc.narg('device_name')::text)
  AND (sqlc.narg('error_code')::text IS NULL OR lower(g.error_code) = lower(sqlc.narg('error_code')::text))
ORDER BY taxonomy_severity.sort_order,
         taxonomy_category.sort_order,
         lower(g.title),
         g.id;

-- name: GetTroubleshootingRelatedGuides :many
SELECT related.id, related.title, related.category, related.severity,
       related.device_name, related.function_name, related.error_code,
       related.symptom, related.root_cause, related.created_at, related.updated_at,
       (SELECT count(*) FROM troubleshooting_steps steps WHERE steps.guide_id = related.id) AS step_count
FROM troubleshooting_guides source
JOIN troubleshooting_guides related
  ON related.id <> source.id
 AND ((source.error_code <> '' AND lower(related.error_code) = lower(source.error_code))
      OR (source.function_name <> '' AND lower(related.function_name) = lower(source.function_name)))
WHERE source.id = $1
ORDER BY CASE
             WHEN source.error_code <> ''
              AND lower(related.error_code) = lower(source.error_code) THEN 0
             ELSE 1
         END,
         lower(related.title),
         related.id;

-- name: InsertTroubleshootingStep :one
INSERT INTO troubleshooting_steps (
    guide_id, position, title, instruction, script_snippet, verification
)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id;

-- name: DeleteTroubleshootingSteps :exec
DELETE FROM troubleshooting_steps WHERE guide_id = $1;

-- name: ListTroubleshootingSteps :many
SELECT id, guide_id, position, title, instruction, script_snippet, verification
FROM troubleshooting_steps
WHERE guide_id = $1
ORDER BY position, id;

-- name: ListTroubleshootingExportSteps :many
SELECT s.guide_id, s.title, s.instruction, s.script_snippet, s.verification
FROM troubleshooting_steps s
JOIN troubleshooting_guides g ON g.id = s.guide_id
WHERE (sqlc.narg('search')::text IS NULL
       OR lower(g.title) LIKE lower(sqlc.narg('search')::text)
       OR lower(g.symptom) LIKE lower(sqlc.narg('search')::text)
       OR lower(g.root_cause) LIKE lower(sqlc.narg('search')::text)
       OR lower(g.error_code) LIKE lower(sqlc.narg('search')::text)
       OR lower(g.function_name) LIKE lower(sqlc.narg('search')::text))
  AND (sqlc.narg('category')::text IS NULL OR g.category = sqlc.narg('category')::text)
  AND (sqlc.narg('device_name')::text IS NULL OR g.device_name = sqlc.narg('device_name')::text)
  AND (sqlc.narg('error_code')::text IS NULL OR lower(g.error_code) = lower(sqlc.narg('error_code')::text))
ORDER BY s.guide_id, s.position, s.id;
