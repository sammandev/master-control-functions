-- name: GetRegisteredDevice :one
SELECT name, created_at, updated_at, source, description FROM devices WHERE name = $1;

-- name: InsertDevice :one
INSERT INTO devices (name, created_at, updated_at, source, description)
VALUES ($1, $2, $3, $4, $5)
RETURNING name, created_at, updated_at, source, description;

-- name: UpsertDeviceDescription :one
-- Description-only write path (the registry row is the description's home):
-- insert or replace the description while refreshing updated_at. Other
-- registry metadata (source) survives the conflict update untouched.
INSERT INTO devices (name, created_at, updated_at, description)
VALUES ($1, $2, $2, $3)
ON CONFLICT (name) DO UPDATE SET description = $3, updated_at = $2
RETURNING name, created_at, updated_at, source, description;

-- name: UpsertDeviceSource :one
-- Source-only write path, mirroring UpsertDeviceDescription: insert or
-- replace the type while refreshing updated_at. Other registry metadata
-- (description) survives the conflict update untouched.
INSERT INTO devices (name, created_at, updated_at, source)
VALUES ($1, $2, $2, $3)
ON CONFLICT (name) DO UPDATE SET source = $3, updated_at = $2
RETURNING name, created_at, updated_at, source, description;

-- name: ListDeviceSources :many
SELECT name, source FROM devices WHERE source IS NOT NULL
UNION
SELECT f.interface, f.source FROM functions f
WHERE f.interface <> '' AND f.source IN ('BUILT-IN', 'DLL')
    AND NOT EXISTS (
            SELECT 1 FROM devices registered
            WHERE registered.name = f.interface AND registered.source IS NOT NULL
    )
ORDER BY name, source;

-- name: DeleteRegisteredDevice :execrows
DELETE FROM devices WHERE name = $1;

-- name: CountDeviceNameUsages :one
-- Content that carries a device name: Function interfaces and
-- Troubleshooting guide scopes. Owned rows follow their Function.
SELECT (SELECT COUNT(*) FROM functions f WHERE f.interface = sqlc.arg(device))
     + (SELECT COUNT(*) FROM troubleshooting_guides g WHERE g.device_name = sqlc.arg(device)::text OR (g.scope_tags->'device_names') ? sqlc.arg(device)::text);

-- name: RegisterImportedDeviceScopes :execrows
-- Auto-populate the registry from imported content (ADR-0013): every
-- distinct non-blank Function interface and Troubleshooting guide device
-- becomes a registered device. Idempotent (conflicts skipped); never
-- deletes, so manual registrations survive imports and resets.
INSERT INTO devices (name, created_at, updated_at)
SELECT v.device_name, $1, $1
FROM (
    SELECT interface AS device_name FROM functions
    UNION SELECT device_name FROM troubleshooting_guides
    UNION
    SELECT tags.value AS device_name
    FROM troubleshooting_guides g
    CROSS JOIN LATERAL jsonb_array_elements_text(g.scope_tags->'device_names') AS tags(value)
) v
WHERE v.device_name <> ''
ON CONFLICT (name) DO NOTHING;
