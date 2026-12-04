package iniimport

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// Summary is the operator-facing count set for one INI import.
type Summary struct {
	DevicesCreated    int
	FunctionsCreated  int
	SourcesBackfilled int
	RowsSkipped       int
}

// ImportResult carries the plan as well as the applied (or, for a dry run,
// planned) counts so the CLI can explain exactly what happened.
type ImportResult struct {
	DryRun  bool
	Plan    Plan
	Summary Summary
}

// Import plans and optionally applies additive catalog enrichment in one
// transaction. With dryRun=true it reads the catalog inside the transaction,
// returns exactly the plan it would have applied, and rolls back without
// writes. With dryRun=false the writes are inserts only, except for the
// explicit NULL-source backfill guarded by WHERE source IS NULL.
func Import(ctx context.Context, database *sql.DB, parsed ParseResult, dryRun bool) (*ImportResult, error) {
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	catalog, err := loadCatalog(ctx, tx)
	if err != nil {
		return nil, err
	}
	plan := BuildPlan(parsed, catalog)
	result := &ImportResult{
		DryRun: dryRun,
		Plan:   plan,
		Summary: Summary{
			DevicesCreated:    len(plan.Devices),
			FunctionsCreated:  len(plan.Functions),
			SourcesBackfilled: len(plan.SourceBackfills),
			RowsSkipped:       len(plan.Skipped),
		},
	}
	if dryRun {
		return result, nil
	}

	now := time.Now().UTC().Format(time.RFC3339)
	// Count rows actually inserted rather than trusting the plan blindly:
	// ON CONFLICT DO NOTHING makes even a concurrent additive writer harmless
	// without ever overwriting the row that won the race.
	result.Summary.DevicesCreated = 0
	result.Summary.FunctionsCreated = 0
	result.Summary.SourcesBackfilled = 0
	for _, device := range plan.Devices {
		affected, err := insertDeviceIfMissing(ctx, tx, device, now)
		if err != nil {
			return nil, fmt.Errorf("create device %s: %w", device.Name, err)
		}
		result.Summary.DevicesCreated += int(affected)
	}
	for _, backfill := range plan.SourceBackfills {
		affected, err := backfillDeviceSource(ctx, tx, backfill.Name, backfill.Source, now)
		if err != nil {
			return nil, fmt.Errorf("backfill device source %s: %w", backfill.Name, err)
		}
		result.Summary.SourcesBackfilled += int(affected)
	}
	for _, fn := range plan.Functions {
		affected, err := insertFunctionIfMissing(ctx, tx, fn, now)
		if err != nil {
			return nil, fmt.Errorf("create function %s/%s/%s: %w", fn.Source, fn.Interface, fn.Name, err)
		}
		result.Summary.FunctionsCreated += int(affected)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

// loadCatalog reads registered devices, devices derived from existing
// Function interfaces, and Function natural-key membership. A derived device
// carries its Function source when that source is unanimous; either way,
// Registered=false makes the planner add its missing registry row instead of
// treating registration as complete.
func loadCatalog(ctx context.Context, tx *sql.Tx) (Catalog, error) {
	deviceRows, err := tx.QueryContext(ctx, `
SELECT name, source, TRUE AS registered FROM devices
UNION ALL
SELECT f.interface,
       CASE WHEN COUNT(DISTINCT f.source) = 1 THEN MAX(f.source) ELSE NULL::text END,
       FALSE AS registered
FROM functions f
WHERE f.interface <> ''
  AND NOT EXISTS (
      SELECT 1 FROM devices registered
      WHERE lower(registered.name) = lower(f.interface)
  )
GROUP BY f.interface
ORDER BY 1`)
	if err != nil {
		return Catalog{}, fmt.Errorf("read devices: %w", err)
	}
	defer deviceRows.Close()

	var catalog Catalog
	for deviceRows.Next() {
		var device CatalogDevice
		var source sql.NullString
		if err := deviceRows.Scan(&device.Name, &source, &device.Registered); err != nil {
			return Catalog{}, fmt.Errorf("scan device: %w", err)
		}
		device.HasSource = source.Valid
		device.Source = source.String
		catalog.Devices = append(catalog.Devices, device)
	}
	if err := deviceRows.Err(); err != nil {
		return Catalog{}, fmt.Errorf("read devices: %w", err)
	}

	functionRows, err := tx.QueryContext(ctx, `SELECT source, interface, name FROM functions`)
	if err != nil {
		return Catalog{}, fmt.Errorf("read functions: %w", err)
	}
	defer functionRows.Close()
	for functionRows.Next() {
		var fn CatalogFunction
		if err := functionRows.Scan(&fn.Source, &fn.Interface, &fn.Name); err != nil {
			return Catalog{}, fmt.Errorf("scan function: %w", err)
		}
		catalog.Functions = append(catalog.Functions, fn)
	}
	if err := functionRows.Err(); err != nil {
		return Catalog{}, fmt.Errorf("read functions: %w", err)
	}
	return catalog, nil
}

func insertDeviceIfMissing(ctx context.Context, tx *sql.Tx, device DeviceInsert, now string) (int64, error) {
	result, err := tx.ExecContext(ctx, `
INSERT INTO devices (name, created_at, updated_at, source)
VALUES ($1, $2, $2, $3)
ON CONFLICT (name) DO NOTHING`,
		device.Name, now, device.Source)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func backfillDeviceSource(ctx context.Context, tx *sql.Tx, name, source, now string) (int64, error) {
	result, err := tx.ExecContext(ctx,
		`UPDATE devices SET source = $1, updated_at = $2 WHERE name = $3 AND source IS NULL`,
		source, now, name)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func insertFunctionIfMissing(ctx context.Context, tx *sql.Tx, fn FunctionInsert, now string) (int64, error) {
	result, err := tx.ExecContext(ctx, `
INSERT INTO functions (
    source, interface, name, description, convention,
    category, execution_role, execution_phase, created_at, updated_at
) VALUES ($1, $2, $3, '', NULL, '', '', '', $4, $4)
ON CONFLICT (source, interface, name) DO NOTHING`,
		fn.Source, fn.Interface, fn.Name, now)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}
