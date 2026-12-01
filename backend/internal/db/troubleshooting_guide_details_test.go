package db

import (
	"strings"
	"testing"
)

func TestTroubleshootingGuideDetailsMigrationPreservesContent(t *testing.T) {
	migrations, err := loadMigrationsFrom("postgres_migrations")
	if err != nil {
		t.Fatal(err)
	}
	d := openIsolatedPostgres(t)
	for _, migration := range migrations {
		if migration.Version >= 13 {
			break
		}
		if _, err := d.Exec(migration.SQL); err != nil {
			t.Fatalf("migration %d: %v", migration.Version, err)
		}
	}
	if _, err := d.Exec(`INSERT INTO troubleshooting_projects(key,label,description,sort_order) VALUES('fixture','Fixture','Remove me',1);
		INSERT INTO troubleshooting_guide_projects(guide_id,project_key) SELECT id,'fixture' FROM troubleshooting_guides;
		GRANT SELECT ON mcp_v1_troubleshooting_guides TO PUBLIC`); err != nil {
		t.Fatal(err)
	}
	const snapshot = `SELECT jsonb_build_object(
		'guides',(SELECT jsonb_agg(to_jsonb(g)-'test_log_indication'-'notes' ORDER BY id) FROM troubleshooting_guides g),
		'steps',(SELECT jsonb_agg(to_jsonb(s) ORDER BY id) FROM troubleshooting_steps s),
		'categories',(SELECT jsonb_agg(to_jsonb(c)-'description' ORDER BY key) FROM troubleshooting_categories c),
		'projects',(SELECT jsonb_agg(to_jsonb(p)-'description' ORDER BY key) FROM troubleshooting_projects p),
		'assignments',(SELECT jsonb_agg(to_jsonb(a) ORDER BY guide_id,project_key) FROM troubleshooting_guide_projects a))::text`
	var before, after string
	if err := d.QueryRow(snapshot).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(findMigration(t, migrations, 13, "0013_troubleshooting_guide_details.sql").SQL); err != nil {
		t.Fatal(err)
	}
	if err := d.QueryRow(snapshot).Scan(&after); err != nil || before != after {
		t.Fatalf("migration changed existing content: %v\nbefore %s\nafter %s", err, before, after)
	}
	var count int
	for _, query := range []string{
		`SELECT count(*) FROM information_schema.columns WHERE table_schema=current_schema() AND table_name IN ('troubleshooting_categories','troubleshooting_projects') AND column_name='description'`,
		`SELECT count(*) FROM troubleshooting_guides WHERE test_log_indication<>'' OR notes<>''`,
	} {
		if err := d.QueryRow(query).Scan(&count); err != nil || count != 0 {
			t.Fatalf("unexpected migration state: %d %v", count, err)
		}
	}
	if err := d.QueryRow(`SELECT count(*) FROM information_schema.table_privileges WHERE table_schema=current_schema() AND table_name='mcp_v1_troubleshooting_guides' AND grantee='PUBLIC' AND privilege_type='SELECT'`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("MCP reader grant lost: %d %v", count, err)
	}
	if _, err := d.Exec(`SELECT test_log_indication,notes FROM mcp_v1_troubleshooting_guides`); err != nil {
		t.Fatalf("MCP view cannot be read: %v", err)
	}
}

func TestTroubleshootingTestLogSplitMigrationKeepsLogAsNormal(t *testing.T) {
	migrations, err := loadMigrationsFrom("postgres_migrations")
	if err != nil {
		t.Fatal(err)
	}
	d := openIsolatedPostgres(t)
	for _, migration := range migrations {
		if migration.Version >= 14 {
			break
		}
		if _, err := d.Exec(migration.SQL); err != nil {
			t.Fatalf("migration %d: %v", migration.Version, err)
		}
	}
	if _, err := d.Exec(`UPDATE troubleshooting_guides SET test_log_indication=E'  RX timeout\n\tretry' WHERE id=(SELECT min(id) FROM troubleshooting_guides);
		GRANT SELECT ON mcp_v1_troubleshooting_guides TO PUBLIC`); err != nil {
		t.Fatal(err)
	}
	const snapshot = `SELECT jsonb_agg(to_jsonb(g)-'test_log_indication'-'test_log_normal'-'test_log_debug' ORDER BY id)::text FROM troubleshooting_guides g`
	var before, after string
	if err := d.QueryRow(snapshot).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(findMigration(t, migrations, 14, "0014_troubleshooting_test_log_split.sql").SQL); err != nil {
		t.Fatal(err)
	}
	if err := d.QueryRow(snapshot).Scan(&after); err != nil || before != after {
		t.Fatalf("migration changed other guide content: %v\nbefore %s\nafter %s", err, before, after)
	}
	var normal, debug string
	if err := d.QueryRow(`SELECT test_log_normal,test_log_debug FROM mcp_v1_troubleshooting_guides WHERE id=(SELECT min(id) FROM troubleshooting_guides)`).Scan(&normal, &debug); err != nil {
		t.Fatal(err)
	}
	if normal != "  RX timeout\n\tretry" || debug != "" {
		t.Fatalf("test log not moved to normal log: %q %q", normal, debug)
	}
	var count int
	if err := d.QueryRow(`SELECT count(*) FROM information_schema.columns WHERE table_schema=current_schema() AND table_name IN ('troubleshooting_guides','mcp_v1_troubleshooting_guides') AND column_name='test_log_indication'`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("legacy test log column remains: %d %v", count, err)
	}
	if err := d.QueryRow(`SELECT count(*) FROM information_schema.table_privileges WHERE table_schema=current_schema() AND table_name='mcp_v1_troubleshooting_guides' AND grantee='PUBLIC' AND privilege_type='SELECT'`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("MCP reader grant lost: %d %v", count, err)
	}
}

func TestTroubleshootingDescriptionMigrationDefinition(t *testing.T) {
	migrations, err := loadMigrationsFrom("postgres_migrations")
	if err != nil {
		t.Fatal(err)
	}
	migration := findMigration(t, migrations, 16, "0016_troubleshooting_guide_description.sql")
	for _, snippet := range []string{
		"ADD COLUMN description TEXT NOT NULL DEFAULT ''",
		"g.description",
		"mcp_v1_troubleshooting_guides",
	} {
		if !strings.Contains(migration.SQL, snippet) {
			t.Errorf("0016_troubleshooting_guide_description.sql missing %q", snippet)
		}
	}
}

func TestTroubleshootingDescriptionMigrationApplies(t *testing.T) {
	migrations, err := loadMigrationsFrom("postgres_migrations")
	if err != nil {
		t.Fatal(err)
	}
	d := openIsolatedPostgres(t)
	for _, migration := range migrations {
		if migration.Version > 16 {
			break
		}
		if _, err := d.Exec(migration.SQL); err != nil {
			t.Fatalf("migration %d: %v", migration.Version, err)
		}
	}
	if _, err := d.Exec(`UPDATE troubleshooting_guides SET description='Operator summary' WHERE id=(SELECT min(id) FROM troubleshooting_guides)`); err != nil {
		t.Fatal(err)
	}
	var description string
	if err := d.QueryRow(`SELECT description FROM mcp_v1_troubleshooting_guides WHERE id=(SELECT min(id) FROM troubleshooting_guides)`).Scan(&description); err != nil {
		t.Fatal(err)
	}
	if description != "Operator summary" {
		t.Fatalf("description = %q", description)
	}
}
