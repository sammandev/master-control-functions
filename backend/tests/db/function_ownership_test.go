package db_test

import (
	"database/sql"
	"testing"

	"webprogfndb/internal/db"
)

func count(t *testing.T, d *sql.DB, query string) int {
	t.Helper()
	var n int
	if err := d.QueryRow(query).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

func TestBackfillPlacesLegacyCatalog(t *testing.T) {
	d := openTemp(t)
	if err := db.MigrateThrough(d, 14); err != nil {
		t.Fatalf("MigrateThrough 14: %v", err)
	}

	const now = "2026-11-30T00:00:00Z"
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := d.Exec(query, args...); err != nil {
			t.Fatalf("exec %q: %v", query, err)
		}
	}
	exec(`INSERT INTO functions (source, interface, name, created_at, updated_at) VALUES
		('BUILT-IN', 'TELNET', 'OPEN', $1, $1),
		('BUILT-IN', 'SSH', 'OPEN', $1, $1)`, now)
	// The MODE scope is stored unnormalized; backfill must trim and uppercase it.
	exec(`INSERT INTO parameter_links (function_source, function_name, device_name, name, position, required, created_at, updated_at) VALUES
		('BUILT-IN', 'OPEN', '', 'FREQ', 1, 0, $1, $1),
		('BUILT-IN', 'OPEN', ' telnet ', 'MODE', 2, 1, $1, $1),
		('BUILT-IN', 'OPEN', 'GPIB', 'X', 3, 0, $1, $1)`, now)
	exec(`INSERT INTO parameter_definitions (name, device_name, created_at, updated_at) VALUES
		('UNUSED', '', $1, $1)`, now)

	legacy := map[string]int{}
	for _, table := range []string{"functions", "parameter_definitions", "parameter_links", "criteria_definitions", "criteria_links", "examples"} {
		legacy[table] = count(t, d, `SELECT COUNT(*) FROM `+table)
	}

	if err := db.MigratePostgres(d); err != nil {
		t.Fatalf("MigratePostgres: %v", err)
	}

	var iface, name string
	var required int64
	if err := d.QueryRow(`SELECT f.interface, p.name, p.required
		FROM function_parameters p JOIN functions f ON f.id = p.function_id`).Scan(&iface, &name, &required); err != nil {
		t.Fatalf("function_parameters: %v", err)
	}
	if iface != "TELNET" || name != "MODE" || required != 1 {
		t.Fatalf("function_parameters = (%s, %s, %d), want (TELNET, MODE, 1)", iface, name, required)
	}
	if n := count(t, d, `SELECT COUNT(*) FROM function_parameters`); n != 1 {
		t.Fatalf("function_parameters count = %d, want 1", n)
	}

	rows, err := d.Query(`SELECT name, reason, status FROM catalog_review_items ORDER BY name`)
	if err != nil {
		t.Fatalf("review items: %v", err)
	}
	defer rows.Close()
	got := map[string]string{}
	for rows.Next() {
		var itemName, reason, status string
		if err := rows.Scan(&itemName, &reason, &status); err != nil {
			t.Fatalf("scan: %v", err)
		}
		if status != "pending" {
			t.Fatalf("review item %s status = %s, want pending", itemName, status)
		}
		got[itemName] = reason
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows: %v", err)
	}
	want := map[string]string{"FREQ": "ambiguous", "X": "cross_device", "UNUSED": "unlinked_definition"}
	if len(got) != len(want) {
		t.Fatalf("review items = %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("review items = %v, want %v", got, want)
		}
	}

	var linkName, linkIface string
	if err := d.QueryRow(`SELECT name, function_interface FROM mcp_v1_parameter_links`).Scan(&linkName, &linkIface); err != nil {
		t.Fatalf("mcp_v1_parameter_links: %v", err)
	}
	if linkName != "MODE" || linkIface != "TELNET" {
		t.Fatalf("mcp_v1_parameter_links = (%s, %s), want (MODE, TELNET)", linkName, linkIface)
	}

	for table, before := range legacy {
		if after := count(t, d, `SELECT COUNT(*) FROM `+table); after != before {
			t.Fatalf("%s rows = %d after backfill, want %d", table, after, before)
		}
	}
}
