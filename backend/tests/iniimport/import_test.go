package iniimport_test

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"webprogfndb/internal/db"
	"webprogfndb/internal/iniimport"
	"webprogfndb/tests/support/testdb"
)

func openINIImportTestDB(t *testing.T) *sql.DB {
	t.Helper()
	d, err := testdb.Open(t)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { d.Close() })
	if err := db.MigratePostgres(d); err != nil {
		t.Fatalf("MigratePostgres: %v", err)
	}
	return d
}

func execINIImportSQL(t *testing.T, d *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := d.Exec(query, args...); err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
}

func countINIImportRows(t *testing.T, d *sql.DB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := d.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatalf("count %q: %v", query, err)
	}
	return n
}

func TestImportAdditiveDryRunAndIdempotency(t *testing.T) {
	d := openINIImportTestDB(t)
	const now = "2026-01-01T00:00:00Z"
	execINIImportSQL(t, d, `INSERT INTO devices (name, created_at, updated_at, source) VALUES
		('TEST PROGRAM', $1, $1, 'BUILT-IN'),
		('IOT', $1, $1, NULL),
		('WIFI_TEST', $1, $1, 'DLL'),
		('MACRO', $1, $1, 'BUILT-IN')`, now)
	execINIImportSQL(t, d, `INSERT INTO functions
		(source, interface, name, description, created_at, updated_at)
		VALUES ('BUILT-IN', 'TEST PROGRAM', 'DELAY', 'keep me', $1, $1)`, now)

	rows, parseSkipped := iniimport.ParseFile("sample.ini", strings.Join([]string{
		executableLine("Test Program", "Delay"),
		executableLine("DLLIOT", "DUT_INSERT"),
		executableLine("DLLIOT", "DUT_INSERT"),
		executableLine("DLLWIFI_TEST", "NEW_WIFI_FUNCTION"),
		executableLine("FTP", "COPY_TEST_RESULTS_ALLCSV"),
		executableLine("MACRO", "REUSABLE_MACRO"),
	}, "\n"))
	if len(parseSkipped) != 0 {
		t.Fatalf("parse skips: %+v", parseSkipped)
	}
	parsed := iniimport.ParseResult{
		Files:   1,
		Rows:    rows,
		Skipped: parseSkipped,
		MacroDefinitions: []iniimport.MacroDefinition{
			{File: "MACRO_LIST.ini", Line: 3, Name: "REUSABLE_MACRO"},
		},
	}

	devicesBefore := countINIImportRows(t, d, `SELECT COUNT(*) FROM devices`)
	functionsBefore := countINIImportRows(t, d, `SELECT COUNT(*) FROM functions`)
	dryRun, err := iniimport.Import(context.Background(), d, parsed, true)
	if err != nil {
		t.Fatalf("dry-run import: %v", err)
	}
	if !dryRun.DryRun || dryRun.Summary.DevicesCreated != 1 || dryRun.Summary.FunctionsCreated != 4 ||
		dryRun.Summary.SourcesBackfilled != 1 || dryRun.Summary.RowsSkipped != 1 {
		t.Fatalf("dry-run summary = %+v", dryRun.Summary)
	}
	if got := countINIImportRows(t, d, `SELECT COUNT(*) FROM devices`); got != devicesBefore {
		t.Fatalf("dry-run changed devices: %d, want %d", got, devicesBefore)
	}
	if got := countINIImportRows(t, d, `SELECT COUNT(*) FROM functions`); got != functionsBefore {
		t.Fatalf("dry-run changed functions: %d, want %d", got, functionsBefore)
	}

	applied, err := iniimport.Import(context.Background(), d, parsed, false)
	if err != nil {
		t.Fatalf("apply import: %v", err)
	}
	if applied.Summary != dryRun.Summary {
		t.Fatalf("applied summary %+v differs from dry-run %+v", applied.Summary, dryRun.Summary)
	}

	var source string
	if err := d.QueryRow(`SELECT source FROM devices WHERE name = 'IOT'`).Scan(&source); err != nil {
		t.Fatalf("read IOT source: %v", err)
	}
	if source != "DLL" {
		t.Fatalf("IOT source = %s, want DLL", source)
	}
	if err := d.QueryRow(`SELECT source FROM devices WHERE name = 'FTP'`).Scan(&source); err != nil {
		t.Fatalf("read FTP source: %v", err)
	}
	if source != "BUILT-IN" {
		t.Fatalf("FTP source = %s, want BUILT-IN", source)
	}

	// This is the visibility shape consumed by GET /api/functions?interface=<device>:
	// the function is a row in functions whose interface is exactly the device.
	if n := countINIImportRows(t, d,
		`SELECT COUNT(*) FROM functions WHERE interface = 'IOT' AND source = 'DLL' AND name = 'DUT_INSERT'`); n != 1 {
		t.Fatalf("visible IOT/DUT_INSERT rows = %d, want 1", n)
	}
	if n := countINIImportRows(t, d,
		`SELECT COUNT(*) FROM functions WHERE interface = 'FTP' AND source = 'BUILT-IN' AND name = 'COPY_TEST_RESULTS_ALLCSV'`); n != 1 {
		t.Fatalf("visible FTP/COPY_TEST_RESULTS_ALLCSV rows = %d, want 1", n)
	}
	if n := countINIImportRows(t, d,
		`SELECT COUNT(*) FROM functions WHERE interface = 'MACRO' AND source = 'BUILT-IN' AND name = 'REUSABLE_MACRO'`); n != 1 {
		t.Fatalf("visible MACRO/REUSABLE_MACRO rows = %d, want 1", n)
	}

	var description, category, role, phase string
	if err := d.QueryRow(`SELECT description, category, execution_role, execution_phase
		FROM functions WHERE interface = 'IOT' AND name = 'DUT_INSERT'`).Scan(&description, &category, &role, &phase); err != nil {
		t.Fatalf("read bare function fields: %v", err)
	}
	if description != "" || category != "" || role != "" || phase != "" {
		t.Fatalf("bare fields = (%q, %q, %q, %q), want empty", description, category, role, phase)
	}
	if err := d.QueryRow(`SELECT description FROM functions
		WHERE interface = 'TEST PROGRAM' AND name = 'DELAY'`).Scan(&description); err != nil {
		t.Fatalf("read existing function: %v", err)
	}
	if description != "keep me" {
		t.Fatalf("existing function description = %q, want unchanged %q", description, "keep me")
	}

	second, err := iniimport.Import(context.Background(), d, parsed, false)
	if err != nil {
		t.Fatalf("second import: %v", err)
	}
	if second.Summary.DevicesCreated != 0 || second.Summary.FunctionsCreated != 0 || second.Summary.SourcesBackfilled != 0 {
		t.Fatalf("second run wrote rows: %+v", second.Summary)
	}
	if n := countINIImportRows(t, d, `SELECT COUNT(*) FROM functions`); n != functionsBefore+4 {
		t.Fatalf("functions after second run = %d, want %d", n, functionsBefore+4)
	}
	if n := countINIImportRows(t, d, `SELECT COUNT(*) FROM devices`); n != devicesBefore+1 {
		t.Fatalf("devices after second run = %d, want %d", n, devicesBefore+1)
	}
}
