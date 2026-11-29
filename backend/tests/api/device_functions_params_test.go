package api_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"github.com/gofiber/fiber/v3"
)

// Server-side search/filter/sort/paging on GET /api/devices/:device/functions
// must produce exactly the sequence the client-side pipeline produced:
// fetch every in-scope row in the API's default order, filter, stable-sort
// the natural compare, then slice. The expected pages are computed here in
// Go the same way.

type deviceFnItem struct {
	ID             int64   `json:"id"`
	Name           string  `json:"name"`
	Source         string  `json:"source"`
	Interface      string  `json:"interface"`
	Category       *string `json:"category"`
	Description    *string `json:"description"`
	ExecutionRole  *string `json:"execution_role"`
	ExecutionPhase *string `json:"execution_phase"`
}

type deviceFnPage struct {
	Items    []deviceFnItem `json:"items"`
	Total    int64          `json:"total"`
	Page     int64          `json:"page"`
	PageSize int64          `json:"page_size"`
	Selected *deviceFnItem  `json:"selected"`
}

func getDeviceFnPage(t *testing.T, app *fiber.App, target string) deviceFnPage {
	t.Helper()
	resp, body := doRequest(t, app, "GET", target)
	if resp.StatusCode != 200 {
		t.Fatalf("GET %s: status = %d (body: %s)", target, resp.StatusCode, body)
	}
	var got deviceFnPage
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("GET %s: decode: %v (body: %s)", target, err, body)
	}
	return got
}

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func seedDeviceFns(t *testing.T, app *fiber.App, rows []struct {
	iface, name, source, category, role, phase, desc string
},
) map[string]int64 {
	t.Helper()
	ids := map[string]int64{}
	for _, r := range rows {
		body := fmt.Sprintf(`{"source":%q,"interface":%q,"name":%q,"category":%q,"execution_role":%q,"execution_phase":%q,"description":%q}`,
			r.source, r.iface, r.name, r.category, r.role, r.phase, r.desc)
		resp, respBody := postJSON(t, app, "/api/functions", body)
		var created struct {
			ID int64 `json:"id"`
		}
		if resp.StatusCode != 201 || json.Unmarshal([]byte(respBody), &created) != nil {
			t.Fatalf("seed %s: %d %s", r.name, resp.StatusCode, respBody)
		}
		ids[r.name] = created.ID
	}
	return ids
}

// scopeOf emulates the old client: in-scope rows of the scope, in the
// endpoint's default order, fetched with a big page.
func scopeOf(t *testing.T, app *fiber.App, device string) []deviceFnItem {
	t.Helper()
	return getDeviceFnPage(t, app, "/api/devices/"+device+"/functions?page_size=100").Items
}

func clientSlice(rows []deviceFnItem, key func(deviceFnItem) string, dir string, page, size int) []deviceFnItem {
	less := naturalLess
	if dir == "desc" {
		slices.SortStableFunc(rows, func(a, b deviceFnItem) int { return less(key(b), key(a)) })
	} else {
		slices.SortStableFunc(rows, func(a, b deviceFnItem) int { return less(key(a), key(b)) })
	}
	start := (page - 1) * size
	if start >= len(rows) {
		return nil
	}
	return rows[start:min(start+size, len(rows))]
}

func names(rows []deviceFnItem) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Name
	}
	return out
}

