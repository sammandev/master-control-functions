-- Read-only catalog readers used by the migration 15 backfill; workbook
-- imports also use ListCatalogFunctions. Legacy tables are never written by
-- Function-owned code.

-- name: ListLegacyParameterDefinitions :many
SELECT id, name, device_name, description, type, unit, default_value,
       allowed_values, cardinality, value_pattern
FROM parameter_definitions
ORDER BY id;

-- name: ListLegacyCriteriaDefinitions :many
SELECT id, name, device_name, description, type, unit, default_value,
       allowed_values, cardinality, value_pattern
FROM criteria_definitions
ORDER BY id;

-- name: ListLegacyParameterLinks :many
SELECT id, function_source, function_name, device_name, name, position,
       required, source_file
FROM parameter_links
ORDER BY id;

-- name: ListLegacyCriteriaLinks :many
SELECT id, function_source, function_name, device_name, name, position,
       required, source_file
FROM criteria_links
ORDER BY id;

-- name: ListLegacyExamples :many
SELECT id, function_source, function_name, device_name, script, meaning
FROM examples
ORDER BY id;

-- name: ListCatalogFunctions :many
SELECT id, source, interface, name
FROM functions
ORDER BY id;
