package api_test

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/gofiber/fiber/v3"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

// Paging parity: the SQL ordering behind list pages must produce exactly
// the sequence the Go-side comparators produced, page by page. The expected
// order is computed here in Go from the same comparators and compared
// against the response item ids.

func digitRun(s string) string {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return s[:i]
}

// naturalLess approximates the pages' former numeric, case-insensitive
// localeCompare, including punctuation collation for fixtures such as
// "PIN_A" before "PIN-A".

var (
	naturalCollator   = collate.New(language.English, collate.IgnoreCase)
	naturalCollatorMu sync.Mutex
)

func naturalTextCompare(a, b string) int {
	naturalCollatorMu.Lock()
	defer naturalCollatorMu.Unlock()
	return naturalCollator.CompareString(a, b)
}

func nonDigitRun(s string) string {
	i := 0
	for i < len(s) && !(s[i] >= '0' && s[i] <= '9') {
		i++
	}
	return s[:i]
}

func naturalLess(a, b string) int {
	for a != "" && b != "" {
		da, db := digitRun(a), digitRun(b)
		if da != "" && db != "" {
			na, nb := strings.TrimLeft(da, "0"), strings.TrimLeft(db, "0")
			if c := cmp.Or(cmp.Compare(len(na), len(nb)), strings.Compare(na, nb)); c != 0 {
				return c
			}
			a, b = a[len(da):], b[len(db):]
			continue
		}
		sa, sb := nonDigitRun(a), nonDigitRun(b)
		if c := naturalTextCompare(sa, sb); c != 0 {
			return c
		}
		a, b = a[len(sa):], b[len(sb):]
	}
	return cmp.Compare(len(a), len(b))
}

type fnRow struct {
	id        int64
	source    string
	iface     string
	name      string
	updatedAt string
}

func functionLess(col string, a, b fnRow) int {
	var ka, kb string
	switch col {
	case "name":
		ka, kb = a.name, b.name
	case "interface":
		ka, kb = a.iface, b.iface
	case "source":
		ka, kb = a.source, b.source
	case "updated_at":
		ka, kb = a.updatedAt, b.updatedAt
	default:
		return 0
	}
	if c := strings.Compare(ka, kb); c != 0 {
		return c
	}
	return strings.Compare(a.source+a.iface+a.name, b.source+b.iface+b.name)
}

func functionPage(t *testing.T, app *fiber.App, target string) (ids []int64, total, page, pageSize int64) {
	t.Helper()
	resp, body := doRequest(t, app, "GET", target)
	var got struct {
		Items    []map[string]any `json:"items"`
		Total    int64            `json:"total"`
		Page     int64            `json:"page"`
		PageSize int64            `json:"page_size"`
	}
	if resp.StatusCode != 200 || json.Unmarshal([]byte(body), &got) != nil {
		t.Fatalf("%s: %d %s", target, resp.StatusCode, body)
	}
	for _, item := range got.Items {
		ids = append(ids, int64(item["id"].(float64)))
	}
	return ids, got.Total, got.Page, got.PageSize
}

func TestFunctionSortPagingParity(t *testing.T) {
	app, d, _ := newTracedApp(t)
	// Equal sort-key groups exercise the natural-key tiebreak; mixed case
	// and digit runs exercise the bytewise collation; concatenated natural
	// keys that compare equal take the stable ID order.
	seeds := []struct{ source, iface, name, updated string }{
		{"DLL", "RS232", "a", "2026-01-02"},
		{"DLL", "RS232", "B2", "2026-01-02"},
		{"DLL", "RS232", "B10", "2026-01-02"},
		{"DLL", "RS232", "Z", "2026-01-01"},
		{"DLL", "TELNET", "Twin", "2026-01-02"},
		{"BUILT-IN", "RS232", "Twin", "2026-01-03"},
		{"DLL", "RS232", "Twin", "2026-01-03"},
		{"DLLX", "", "Twin", "2026-01-03"},
		{"DLL", "X", "Twin", "2026-01-03"},
		{"BUILT-IN", "DMM", "volt", "2026-01-02"},
		{"DLL", "DMM", "volt", "2026-01-02"},
	}
	rows := make([]fnRow, 0, len(seeds))
	for _, s := range seeds {
		var id int64
		if err := d.QueryRow(
			`INSERT INTO functions (source, interface, name, created_at, updated_at)
			 VALUES ($1, $2, $3, '', $4) RETURNING id`,
			s.source, s.iface, s.name, s.updated).Scan(&id); err != nil {
			t.Fatal(err)
		}
		rows = append(rows, fnRow{id, s.source, s.iface, s.name, s.updated})
	}

	for _, col := range []string{"name", "interface", "source", "updated_at", "bogus", ""} {
		for _, order := range []string{"asc", "desc"} {
			want := slices.Clone(rows)
			if col != "bogus" && col != "" {
				slices.SortStableFunc(want, func(a, b fnRow) int {
					c := functionLess(col, a, b)
					if order == "desc" {
						return -c
					}
					return c
				})
			} else {
				slices.SortStableFunc(want, func(a, b fnRow) int {
					return cmp.Compare(a.id, b.id)
				})
			}
			sort := ""
			if col != "" {
				sort = "&sort=" + col
			}
			for p := int64(1); p <= 4; p++ {
				target := fmt.Sprintf("/api/functions?order=%s&page_size=3&page=%d%s", order, p, sort)
				ids, total, _, _ := functionPage(t, app, target)
				start := min((p-1)*3, int64(len(want)))
				end := min(start+3, int64(len(want)))
				var wantIDs []int64
				for _, r := range want[start:end] {
					wantIDs = append(wantIDs, r.id)
				}
				if total != int64(len(want)) || !slices.Equal(ids, wantIDs) {
					t.Errorf("%s: ids %v, want %v", target, ids, wantIDs)
				}
			}
		}
	}

	// function_id lands on the page holding the row under every sort.
	for _, col := range []string{"name", "interface", "updated_at", "bogus", ""} {
		target := rows[9]
		want := slices.Clone(rows)
		if col != "bogus" && col != "" {
			slices.SortStableFunc(want, func(a, b fnRow) int { return functionLess(col, a, b) })
		} else {
			slices.SortStableFunc(want, func(a, b fnRow) int { return cmp.Compare(a.id, b.id) })
		}
		index := slices.IndexFunc(want, func(r fnRow) bool { return r.id == target.id })
		sort := ""
		if col != "" {
			sort = "&sort=" + col
		}
		ids, _, page, _ := functionPage(t, app,
			fmt.Sprintf("/api/functions?page_size=3&function_id=%d%s", target.id, sort))
		if page != int64(index)/3+1 || !slices.Contains(ids, target.id) {
			t.Errorf("sort=%s function_id=%d: page %d ids %v", col, target.id, page, ids)
		}
	}
}

