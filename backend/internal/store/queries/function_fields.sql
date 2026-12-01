-- Function-owned parameters and criteria. Each row belongs to exactly one
-- Function (function_id) and is unique by name within it.

-- name: UpsertFunctionParameter :one
INSERT INTO function_parameters (
    function_id, name, position, required, description, type, unit,
    default_value, allowed_values, cardinality, value_pattern, source_file,
    created_at, updated_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
ON CONFLICT (function_id, name) DO UPDATE SET
    position = EXCLUDED.position,
    required = EXCLUDED.required,
    description = EXCLUDED.description,
    type = EXCLUDED.type,
    unit = EXCLUDED.unit,
    default_value = EXCLUDED.default_value,
    allowed_values = EXCLUDED.allowed_values,
    cardinality = EXCLUDED.cardinality,
    value_pattern = EXCLUDED.value_pattern,
    source_file = EXCLUDED.source_file,
    updated_at = EXCLUDED.updated_at
RETURNING id, function_id, name, position, required, description, type, unit,
          default_value, allowed_values, cardinality, value_pattern,
          source_file, created_at, updated_at;

-- name: InsertFunctionParameter :one
INSERT INTO function_parameters (
    function_id, name, position, required, description, type, unit,
    default_value, allowed_values, cardinality, value_pattern, source_file,
    created_at, updated_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
RETURNING id, function_id, name, position, required, description, type, unit,
          default_value, allowed_values, cardinality, value_pattern,
          source_file, created_at, updated_at;

-- name: UpdateFunctionParameter :one
UPDATE function_parameters SET
    name = sqlc.arg('name'),
    position = sqlc.narg('position'),
    required = sqlc.arg('required'),
    description = sqlc.arg('description'),
    type = sqlc.arg('type'),
    unit = sqlc.arg('unit'),
    default_value = sqlc.narg('default_value'),
    allowed_values = sqlc.arg('allowed_values'),
    cardinality = sqlc.arg('cardinality'),
    value_pattern = sqlc.arg('value_pattern'),
    source_file = sqlc.arg('source_file'),
    updated_at = sqlc.arg('updated_at')
WHERE id = sqlc.arg('id') AND function_id = sqlc.arg('function_id')
RETURNING id, function_id, name, position, required, description, type, unit,
          default_value, allowed_values, cardinality, value_pattern,
          source_file, created_at, updated_at;

-- name: DeleteFunctionParameter :execrows
DELETE FROM function_parameters WHERE id = $1 AND function_id = $2;

-- name: GetFunctionParameter :one
SELECT id, function_id, name, position, required, description, type, unit,
       default_value, allowed_values, cardinality, value_pattern,
       source_file, created_at, updated_at
FROM function_parameters
WHERE id = $1 AND function_id = $2;

-- name: ListFunctionParameters :many
SELECT id, function_id, name, position, required, description, type, unit,
       default_value, allowed_values, cardinality, value_pattern,
       source_file, created_at, updated_at
FROM function_parameters
WHERE function_id = $1
ORDER BY position NULLS LAST, name, id;

-- name: ListAllFunctionParameters :many
SELECT p.id, p.function_id, f.source AS function_source,
       f.interface AS function_interface, f.name AS function_name,
       p.name, p.position, p.required, p.description, p.type, p.unit,
       p.default_value, p.allowed_values, p.cardinality, p.value_pattern,
       p.source_file, p.created_at, p.updated_at
FROM function_parameters p
JOIN functions f ON f.id = p.function_id
ORDER BY p.id;

-- name: UpsertFunctionCriterion :one
INSERT INTO function_criteria (
    function_id, name, position, required, description, type, unit,
    default_value, allowed_values, cardinality, value_pattern, source_file,
    created_at, updated_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
ON CONFLICT (function_id, name) DO UPDATE SET
    position = EXCLUDED.position,
    required = EXCLUDED.required,
    description = EXCLUDED.description,
    type = EXCLUDED.type,
    unit = EXCLUDED.unit,
    default_value = EXCLUDED.default_value,
    allowed_values = EXCLUDED.allowed_values,
    cardinality = EXCLUDED.cardinality,
    value_pattern = EXCLUDED.value_pattern,
    source_file = EXCLUDED.source_file,
    updated_at = EXCLUDED.updated_at
RETURNING id, function_id, name, position, required, description, type, unit,
          default_value, allowed_values, cardinality, value_pattern,
          source_file, created_at, updated_at;

-- name: InsertFunctionCriterion :one
INSERT INTO function_criteria (
    function_id, name, position, required, description, type, unit,
    default_value, allowed_values, cardinality, value_pattern, source_file,
    created_at, updated_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
RETURNING id, function_id, name, position, required, description, type, unit,
          default_value, allowed_values, cardinality, value_pattern,
          source_file, created_at, updated_at;

-- name: UpdateFunctionCriterion :one
UPDATE function_criteria SET
    name = sqlc.arg('name'),
    position = sqlc.narg('position'),
    required = sqlc.arg('required'),
    description = sqlc.arg('description'),
    type = sqlc.arg('type'),
    unit = sqlc.arg('unit'),
    default_value = sqlc.narg('default_value'),
    allowed_values = sqlc.arg('allowed_values'),
    cardinality = sqlc.arg('cardinality'),
    value_pattern = sqlc.arg('value_pattern'),
    source_file = sqlc.arg('source_file'),
    updated_at = sqlc.arg('updated_at')
WHERE id = sqlc.arg('id') AND function_id = sqlc.arg('function_id')
RETURNING id, function_id, name, position, required, description, type, unit,
          default_value, allowed_values, cardinality, value_pattern,
          source_file, created_at, updated_at;

-- name: DeleteFunctionCriterion :execrows
DELETE FROM function_criteria WHERE id = $1 AND function_id = $2;

-- name: GetFunctionCriterion :one
SELECT id, function_id, name, position, required, description, type, unit,
       default_value, allowed_values, cardinality, value_pattern,
       source_file, created_at, updated_at
FROM function_criteria
WHERE id = $1 AND function_id = $2;

-- name: ListFunctionCriteria :many
SELECT id, function_id, name, position, required, description, type, unit,
       default_value, allowed_values, cardinality, value_pattern,
       source_file, created_at, updated_at
FROM function_criteria
WHERE function_id = $1
ORDER BY position NULLS LAST, name, id;

-- name: ListAllFunctionCriteria :many
SELECT c.id, c.function_id, f.source AS function_source,
       f.interface AS function_interface, f.name AS function_name,
       c.name, c.position, c.required, c.description, c.type, c.unit,
       c.default_value, c.allowed_values, c.cardinality, c.value_pattern,
       c.source_file, c.created_at, c.updated_at
FROM function_criteria c
JOIN functions f ON f.id = c.function_id
ORDER BY c.id;
