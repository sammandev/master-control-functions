package api_test

import (
	"fmt"
	"testing"
)

// TestListPagingQueryBudget: every /api/functions and /api/sequences page —
// all sorts, plus the function_id locator — must read only the rows it
// returns, not the whole filtered set. A row-affected budget on the traced
// connection fails on the Go-side sort, which listed every filtered row.
func TestListPagingQueryBudget(t *testing.T) {
	app, d, counter := newTracedApp(t)

	const functions = 60
	for i := 0; i < functions; i++ {
		if _, err := d.Exec(fmt.Sprintf(`
			INSERT INTO functions (source, interface, name, created_at, updated_at)
			VALUES ('DLL', 'IF%02d', 'FN%03d', '', '2026-01-%02d')`,
			i%10, i, i%28+1)); err != nil {
			t.Fatal(err)
		}
	}
	const sequences = 40
	for i := 0; i < sequences; i++ {
		if _, err := d.Exec(fmt.Sprintf(`
			INSERT INTO sequences (name, description, created_at, updated_at)
			VALUES ('Seq %02d', 'd', '', '')`, i)); err != nil {
			t.Fatal(err)
		}
		if _, err := d.Exec(fmt.Sprintf(`
			INSERT INTO sequence_steps (sequence_id, position, function_source, function_interface, function_name)
			VALUES (%d, 1, 'DLL', 'IF00', 'FN000')`, i%3+1)); err != nil {
			t.Fatal(err)
		}
	}

	for _, tc := range []struct {
		target  string
		maxRows int64
	}{
		// count (1 row) + one page of rows.
		{"/api/functions?sort=interface&page_size=5", 6},
		{"/api/functions?sort=source&order=desc&page_size=5", 6},
		{"/api/functions?sort=updated_at&order=desc&page_size=5", 6},
		{"/api/functions?sort=bogus&page_size=5", 6},
		{"/api/functions?page_size=5", 6},
		// count + position lookup (1 row) + one page of rows.
		{"/api/functions?function_id=30&page_size=5", 7},
		{"/api/functions?sort=interface&function_id=30&page_size=5", 7},
		{"/api/sequences?page_size=5", 6},
		{"/api/sequences?sort=bogus&page_size=5", 6},
		// Custom sequence sorts keep the Go comparator (the SQL natural
		// sort measured slower), so they still read the whole match set.
		{"/api/sequences?sort=name&page_size=5", 41},
		{"/api/sequences?sort=description&order=desc&page_size=5", 41},
		{"/api/sequences?sort=steps&order=desc&page_size=5", 41},
		{"/api/sequences?sort=updated_at&page_size=5", 41},
	} {
		before := counter.rows.Load()
		resp, body := doRequest(t, app, "GET", tc.target)
		if resp.StatusCode != 200 {
			t.Fatalf("%s: status %d (body: %s)", tc.target, resp.StatusCode, body)
		}
		if rows := counter.rows.Load() - before; rows > tc.maxRows {
			t.Errorf("%s: read %d rows, budget %d", tc.target, rows, tc.maxRows)
		}
	}
}
