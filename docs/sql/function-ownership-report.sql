-- Operator verification report for migration 0015 (ADR-0014).
-- Run against a copy of production before cutover and again after migration:
--   psql "$DATABASE_URL" -f docs/sql/function-ownership-report.sql
-- The first two result tables reconcile legacy rows with owned rows and review
-- items. Review rows with reason unlinked_definition represent dictionary rows,
-- not link rows, so they are reported separately.

\echo 'Placement counts by kind'
SELECT kind,
       legacy_rows,
       owned_rows,
       review_rows,
       definition_review_rows,
       owned_rows + review_rows - definition_review_rows - legacy_rows AS link_row_difference
FROM (
    SELECT 'parameter'::text AS kind,
           (SELECT count(*) FROM parameter_links) AS legacy_rows,
           (SELECT count(*) FROM function_parameters) AS owned_rows,
           (SELECT count(*) FROM catalog_review_items WHERE kind = 'parameter') AS review_rows,
           (SELECT count(*) FROM catalog_review_items WHERE kind = 'parameter' AND reason = 'unlinked_definition') AS definition_review_rows
    UNION ALL
    SELECT 'criterion'::text,
           (SELECT count(*) FROM criteria_links),
           (SELECT count(*) FROM function_criteria),
           (SELECT count(*) FROM catalog_review_items WHERE kind = 'criterion'),
           (SELECT count(*) FROM catalog_review_items WHERE kind = 'criterion' AND reason = 'unlinked_definition')
    UNION ALL
    SELECT 'example'::text,
           (SELECT count(*) FROM examples),
           (SELECT count(*) FROM function_examples),
           (SELECT count(*) FROM catalog_review_items WHERE kind = 'example'),
           0
) counts
ORDER BY kind;

\echo 'Definition counts exposed through the compatibility views'
SELECT 'parameter_definitions'::text AS kind,
       (SELECT count(*) FROM parameter_definitions) AS legacy_rows,
       (SELECT count(*) FROM mcp_v1_parameter_definitions) AS v1_definition_rows,
       (SELECT count(*) FROM catalog_review_items WHERE kind = 'parameter' AND reason = 'unlinked_definition') AS unlinked_definition_reviews
UNION ALL
SELECT 'criteria_definitions'::text,
       (SELECT count(*) FROM criteria_definitions),
       (SELECT count(*) FROM mcp_v1_criteria_definitions),
       (SELECT count(*) FROM catalog_review_items WHERE kind = 'criterion' AND reason = 'unlinked_definition');

\echo 'Review items by status, kind, and reason'
SELECT status, kind, reason, count(*) AS items
FROM catalog_review_items
GROUP BY status, kind, reason
ORDER BY status, kind, reason;

\echo 'Legacy Global Functions still requiring review'
SELECT count(*) AS global_functions
FROM functions
WHERE interface = '';

\echo 'Same-device keys with conflicting v1 definition values'
SELECT kind, device_name, name, owned_rows, variants
FROM (
    SELECT 'parameter'::text AS kind,
           f.interface AS device_name,
           p.name,
           count(*) AS owned_rows,
           count(DISTINCT concat_ws(chr(31),
               p.description, p.type, p.unit, coalesce(p.default_value, chr(30)),
               p.allowed_values, p.cardinality, p.value_pattern, p.required::text)) AS variants
    FROM function_parameters p
    JOIN functions f ON f.id = p.function_id
    GROUP BY f.interface, p.name
    UNION ALL
    SELECT 'criterion'::text,
           f.interface,
           c.name,
           count(*),
           count(DISTINCT concat_ws(chr(31),
               c.description, c.type, c.unit, coalesce(c.default_value, chr(30)),
               c.allowed_values, c.cardinality, c.value_pattern, c.required::text))
    FROM function_criteria c
    JOIN functions f ON f.id = c.function_id
    GROUP BY f.interface, c.name
) conflicts
WHERE variants > 1
ORDER BY device_name, kind, name;