type seqRow struct {
	id        int64
	name      string
	desc      string
	steps     int64
	updatedAt string
}

func sequenceLess(col string, a, b seqRow) int {
	switch col {
	case "name":
		return naturalLess(a.name, b.name)
	case "description":
		return naturalLess(a.desc, b.desc)
	case "steps":
		return cmp.Compare(a.steps, b.steps)
	case "updated_at":
		return strings.Compare(a.updatedAt, b.updatedAt)
	}
	return 0
}

func TestSequenceSortPagingParity(t *testing.T) {
	app, d, _ := newTracedApp(t)
	if _, err := d.Exec(`
		INSERT INTO functions (source, interface, name, created_at, updated_at)
		VALUES ('DLL', 'GPIB', 'FN_B', '', '')`); err != nil {
		t.Fatal(err)
	}

	seeds := []struct {
		name    string
		desc    string
		steps   int
		updated string
	}{
		{"Run 10", "b2", 2, "2026-01-03"},
		{"Run 2", "b10", 1, "2026-01-02"},
		{"run 01", "a", 3, "2026-01-02"},
		{"RUN 1", "Z", 3, "2026-01-01"},
		{"alpha", "b2", 0, "2026-01-02"},
		{"Bravo", "", 1, "2026-01-03"},
		{"charlie", "x1y2", 0, "2026-01-01"},
	}
	rows := make([]seqRow, 0, len(seeds))
	for _, s := range seeds {
		var id int64
		if err := d.QueryRow(
			`INSERT INTO sequences (name, description, created_at, updated_at)
			 VALUES ($1, $2, '', $3) RETURNING id`, s.name, s.desc, s.updated).Scan(&id); err != nil {
			t.Fatal(err)
		}
		for p := 1; p <= s.steps; p++ {
			if _, err := d.Exec(
				`INSERT INTO sequence_steps (sequence_id, position, function_source, function_interface, function_name)
				 VALUES ($1, $2, 'DLL', 'GPIB', 'FN_B')`, id, p); err != nil {
				t.Fatal(err)
			}
		}
		rows = append(rows, seqRow{id: id, name: s.name, desc: s.desc, steps: int64(s.steps), updatedAt: s.updated})
	}

	// The unsorted and unknown-sort order, and the tiebreak under custom
	// sorts, is the DB's (name, id) collation order — read it from Postgres.
	var base []seqRow
	{
		r, err := d.Query(`SELECT id FROM sequences ORDER BY name, id`)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		for r.Next() {
			var id int64
			if err := r.Scan(&id); err != nil {
				t.Fatal(err)
			}
			base = append(base, rows[slices.IndexFunc(rows, func(s seqRow) bool { return s.id == id })])
		}
		if err := r.Err(); err != nil {
			t.Fatal(err)
		}
	}

	for _, col := range []string{"name", "description", "steps", "updated_at", "bogus", ""} {
		for _, order := range []string{"asc", "desc"} {
			want := slices.Clone(base)
			if col != "bogus" && col != "" {
				slices.SortStableFunc(want, func(a, b seqRow) int {
					c := sequenceLess(col, a, b)
					if order == "desc" {
						return -c
					}
					return c
				})
			}
			sort := ""
			if col != "" {
				sort = "&sort=" + col
			}
			for p := int64(1); p <= 3; p++ {
				target := fmt.Sprintf("/api/sequences?order=%s&page_size=3&page=%d%s", order, p, sort)
				resp, body := doRequest(t, app, "GET", target)
				var got struct {
					Items []struct {
						ID int64 `json:"id"`
					} `json:"items"`
					Total int64 `json:"total"`
				}
				if resp.StatusCode != 200 || json.Unmarshal([]byte(body), &got) != nil {
					t.Fatalf("%s: %d %s", target, resp.StatusCode, body)
				}
				var ids []int64
				for _, item := range got.Items {
					ids = append(ids, item.ID)
				}
				start := min((p-1)*3, int64(len(want)))
				end := min(start+3, int64(len(want)))
				var wantIDs []int64
				for _, r := range want[start:end] {
					wantIDs = append(wantIDs, r.id)
				}
				if got.Total != int64(len(want)) || !slices.Equal(ids, wantIDs) {
					t.Errorf("%s: ids %v, want %v", target, ids, wantIDs)
				}
			}
		}
	}
}
