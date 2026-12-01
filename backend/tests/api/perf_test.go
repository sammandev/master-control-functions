package api_test

import (
	"testing"
	"time"
)

// TestFullDatasetListLatency pins the performance sanity requirement of
// ticket 09: with the full real workbook imported, every list page
// endpoint answers locally in well under a second, and the function
// detail payload set (function + its parameters, criteria and examples) —
// the hotspots where N+1 patterns would show — stays within the bound.
func TestFullDatasetListLatency(t *testing.T) {
	if testing.Short() {
		t.Skip("timing test")
	}
	app := newImportTestApp(t)
	importFixture(t, app)

	cases := []struct {
		name   string
		target string
	}{
		{"functions list", "/api/functions?page=1&page_size=20"},
		{"functions filtered", "/api/functions?source=DLL&interface=WIFI_TEST&page=1&page_size=20"},
		{"function facets", "/api/functions/facets"},
		{"function detail", "/api/functions/1"},
		{"function parameters", "/api/functions/1/parameters"},
		{"function criteria", "/api/functions/1/criteria"},
		{"function examples", "/api/functions/1/examples?page_size=50"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			start := time.Now()
			resp, body := doRequest(t, app, "GET", tc.target)
			elapsed := time.Since(start)
			if resp.StatusCode != 200 {
				t.Fatalf("%s: %d (body: %.200s)", tc.name, resp.StatusCode, body)
			}
			if elapsed > time.Second {
				t.Errorf("%s took %v (> 1s)", tc.name, elapsed)
			}
			t.Logf("%s: %v", tc.name, elapsed)
		})
	}
}
