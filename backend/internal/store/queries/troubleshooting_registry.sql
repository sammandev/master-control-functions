-- Managed troubleshooting taxonomy registry queries.

-- name: ListTroubleshootingCategories :many
SELECT key, label, sort_order, built_in
FROM troubleshooting_categories
ORDER BY sort_order, key;

-- name: GetTroubleshootingCategory :one
SELECT key, label, sort_order, built_in
FROM troubleshooting_categories
WHERE key = $1;

-- name: InsertTroubleshootingCategory :one
INSERT INTO troubleshooting_categories (key, label, sort_order)
VALUES (sqlc.arg(key), sqlc.arg(label), sqlc.arg(sort_order))
RETURNING key, label, sort_order, built_in;

-- name: UpdateTroubleshootingCategory :one
UPDATE troubleshooting_categories
SET label = sqlc.arg(label),
    sort_order = sqlc.arg(sort_order)
WHERE key = sqlc.arg(key)
  RETURNING key, label, sort_order, built_in;

-- name: UpdateTroubleshootingCategorySortOrder :one
UPDATE troubleshooting_categories
SET sort_order = sqlc.arg(sort_order)
WHERE key = sqlc.arg(key)
RETURNING key, label, sort_order, built_in;

-- name: ListTroubleshootingCategoryGuideCounts :many
SELECT category AS key, COUNT(*)::BIGINT AS guide_count
FROM troubleshooting_guides
GROUP BY category;

-- name: CountTroubleshootingCategoryGuides :one
SELECT COUNT(*)::BIGINT
FROM troubleshooting_guides
WHERE category = $1;

-- name: DeleteTroubleshootingCategory :execrows
DELETE FROM troubleshooting_categories
WHERE key = $1
  AND built_in = FALSE;

-- name: ReassignTroubleshootingGuideCategories :execrows
UPDATE troubleshooting_guides
SET category = sqlc.arg(new_key),
    updated_at = sqlc.arg(updated_at)
WHERE category = sqlc.arg(old_key);

-- name: ListTroubleshootingProjects :many
SELECT key, label, sort_order, built_in
FROM troubleshooting_projects
ORDER BY sort_order, key;

-- name: GetTroubleshootingProject :one
SELECT key, label, sort_order, built_in
FROM troubleshooting_projects
WHERE key = $1;

-- name: InsertTroubleshootingProject :one
INSERT INTO troubleshooting_projects (key, label, sort_order)
VALUES (sqlc.arg(key), sqlc.arg(label), sqlc.arg(sort_order))
RETURNING key, label, sort_order, built_in;

-- name: UpdateTroubleshootingProject :one
UPDATE troubleshooting_projects
SET label = sqlc.arg(label),
    sort_order = sqlc.arg(sort_order)
WHERE key = sqlc.arg(key)
RETURNING key, label, sort_order, built_in;

-- name: UpdateTroubleshootingProjectSortOrder :one
UPDATE troubleshooting_projects
SET sort_order = sqlc.arg(sort_order)
WHERE key = sqlc.arg(key)
RETURNING key, label, sort_order, built_in;

-- name: ListTroubleshootingProjectGuideCounts :many
SELECT project_key AS key, COUNT(*)::BIGINT AS guide_count
FROM troubleshooting_guide_projects
GROUP BY project_key;

-- name: CountTroubleshootingProjectGuides :one
SELECT COUNT(*)::BIGINT
FROM troubleshooting_guide_projects
WHERE project_key = $1;

-- name: DeleteTroubleshootingProject :execrows
DELETE FROM troubleshooting_projects
WHERE key = $1
  AND built_in = FALSE;