func TestDeviceFunctionsSortParity(t *testing.T) {
	app, _ := newDictionaryTestApp(t)
	seedDeviceFns(t, app, []struct {
		iface, name, source, category, role, phase, desc string
	}{
		{"WIFI_TEST", "PWR_FN10", "DLL", "radio", "on", "wakeup", "alpha"},
		{"WIFI_TEST", "PWR_FN9", "DLL", "radio", "on", "wakeup", "beta"},
		{"WIFI_TEST", "PWR_FN2", "BUILT-IN", "link", "off", "sleep", "gamma"},
		{"WIFI_TEST", "aux_fn", "BUILT-IN", "", "", "", "delta"},
		// Punctuation sorts by collation order, not byte order: the client's
		// localeCompare puts "PIN_A" before "PIN-A".
		{"WIFI_TEST", "PIN-A", "DLL", "radio", "on", "wakeup", "pin a"},
		{"WIFI_TEST", "PIN_A", "DLL", "radio", "on", "wakeup", "pin b"},
		{"OTHER_DEV", "unrelated", "DLL", "radio", "on", "wakeup", "noise"},
	})

	rows := scopeOf(t, app, "WIFI_TEST")
	if len(rows) != 6 {
		t.Fatalf("scope rows = %v, want 6", names(rows))
	}

	cases := []struct {
		sort, order string
		key         func(deviceFnItem) string
	}{
		{"name", "asc", func(r deviceFnItem) string { return r.Name }},
		{"name", "desc", func(r deviceFnItem) string { return r.Name }},
		{"source", "asc", func(r deviceFnItem) string { return r.Source }},
		{"source", "desc", func(r deviceFnItem) string { return r.Source }},
		{"interface", "asc", func(r deviceFnItem) string { return r.Interface }},
		{"category", "asc", func(r deviceFnItem) string { return derefStr(r.Category) }},
		{"category", "desc", func(r deviceFnItem) string { return derefStr(r.Category) }},
	}
	for _, tc := range cases {
		want := names(clientSlice(slices.Clone(rows), tc.key, tc.order, 2, 2))
		got := getDeviceFnPage(t, app,
			fmt.Sprintf("/api/devices/WIFI_TEST/functions?sort=%s&order=%s&page=2&page_size=2", tc.sort, tc.order))
		if got.Total != 6 || !slices.Equal(names(got.Items), want) {
			t.Errorf("sort=%s %s page 2: got %v (total %d), want %v", tc.sort, tc.order, names(got.Items), got.Total, want)
		}
	}

	// Natural order must win over byte order for both directions.
	got := getDeviceFnPage(t, app, "/api/devices/WIFI_TEST/functions?sort=name&order=asc&page_size=100")
	wantNames := []string{"aux_fn", "PIN_A", "PIN-A", "PWR_FN2", "PWR_FN9", "PWR_FN10"}
	if !slices.Equal(names(got.Items), wantNames) {
		t.Errorf("natural name order: got %v, want %v", names(got.Items), wantNames)
	}
	got = getDeviceFnPage(t, app, "/api/devices/WIFI_TEST/functions?sort=updated_at&order=desc&page_size=100")
	if got.Total != 6 {
		t.Errorf("sort=updated_at: total %d, want 6", got.Total)
	}
	// Unknown sort keys fall back to the default order.
	def := getDeviceFnPage(t, app, "/api/devices/WIFI_TEST/functions?sort=bogus&page_size=100")
	if !slices.Equal(names(def.Items), names(rows)) {
		t.Errorf("unknown sort: got %v, want default %v", names(def.Items), names(rows))
	}
}

func TestDeviceFunctionsSearchAndFilters(t *testing.T) {
	app, _ := newDictionaryTestApp(t)
	seedDeviceFns(t, app, []struct {
		iface, name, source, category, role, phase, desc string
	}{
		{"WIFI_TEST", "TX_POWER", "DLL", "radio", "on", "wakeup", "boosts signal"},
		{"WIFI_TEST", "RX_GAIN", "BUILT-IN", "audio", "off", "sleep", "reads antenna"},
		{"WIFI_TEST", "CAL_TONE", "DLL", "radio", "on", "wakeup", "silent"},
		// Padded stored values filter verbatim, as the old client did.
		{"WIFI_TEST", "PAD_FN", "DLL", " radio ", "off", "sleep", "pad"},
	})
	// A linked row from another interface joins the scope and must obey the
	// same filters as interface rows.
	resp, body := postJSON(t, app, "/api/parameter-definitions", `{"name":"GLOBAL_P2","type":"string","cardinality":"SINGLE"}`)
	if resp.StatusCode != 201 {
		t.Fatalf("seed param def: %s", body)
	}
	resp, body = postJSON(t, app, "/api/functions", `{"source":"BUILT-IN","interface":"OSP","name":"LINKED_FN","category":"radio","execution_role":"on","execution_phase":"wakeup","description":"linked"}`)
	var linked struct {
		ID int64 `json:"id"`
	}
	if resp.StatusCode != 201 || json.Unmarshal([]byte(body), &linked) != nil {
		t.Fatalf("seed linked: %d %s", resp.StatusCode, body)
	}
	resp, body = postJSON(t, app, fmt.Sprintf("/api/functions/%d/parameter-links", linked.ID), `{"name":"GLOBAL_P2","device_name":"WIFI_TEST","position":1}`)
	if resp.StatusCode != 201 {
		t.Fatalf("seed link: %s", body)
	}

	cases := []struct {
		query string
		want  []string
	}{
		{"search=power", []string{"TX_POWER"}},
		{"search=SIGNAL", []string{"TX_POWER"}}, // description, case-insensitive
		{"search=antenna", []string{"RX_GAIN"}},
		{"search=radio", []string{}}, // narrow search skips category
		{"search_all=radio", []string{"CAL_TONE", "LINKED_FN", "PAD_FN", "TX_POWER"}},
		{"search_all=built-in", []string{"LINKED_FN", "RX_GAIN"}}, // source/interface text
		{"category=radio", []string{"CAL_TONE", "LINKED_FN", "TX_POWER"}},
		{"category=+radio+", []string{"PAD_FN"}},
		{"source=BUILT-IN", []string{"LINKED_FN", "RX_GAIN"}},
		{"execution_role=off", []string{"PAD_FN", "RX_GAIN"}},
		{"execution_phase=sleep", []string{"PAD_FN", "RX_GAIN"}},
		{"interface=WIFI_TEST", []string{"CAL_TONE", "PAD_FN", "RX_GAIN", "TX_POWER"}},
		{"category=radio&source=DLL", []string{"CAL_TONE", "TX_POWER"}},
		{"search=rx&search_all=audio", []string{"RX_GAIN"}},
	}
	for _, tc := range cases {
		got := getDeviceFnPage(t, app, "/api/devices/WIFI_TEST/functions?page_size=100&"+tc.query)
		if !slices.Equal(names(got.Items), tc.want) {
			t.Errorf("?%s: got %v, want %v", tc.query, names(got.Items), tc.want)
		}
		if got.Total != int64(len(tc.want)) {
			t.Errorf("?%s: total %d, want %d", tc.query, got.Total, len(tc.want))
		}
	}
}

