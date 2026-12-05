-- name: InsertTroubleshootingGuide :one
INSERT INTO troubleshooting_guides (title, description, category, device_name, function_name, symptom, root_cause, final_solution, test_log_normal, test_log_debug, notes, created_at, updated_at, scope_tags)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
RETURNING *;

-- name: UpdateTroubleshootingGuideMeta :exec
UPDATE troubleshooting_guides SET title=$1, description=$2, category=$3, device_name=$4, function_name=$5,
symptom=$6, root_cause=$7, final_solution=$8, test_log_normal=$9, test_log_debug=$10, notes=$11, updated_at=$12, scope_tags=$14 WHERE id=$13;

-- name: DeleteTroubleshootingGuide :execrows
DELETE FROM troubleshooting_guides WHERE id=$1;

-- name: GetTroubleshootingGuide :one
SELECT * FROM troubleshooting_guides WHERE id=$1;

-- name: ListTroubleshootingDeviceNames :many
SELECT device_name FROM troubleshooting_guides WHERE device_name <> ''
UNION
SELECT tags.value AS device_name
FROM troubleshooting_guides g
CROSS JOIN LATERAL jsonb_array_elements_text(g.scope_tags->'device_names') AS tags(value)
WHERE tags.value <> ''
ORDER BY device_name;

-- name: CountTroubleshootingGuides :one
SELECT count(*) FROM troubleshooting_guides g
WHERE (sqlc.narg('search')::text IS NULL
 OR lower(g.title) LIKE lower(sqlc.narg('search')::text)
 OR lower(g.symptom) LIKE lower(sqlc.narg('search')::text)
 OR lower(g.root_cause) LIKE lower(sqlc.narg('search')::text)
 OR lower(g.final_solution) LIKE lower(sqlc.narg('search')::text)
 OR lower(g.function_name) LIKE lower(sqlc.narg('search')::text)
 OR EXISTS (SELECT 1 FROM jsonb_array_elements_text(g.scope_tags->'function_names') AS tags(value) WHERE lower(tags.value) LIKE lower(sqlc.narg('search')::text)))
AND (sqlc.narg('category')::text IS NULL OR g.category=sqlc.narg('category')::text OR (g.scope_tags->'category_keys') ? sqlc.narg('category')::text)
AND (sqlc.narg('device_name')::text IS NULL OR g.device_name=sqlc.narg('device_name')::text OR (g.scope_tags->'device_names') ? sqlc.narg('device_name')::text);

-- name: ListTroubleshootingGuides :many
WITH guide_counts AS (
 SELECT g.*, (count(*) OVER (PARTITION BY g.device_name, g.function_name, g.category) - 1)::bigint AS related_count
 FROM troubleshooting_guides g
), step_counts AS (
 SELECT guide_id, count(*)::bigint AS step_count FROM troubleshooting_steps GROUP BY guide_id
)
SELECT g.*, COALESCE(s.step_count, 0)::bigint AS step_count,
COALESCE((SELECT json_agg(gp.project_key ORDER BY gp.project_key)::text FROM troubleshooting_guide_projects gp WHERE gp.guide_id=g.id),'[]')::text AS project_keys_json
FROM guide_counts g
JOIN troubleshooting_categories c ON c.key=g.category
LEFT JOIN step_counts s ON s.guide_id=g.id
WHERE (sqlc.narg('search')::text IS NULL
 OR lower(g.title) LIKE lower(sqlc.narg('search')::text)
 OR lower(g.symptom) LIKE lower(sqlc.narg('search')::text)
 OR lower(g.root_cause) LIKE lower(sqlc.narg('search')::text)
 OR lower(g.final_solution) LIKE lower(sqlc.narg('search')::text)
 OR lower(g.function_name) LIKE lower(sqlc.narg('search')::text)
 OR EXISTS (SELECT 1 FROM jsonb_array_elements_text(g.scope_tags->'function_names') AS tags(value) WHERE lower(tags.value) LIKE lower(sqlc.narg('search')::text)))
AND (sqlc.narg('category')::text IS NULL OR g.category=sqlc.narg('category')::text OR (g.scope_tags->'category_keys') ? sqlc.narg('category')::text)
AND (sqlc.narg('device_name')::text IS NULL OR g.device_name=sqlc.narg('device_name')::text OR (g.scope_tags->'device_names') ? sqlc.narg('device_name')::text)
ORDER BY c.sort_order, lower(g.title), g.id
LIMIT sqlc.arg('limit')::bigint OFFSET sqlc.arg('offset')::bigint;

