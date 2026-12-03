-- Application-wide search (GET /api/search). Every query matches the term
-- as a case-insensitive literal substring via strpos, so %, _ and \ are
-- never wildcards. total is the true match count (window over the full
-- match set); rows are capped candidates ordered exact title, title
-- prefix, then title, and the handler ranks them again with rankHit.

-- name: SearchDevices :many
SELECT v.name, v.source, COUNT(*) OVER () AS total
FROM (
    SELECT d.name, COALESCE(d.source, '') AS source FROM devices d
    UNION
    SELECT f.interface AS name, '' AS source FROM functions f
    WHERE f.interface <> ''
      AND NOT EXISTS (SELECT 1 FROM devices r WHERE r.name = f.interface)
) v
WHERE strpos(lower(v.name), lower(sqlc.arg('q')::text)) > 0
ORDER BY lower(v.name) = lower(sqlc.arg('q')::text) DESC,
         strpos(lower(v.name), lower(sqlc.arg('q')::text)) = 1 DESC,
         v.name
LIMIT sqlc.arg('max_rows')::bigint;

-- name: SearchFunctions :many
SELECT f.id, f.source, f.interface, f.name, f.description, COUNT(*) OVER () AS total
FROM functions f
WHERE strpos(lower(f.name), lower(sqlc.arg('q')::text)) > 0
   OR strpos(lower(f.description), lower(sqlc.arg('q')::text)) > 0
ORDER BY lower(f.name) = lower(sqlc.arg('q')::text) DESC,
         strpos(lower(f.name), lower(sqlc.arg('q')::text)) = 1 DESC,
         f.name, f.id
LIMIT sqlc.arg('max_rows')::bigint;

-- name: SearchFunctionParameters :many
SELECT p.id, p.name, p.description, f.id AS function_id, f.interface,
       f.name AS function_name, COUNT(*) OVER () AS total
FROM function_parameters p
JOIN functions f ON f.id = p.function_id
WHERE strpos(lower(p.name), lower(sqlc.arg('q')::text)) > 0
   OR strpos(lower(p.description), lower(sqlc.arg('q')::text)) > 0
ORDER BY lower(p.name) = lower(sqlc.arg('q')::text) DESC,
         strpos(lower(p.name), lower(sqlc.arg('q')::text)) = 1 DESC,
         p.name, p.id
LIMIT sqlc.arg('max_rows')::bigint;

-- name: SearchFunctionCriteria :many
SELECT c.id, c.name, c.description, f.id AS function_id, f.interface,
       f.name AS function_name, COUNT(*) OVER () AS total
FROM function_criteria c
JOIN functions f ON f.id = c.function_id
WHERE strpos(lower(c.name), lower(sqlc.arg('q')::text)) > 0
   OR strpos(lower(c.description), lower(sqlc.arg('q')::text)) > 0
ORDER BY lower(c.name) = lower(sqlc.arg('q')::text) DESC,
         strpos(lower(c.name), lower(sqlc.arg('q')::text)) = 1 DESC,
         c.name, c.id
LIMIT sqlc.arg('max_rows')::bigint;

-- name: SearchFunctionExamples :many
SELECT e.id, e.script, e.meaning, f.id AS function_id, f.interface,
       f.name AS function_name, COUNT(*) OVER () AS total
FROM function_examples e
JOIN functions f ON f.id = e.function_id
WHERE strpos(lower(e.script), lower(sqlc.arg('q')::text)) > 0
   OR strpos(lower(e.meaning), lower(sqlc.arg('q')::text)) > 0
ORDER BY lower(e.script) = lower(sqlc.arg('q')::text) DESC,
         strpos(lower(e.script), lower(sqlc.arg('q')::text)) = 1 DESC,
         e.script, e.id
LIMIT sqlc.arg('max_rows')::bigint;

-- name: SearchSequences :many
SELECT s.id, s.name, s.description, COUNT(*) OVER () AS total
FROM sequences s
WHERE strpos(lower(s.name), lower(sqlc.arg('q')::text)) > 0
   OR strpos(lower(s.description), lower(sqlc.arg('q')::text)) > 0
ORDER BY lower(s.name) = lower(sqlc.arg('q')::text) DESC,
         strpos(lower(s.name), lower(sqlc.arg('q')::text)) = 1 DESC,
         s.name, s.id
LIMIT sqlc.arg('max_rows')::bigint;

-- name: SearchTroubleshootingGuides :many
SELECT g.id, g.title, g.description, g.symptom, g.root_cause, g.final_solution, g.device_name, COUNT(*) OVER () AS total
FROM troubleshooting_guides g
WHERE strpos(lower(g.title), lower(sqlc.arg('q')::text)) > 0
   OR strpos(lower(g.description), lower(sqlc.arg('q')::text)) > 0
   OR strpos(lower(g.symptom), lower(sqlc.arg('q')::text)) > 0
   OR strpos(lower(g.root_cause), lower(sqlc.arg('q')::text)) > 0
   OR strpos(lower(g.final_solution), lower(sqlc.arg('q')::text)) > 0
ORDER BY lower(g.title) = lower(sqlc.arg('q')::text) DESC,
         strpos(lower(g.title), lower(sqlc.arg('q')::text)) = 1 DESC,
         g.title, g.id
LIMIT sqlc.arg('max_rows')::bigint;

-- name: SearchPendingReviewItems :many
SELECT r.id, r.kind, r.reason, r.name, r.function_name, r.device_name,
       COUNT(*) OVER () AS total
FROM catalog_review_items r
WHERE r.status = 'pending'
  AND (strpos(lower(r.name), lower(sqlc.arg('q')::text)) > 0
    OR strpos(lower(r.function_name), lower(sqlc.arg('q')::text)) > 0)
ORDER BY lower(r.name) = lower(sqlc.arg('q')::text) DESC,
         strpos(lower(r.name), lower(sqlc.arg('q')::text)) = 1 DESC,
         r.name, r.id
LIMIT sqlc.arg('max_rows')::bigint;