func TestDeviceFunctionsLocateAndSelected(t *testing.T) {
	app, _ := newDictionaryTestApp(t)
	ids := seedDeviceFns(t, app, []struct {
		iface, name, source, category, role, phase, desc string
	}{
		{"WIFI_TEST", "A_FN", "DLL", "radio", "on", "wakeup", "a"},
		{"WIFI_TEST", "B_FN", "DLL", "radio", "on", "wakeup", "b"},
		{"WIFI_TEST", "C_FN", "BUILT-IN", "audio", "off", "sleep", "c"},
		{"WIFI_TEST", "D_FN", "DLL", "radio", "on", "wakeup", "d"},
		{"OSP", "OUTSIDE", "DLL", "radio", "on", "wakeup", "x"},
	})
	d := ids["D_FN"]

	// function_id locates the page holding the row and answers that page.
	got := getDeviceFnPage(t, app, fmt.Sprintf("/api/devices/WIFI_TEST/functions?page_size=2&function_id=%d", d))
	if got.Page != 2 || !slices.ContainsFunc(got.Items, func(r deviceFnItem) bool { return r.ID == d }) {
		t.Fatalf("locate D_FN: page %d items %v", got.Page, names(got.Items))
	}
	// With a filter that drops D_FN the locator has no effect.
	got = getDeviceFnPage(t, app, fmt.Sprintf("/api/devices/WIFI_TEST/functions?page_size=2&category=audio&function_id=%d", d))
	if got.Page != 1 || got.Total != 1 {
		t.Fatalf("locate filtered out: page %d total %d", got.Page, got.Total)
	}
	// selected_id returns the row even though it is off the visible page.
	got = getDeviceFnPage(t, app, fmt.Sprintf("/api/devices/WIFI_TEST/functions?page_size=2&page=1&selected_id=%d", d))
	if got.Selected == nil || got.Selected.ID != d {
		t.Fatalf("selected_id=%d: selected %+v", d, got.Selected)
	}
	if slices.ContainsFunc(got.Items, func(r deviceFnItem) bool { return r.ID == d }) {
		t.Fatal("selected row must not be injected into the page")
	}
	// An out-of-scope or filtered-out selected_id returns nothing.
	got = getDeviceFnPage(t, app, fmt.Sprintf("/api/devices/WIFI_TEST/functions?page_size=2&selected_id=%d", ids["OUTSIDE"]))
	if got.Selected != nil {
		t.Fatalf("out-of-scope selected_id returned %+v", got.Selected)
	}
	got = getDeviceFnPage(t, app, fmt.Sprintf("/api/devices/WIFI_TEST/functions?page_size=2&category=audio&selected_id=%d", d))
	if got.Selected != nil {
		t.Fatalf("filtered-out selected_id returned %+v", got.Selected)
	}
}

func TestDeviceFunctionsCountIsCheap(t *testing.T) {
	app, _, counter := newTracedApp(t)
	seedDeviceFns(t, app, []struct {
		iface, name, source, category, role, phase, desc string
	}{
		{"WIFI_TEST", "A_FN", "DLL", "radio", "on", "wakeup", "a"},
		{"WIFI_TEST", "B_FN", "DLL", "radio", "on", "wakeup", "b"},
		{"WIFI_TEST", "C_FN", "BUILT-IN", "audio", "off", "sleep", "c"},
	})

	before := counter.rows.Load()
	got := getDeviceFnPage(t, app, "/api/devices/WIFI_TEST/functions?page_size=1&category=radio")
	// 1 count row + 1 page row (paged default sort path).
	if rows := counter.rows.Load() - before; rows != 2 {
		t.Fatalf("paged default read %d rows, want 2", rows)
	}
	if got.Total != 2 || len(got.Items) != 1 {
		t.Fatalf("got %+v", got)
	}

	// A named sort still fetches every match before slicing, but no more.
	before = counter.rows.Load()
	getDeviceFnPage(t, app, "/api/devices/WIFI_TEST/functions?page_size=1&sort=category")
	if rows := counter.rows.Load() - before; rows != 4 { // 3 matches + 1 count
		t.Fatalf("sorted read %d rows, want 4", rows)
	}
}
