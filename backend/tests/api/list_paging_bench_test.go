package api_test

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// Latency comparison for the SQL-paged list sorts. Opt-in only: it seeds
// thousands of rows per catalog size, so it stays out of normal suite runs.
// Run with TEST_DATABASE_URL and LIST_PAGING_BENCH=1 set plus
// `-run TestListPagingBench -v`; it prints median/p95 milliseconds per
// target and catalog size for the same code on main and on the branch.

func listPagingBenchTarget(targets []string, repeats int, functions int) func(*testing.T) {
	return func(t *testing.T) {
		app, d, _ := newTracedApp(t)
		for i := 1; i <= functions; i++ {
			if _, err := d.Exec(
				`INSERT INTO functions (source, interface, name, created_at, updated_at)
				 VALUES ($1, $2, $3, '', $4)`,
				fmt.Sprintf("SRC%02d", i%9), fmt.Sprintf("IF%04d", i),
				fmt.Sprintf("FN%05d", i), fmt.Sprintf("2026-01-%02d", i%28+1)); err != nil {
				t.Fatal(err)
			}
		}
		sequences := functions / 4
		for i := 1; i <= sequences; i++ {
			var id int64
			if err := d.QueryRow(
				`INSERT INTO sequences (name, description, created_at, updated_at)
				 VALUES ($1, $2, '', $3) RETURNING id`,
				fmt.Sprintf("SQ%05d", i), fmt.Sprintf("desc %d", i%37),
				fmt.Sprintf("2026-01-%02d", i%28+1)).Scan(&id); err != nil {
				t.Fatal(err)
			}
			for p := 1; p <= i%4; p++ {
				if _, err := d.Exec(
					`INSERT INTO sequence_steps (sequence_id, position, function_source, function_interface, function_name)
					 VALUES ($1, $2, 'SRC00', 'IF0001', 'FN00001')`, id, p); err != nil {
					t.Fatal(err)
				}
			}
		}
		mid := fmt.Sprintf("%d", functions/2)
		for _, target := range targets {
			if strings.Contains(target, "%s") {
				target = fmt.Sprintf(target, mid)
			}
			// Warm cache.
			doRequest(t, app, "GET", target)
			ts := make([]int64, 0, repeats)
			for k := 0; k < repeats; k++ {
				start := time.Now()
				resp, _ := doRequest(t, app, "GET", target)
				ts = append(ts, time.Since(start).Microseconds())
				if resp.StatusCode != 200 {
					t.Fatalf("%s: %d", target, resp.StatusCode)
				}
			}
			slices.Sort(ts)
			median := ts[len(ts)/2]
			p95 := ts[len(ts)*95/100]
			t.Logf("BENCH functions=%d target=%s median=%.3fms p95=%.3fms",
				functions, target, float64(median)/1000, float64(p95)/1000)
		}
	}
}

func TestListPagingBench(t *testing.T) {
	if os.Getenv("LIST_PAGING_BENCH") != "1" {
		t.Skip("latency comparison: set LIST_PAGING_BENCH=1 to run")
	}
	targets := []string{
		"/api/functions?sort=interface&page_size=20",
		"/api/functions?sort=updated_at&order=desc&page_size=20",
		"/api/functions?sort=name&page_size=20",
		"/api/functions?function_id=%s&page_size=20",
		"/api/sequences?sort=name&page_size=20",
		"/api/sequences?sort=steps&order=desc&page_size=20",
		"/api/sequences?sort=updated_at&page_size=20",
	}
	for _, n := range []int{200, 1000, 5000} {
		t.Run(fmt.Sprintf("functions=%d", n), listPagingBenchTarget(targets, 60, n))
	}
}
