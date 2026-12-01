package db

import (
	"strings"
	"testing"
)

func TestTroubleshootingProjectsMigrationDefinition(t *testing.T) {
	migrations, err := loadMigrationsFrom("postgres_migrations")
	if err != nil {
		t.Fatal(err)
	}
	m := findMigration(t, migrations, 12, "0012_troubleshooting_projects.sql")
	for _, text := range []string{"DROP COLUMN severity", "DROP COLUMN error_code", "DROP TABLE troubleshooting_severities", "CREATE TABLE troubleshooting_projects", "CREATE TABLE troubleshooting_guide_projects", "PRIMARY KEY (guide_id, project_key)", "REFERENCES troubleshooting_guides(id) ON DELETE CASCADE", "REFERENCES troubleshooting_projects(key) ON DELETE CASCADE", "lower(label)"} {
		if !strings.Contains(m.SQL, text) {
			t.Errorf("migration missing %q", text)
		}
	}
}

// Operator-only: proves migration preserves all guide/step text and IDs, starts
// with no assignments, retires columns and retains existing MCP reader grants.
func TestTroubleshootingProjectsMigrationPreservesContent(t *testing.T) {
	migrations, err := loadMigrationsFrom("postgres_migrations")
	if err != nil {
		t.Fatal(err)
	}
	d := openIsolatedPostgres(t)
	for _, m := range migrations {
		if m.Version >= 12 {
			break
		}
		if _, err := d.Exec(m.SQL); err != nil {
			t.Fatalf("migration %d: %v", m.Version, err)
		}
	}
	const guideSnapshot = `SELECT jsonb_agg(to_jsonb(g)-'severity'-'error_code' ORDER BY id)::text FROM troubleshooting_guides g`
	const stepSnapshot = `SELECT jsonb_agg(to_jsonb(s) ORDER BY id)::text FROM troubleshooting_steps s`
	var guides, steps string
	if err := d.QueryRow(guideSnapshot).Scan(&guides); err != nil {
		t.Fatal(err)
	}
	if err := d.QueryRow(stepSnapshot).Scan(&steps); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`GRANT SELECT ON mcp_v1_troubleshooting_guides TO PUBLIC`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(findMigration(t, migrations, 12, "0012_troubleshooting_projects.sql").SQL); err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct{ query, want string }{{guideSnapshot, guides}, {stepSnapshot, steps}} {
		var got string
		if err := d.QueryRow(item.query).Scan(&got); err != nil || got != item.want {
			t.Fatalf("migration changed content: %v\nwant %s\ngot %s", err, item.want, got)
		}
	}
	var count int64
	for _, query := range []string{
		`SELECT count(*) FROM troubleshooting_guide_projects`,
		`SELECT count(*) FROM troubleshooting_projects`,
		`SELECT count(*) FROM information_schema.columns WHERE table_schema=current_schema() AND table_name IN ('troubleshooting_guides','mcp_v1_troubleshooting_guides') AND column_name IN ('severity','error_code')`,
	} {
		if err := d.QueryRow(query).Scan(&count); err != nil || count != 0 {
			t.Fatalf("unexpected migration rows/columns: %d %v", count, err)
		}
	}
	if err := d.QueryRow(`SELECT count(*) FROM information_schema.table_privileges WHERE table_schema=current_schema() AND table_name='mcp_v1_troubleshooting_guides' AND grantee='PUBLIC' AND privilege_type='SELECT'`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("MCP grant lost: %d %v", count, err)
	}
	if _, err := d.Exec(`SELECT * FROM mcp_v1_troubleshooting_guides`); err != nil {
		t.Fatalf("rebuilt view cannot be read: %v", err)
	}
}
