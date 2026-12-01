-- name: GetRegisteredDevice :one
SELECT name, created_at, updated_at, source FROM devices WHERE name = $1;

-- name: InsertDevice :one
INSERT INTO devices (name, created_at, updated_at, source)
VALUES ($1, $2, $3, $4)
RETURNING name, created_at, updated_at, source;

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
     + (SELECT COUNT(*) FROM troubleshooting_guides g WHERE g.device_name = sqlc.arg(device));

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
) v
WHERE v.device_name <> ''
ON CONFLICT (name) DO NOTHING;