-- name: ListTroubleshootingExportGuides :many
SELECT g.*,
COALESCE((SELECT json_agg(gp.project_key ORDER BY gp.project_key)::text FROM troubleshooting_guide_projects gp WHERE gp.guide_id=g.id),'[]')::text AS project_keys_json
FROM troubleshooting_guides g JOIN troubleshooting_categories c ON c.key=g.category
WHERE (sqlc.narg('search')::text IS NULL
 OR lower(g.title) LIKE lower(sqlc.narg('search')::text)
 OR lower(g.symptom) LIKE lower(sqlc.narg('search')::text)
 OR lower(g.root_cause) LIKE lower(sqlc.narg('search')::text)
 OR lower(g.final_solution) LIKE lower(sqlc.narg('search')::text)
 OR lower(g.function_name) LIKE lower(sqlc.narg('search')::text)
 OR EXISTS (SELECT 1 FROM jsonb_array_elements_text(g.scope_tags->'function_names') AS tags(value) WHERE lower(tags.value) LIKE lower(sqlc.narg('search')::text)))
AND (sqlc.narg('category')::text IS NULL OR g.category=sqlc.narg('category')::text OR (g.scope_tags->'category_keys') ? sqlc.narg('category')::text)
AND (sqlc.narg('device_name')::text IS NULL OR g.device_name=sqlc.narg('device_name')::text OR (g.scope_tags->'device_names') ? sqlc.narg('device_name')::text)
ORDER BY c.sort_order, lower(g.title), g.id;

-- name: GetTroubleshootingRelatedGuides :many
SELECT g.*,
(SELECT count(*) FROM troubleshooting_steps s WHERE s.guide_id=g.id) AS step_count,
(SELECT (count(*)-1)::bigint FROM troubleshooting_guides r WHERE r.device_name=g.device_name AND r.function_name=g.function_name AND r.category=g.category) AS related_count,
COALESCE((SELECT json_agg(gp.project_key ORDER BY gp.project_key)::text FROM troubleshooting_guide_projects gp WHERE gp.guide_id=g.id),'[]')::text AS project_keys_json
FROM troubleshooting_guides source JOIN troubleshooting_guides g
ON g.id<>source.id AND g.device_name=source.device_name AND g.function_name=source.function_name AND g.category=source.category
WHERE source.id=$1 ORDER BY lower(g.title),g.id;

-- name: ListTroubleshootingGroupGuides :many
SELECT g.*,
(SELECT count(*) FROM troubleshooting_steps s WHERE s.guide_id=g.id) AS step_count,
(SELECT (count(*)-1)::bigint FROM troubleshooting_guides r WHERE r.device_name=g.device_name AND r.function_name=g.function_name AND r.category=g.category) AS related_count,
COALESCE((SELECT json_agg(gp.project_key ORDER BY gp.project_key)::text FROM troubleshooting_guide_projects gp WHERE gp.guide_id=g.id),'[]')::text AS project_keys_json
FROM troubleshooting_guides g WHERE g.device_name=$1 AND g.function_name=$2 AND g.category=$3
ORDER BY lower(g.title),g.id;

-- name: CountTroubleshootingGroups :one
SELECT count(*) FROM (
SELECT g.device_name,g.function_name,g.category FROM troubleshooting_guides g
WHERE (sqlc.narg('search')::text IS NULL
 OR lower(g.title) LIKE lower(sqlc.narg('search')::text)
 OR lower(g.symptom) LIKE lower(sqlc.narg('search')::text)
 OR lower(g.root_cause) LIKE lower(sqlc.narg('search')::text)
 OR lower(g.final_solution) LIKE lower(sqlc.narg('search')::text)
 OR lower(g.function_name) LIKE lower(sqlc.narg('search')::text)
 OR EXISTS (SELECT 1 FROM jsonb_array_elements_text(g.scope_tags->'function_names') AS tags(value) WHERE lower(tags.value) LIKE lower(sqlc.narg('search')::text)))
AND (sqlc.narg('category')::text IS NULL OR g.category=sqlc.narg('category')::text OR (g.scope_tags->'category_keys') ? sqlc.narg('category')::text)
AND (sqlc.narg('device_name')::text IS NULL OR g.device_name=sqlc.narg('device_name')::text OR (g.scope_tags->'device_names') ? sqlc.narg('device_name')::text)
GROUP BY g.device_name,g.function_name,g.category
) matched;

