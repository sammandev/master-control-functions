package db

import (
	"strings"
	"testing"
)

func TestTroubleshootingMCPV2MigrationDefinition(t *testing.T) {
	migrations, err := loadMigrationsFrom("postgres_migrations")
	if err != nil {
		t.Fatal(err)
	}
	m := findMigration(t, migrations, 21, "0021_mcp_troubleshooting_v2.sql")
	for _, text := range []string{
		"CREATE VIEW mcp_v2_troubleshooting_guides",
		"CREATE VIEW mcp_v2_troubleshooting_steps",
		"CREATE VIEW mcp_v2_troubleshooting_categories",
		"CREATE VIEW mcp_v2_troubleshooting_projects",
	} {
		if !strings.Contains(m.SQL, text) {
			t.Errorf("migration missing %q", text)
		}
	}
	// Additive only: the v1 contract and every table stay untouched.
	for _, text := range []string{"ALTER TABLE", "DROP", "mcp_v1_"} {
		if strings.Contains(m.SQL, text) {
			t.Errorf("migration must not contain %q", text)
		}
	}
}

func TestTroubleshootingMCPV2ViewsExposeScopeProjectsAndFeedback(t *testing.T) {
	migrations, err := loadMigrationsFrom("postgres_migrations")
	if err != nil {
		t.Fatal(err)
	}
	d := openIsolatedPostgres(t)
	for _, m := range migrations {
		if _, err := d.Exec(m.SQL); err != nil {
			t.Fatalf("migration %d: %v", m.Version, err)
		}
	}
	const now = "2026-12-06T00:00:00Z"
	var tagged, legacy int64
	if err := d.QueryRow(`INSERT INTO troubleshooting_guides
		(title, category, device_name, function_name, created_at, updated_at, scope_tags)
		VALUES ('Tagged', 'measurement', 'WIFI_TEST', 'TX_MULTI_VERIFICATION', $1, $1,
		'{"device_names":["WIFI_TEST","BT_TEST"],"function_names":["TX_MULTI_VERIFICATION","RX_VERIFY"],"category_keys":["measurement","production"]}')
		RETURNING id`, now).Scan(&tagged); err != nil {
		t.Fatal(err)
	}
	if err := d.QueryRow(`INSERT INTO troubleshooting_guides
		(title, category, device_name, function_name, created_at, updated_at)
		VALUES ('Legacy', 'execution', '', 'MAIN_FLOW', $1, $1) RETURNING id`, now).Scan(&legacy); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`
		INSERT INTO troubleshooting_steps (guide_id, position, title, instruction) VALUES
			($1, 2, 'Second', 'Do the second thing'), ($1, 1, 'First', 'Do the first thing');
		`, tagged); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO troubleshooting_projects (key, label, sort_order) VALUES
		('beta', 'Beta', 9001), ('alpha', 'Alpha', 9002)`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO troubleshooting_guide_projects (guide_id, project_key) VALUES ($1, 'beta'), ($1, 'alpha')`, tagged); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO troubleshooting_feedback (guide_id, helpful, created_at) VALUES
		($1, TRUE, $2), ($1, TRUE, $2), ($1, FALSE, $2)`, tagged, now); err != nil {
		t.Fatal(err)
	}

	const guideQuery = `SELECT device_names::text, function_names::text, category_keys::text,
		project_keys::text, step_count, helpful_count, not_helpful_count
		FROM mcp_v2_troubleshooting_guides WHERE id=$1`
	for _, item := range []struct {
		id                                      int64
		devices, functions, categories, project string
		steps, helpful, notHelpful              int64
	}{
		{tagged, `["WIFI_TEST", "BT_TEST"]`, `["TX_MULTI_VERIFICATION", "RX_VERIFY"]`, `["measurement", "production"]`, `["alpha", "beta"]`, 2, 2, 1},
		{legacy, `[""]`, `["MAIN_FLOW"]`, `["execution"]`, `[]`, 0, 0, 0},
	} {
		var devices, functions, categories, project string
		var steps, helpful, notHelpful int64
		if err := d.QueryRow(guideQuery, item.id).Scan(&devices, &functions, &categories, &project, &steps, &helpful, &notHelpful); err != nil {
			t.Fatal(err)
		}
		if devices != item.devices || functions != item.functions || categories != item.categories || project != item.project ||
			steps != item.steps || helpful != item.helpful || notHelpful != item.notHelpful {
			t.Errorf("guide %d = %s %s %s %s steps=%d helpful=%d not_helpful=%d",
				item.id, devices, functions, categories, project, steps, helpful, notHelpful)
		}
	}

	var titles string
	if err := d.QueryRow(`SELECT string_agg(title, ',') FROM
		(SELECT title FROM mcp_v2_troubleshooting_steps WHERE guide_id=$1 ORDER BY position) s`, tagged).Scan(&titles); err != nil {
		t.Fatal(err)
	}
	if titles != "First,Second" {
		t.Errorf("steps = %q", titles)
	}
	var label string
	if err := d.QueryRow(`SELECT label FROM mcp_v2_troubleshooting_projects WHERE key='alpha' AND sort_order=9002`).Scan(&label); err != nil || label != "Alpha" {
		t.Errorf("project label = %q, %v", label, err)
	}
	var categories int64
	if err := d.QueryRow(`SELECT count(*) FROM mcp_v2_troubleshooting_categories WHERE key IN ('measurement','production','execution') AND label <> '' AND sort_order > 0`).Scan(&categories); err != nil || categories != 3 {
		t.Errorf("categories = %d, %v", categories, err)
	}
}
