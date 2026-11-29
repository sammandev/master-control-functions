package api_test

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"webprogfndb/internal/api"
	"webprogfndb/internal/db"
	"webprogfndb/tests/support/testdb"
)

// sqlCapturer records every statement the API sends.
type sqlCapturer struct {
	mu    sync.Mutex
	stmts []string
}

func (s *sqlCapturer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	s.mu.Lock()
	s.stmts = append(s.stmts, data.SQL)
	s.mu.Unlock()
	return ctx
}

func (s *sqlCapturer) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

var bufferBlocks = regexp.MustCompile(`shared (?:hit|read|dirtied|written)=(\d+)`)

func totalBufferBlocks(t *testing.T, planText string) int64 {
	t.Helper()
	var total int64
	for _, m := range bufferBlocks.FindAllStringSubmatch(planText, -1) {
		n, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		total += n
	}
	return total
}

// TestDeviceScopesExplainBudget pins that GET /api/devices does not re-scan
// the Functions and link tables once per Device: EXPLAIN (ANALYZE, BUFFERS)
// of the shipped query touches far fewer buffers than the old correlated
// function_count subquery, which grew with devices × functions × links.
func TestDeviceScopesExplainBudget(t *testing.T) {
	d, err := testdb.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.MigratePostgres(d); err != nil {
		t.Fatal(err)
	}

	const devices = 100
	const functions = 600
	if _, err := d.Exec(`
		INSERT INTO functions (source, interface, name, created_at, updated_at)
		SELECT 'DLL', 'DEV_' || (g % $1), 'FN_' || g, 't', 't'
		FROM generate_series(1, $2) g`, devices, functions); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`
		INSERT INTO parameter_links (function_source, function_name, device_name, name, created_at, updated_at)
		SELECT 'DLL', 'FN_' || g, 'DEV_' || ((g + 7) % $1), 'P_' || g, 't', 't'
		FROM generate_series(1, $2) g`, devices, functions); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`
		INSERT INTO criteria_links (function_source, function_name, device_name, name, created_at, updated_at)
		SELECT 'DLL', 'FN_' || g, 'DEV_' || ((g + 13) % $1), 'C_' || g, 't', 't'
		FROM generate_series(1, $2) g`, devices, functions); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`ANALYZE`); err != nil {
		t.Fatal(err)
	}

	// Serve the API on a pool that captures each statement's text.
	conn, err := d.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var config *pgx.ConnConfig
	err = conn.Raw(func(driverConn any) error {
		config = driverConn.(*stdlib.Conn).Conn().Config()
		return nil
	})
	conn.Close()
	if err != nil {
		t.Fatal(err)
	}
	capturer := &sqlCapturer{}
	config.Tracer = capturer
	traced := stdlib.OpenDB(*config)
	t.Cleanup(func() { traced.Close() })
	app := api.New(traced)

	resp, body := doRequest(t, app, "GET", "/api/devices")
	if resp.StatusCode != 200 {
		t.Fatalf("status = %d: %s", resp.StatusCode, body)
	}
	var items []json.RawMessage
	if err := json.Unmarshal(extractItems(t, body), &items); err != nil {
		t.Fatal(err)
	}
	if len(items) != devices {
		t.Fatalf("got %d devices, want %d", len(items), devices)
	}

	var query string
	for _, stmt := range capturer.stmts {
		if strings.Contains(stmt, "ListDeviceScopes") {
			query = stmt
			break
		}
	}
	if query == "" {
		t.Fatalf("ListDeviceScopes not among captured statements: %v", capturer.stmts)
	}

	rows, err := d.Query("EXPLAIN (ANALYZE, BUFFERS) " + query)
	if err != nil {
		t.Fatal(err)
	}
	var plan strings.Builder
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		plan.WriteString(line + "\n")
	}
	rows.Close()

	blocks := totalBufferBlocks(t, plan.String())
	// The correlated plan probes the link indexes once per device ×
	// function (100 × 600 × 2 probes ≈ >100k blocks); the once-each plan
	// stays under 5k.
	if blocks > 5000 {
		t.Errorf("ListDeviceScopes touched %d shared blocks, want under 5000 (correlated rescan)\n%s", blocks, plan.String())
	} else {
		t.Logf("ListDeviceScopes touched %d shared blocks", blocks)
	}
}