-- name: ListTroubleshootingGroups :many
WITH matched AS (
SELECT DISTINCT g.device_name,g.function_name,g.category FROM troubleshooting_guides g
WHERE (sqlc.narg('search')::text IS NULL
 OR lower(g.title) LIKE lower(sqlc.narg('search')::text)
 OR lower(g.symptom) LIKE lower(sqlc.narg('search')::text)
 OR lower(g.root_cause) LIKE lower(sqlc.narg('search')::text)
 OR lower(g.final_solution) LIKE lower(sqlc.narg('search')::text)
 OR lower(g.function_name) LIKE lower(sqlc.narg('search')::text)
 OR EXISTS (SELECT 1 FROM jsonb_array_elements_text(g.scope_tags->'function_names') AS tags(value) WHERE lower(tags.value) LIKE lower(sqlc.narg('search')::text)))
AND (sqlc.narg('category')::text IS NULL OR g.category=sqlc.narg('category')::text OR (g.scope_tags->'category_keys') ? sqlc.narg('category')::text)
AND (sqlc.narg('device_name')::text IS NULL OR g.device_name=sqlc.narg('device_name')::text OR (g.scope_tags->'device_names') ? sqlc.narg('device_name')::text)
)
SELECT g.device_name,g.function_name,g.category,count(*) AS guide_count,
COALESCE((SELECT json_agg(p.project_key ORDER BY p.project_key)::text FROM (
 SELECT DISTINCT gp.project_key FROM troubleshooting_guide_projects gp
 JOIN troubleshooting_guides member ON member.id=gp.guide_id
 WHERE member.device_name=g.device_name AND member.function_name=g.function_name AND member.category=g.category
) p),'[]')::text AS project_keys_json
FROM troubleshooting_guides g JOIN matched m
ON m.device_name=g.device_name AND m.function_name=g.function_name AND m.category=g.category
GROUP BY g.device_name,g.function_name,g.category
ORDER BY g.device_name,g.function_name,g.category
LIMIT sqlc.arg('limit')::bigint OFFSET sqlc.arg('offset')::bigint;

-- name: ListTroubleshootingGuideProjects :many
SELECT project_key FROM troubleshooting_guide_projects WHERE guide_id=$1 ORDER BY project_key;

-- name: DeleteTroubleshootingGuideProjects :exec
DELETE FROM troubleshooting_guide_projects WHERE guide_id=$1;

-- name: InsertTroubleshootingGuideProject :exec
INSERT INTO troubleshooting_guide_projects(guide_id,project_key) VALUES($1,$2);

-- name: InsertTroubleshootingStep :one
INSERT INTO troubleshooting_steps(guide_id,position,title,instruction,script_snippet,verification)
VALUES($1,$2,$3,$4,$5,$6) RETURNING id;

-- name: DeleteTroubleshootingSteps :exec
DELETE FROM troubleshooting_steps WHERE guide_id=$1;

-- name: ListTroubleshootingSteps :many
SELECT * FROM troubleshooting_steps WHERE guide_id=$1 ORDER BY position,id;

-- name: ListTroubleshootingExportSteps :many
SELECT s.guide_id,s.title,s.instruction,s.script_snippet,s.verification
FROM troubleshooting_steps s JOIN troubleshooting_guides g ON g.id=s.guide_id
WHERE (sqlc.narg('search')::text IS NULL
 OR lower(g.title) LIKE lower(sqlc.narg('search')::text)
 OR lower(g.symptom) LIKE lower(sqlc.narg('search')::text)
 OR lower(g.root_cause) LIKE lower(sqlc.narg('search')::text)
 OR lower(g.final_solution) LIKE lower(sqlc.narg('search')::text)
 OR lower(g.function_name) LIKE lower(sqlc.narg('search')::text)
 OR EXISTS (SELECT 1 FROM jsonb_array_elements_text(g.scope_tags->'function_names') AS tags(value) WHERE lower(tags.value) LIKE lower(sqlc.narg('search')::text)))
AND (sqlc.narg('category')::text IS NULL OR g.category=sqlc.narg('category')::text OR (g.scope_tags->'category_keys') ? sqlc.narg('category')::text)
AND (sqlc.narg('device_name')::text IS NULL OR g.device_name=sqlc.narg('device_name')::text OR (g.scope_tags->'device_names') ? sqlc.narg('device_name')::text)
ORDER BY s.guide_id,s.position,s.id;