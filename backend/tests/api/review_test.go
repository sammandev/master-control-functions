package api_test

import (
	"database/sql"
	"encoding/json"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"

	"webprogfndb/internal/store"
)

type reviewItemJSON struct {
	ID                 int64           `json:"id"`
	Kind               string          `json:"kind"`
	Reason             string          `json:"reason"`
	Status             string          `json:"status"`
	FunctionSource     string          `json:"function_source"`
	FunctionName       string          `json:"function_name"`
	DeviceName         string          `json:"device_name"`
	Name               string          `json:"name"`
	Payload            json.RawMessage `json:"payload"`
	ResolvedFunctionID *int64          `json:"resolved_function_id"`
}

type reviewListJSON struct {
	Items           []reviewItemJSON `json:"items"`
	Total           int64            `json:"total"`
	Page            int64            `json:"page"`
	PageSize        int64            `json:"page_size"`
	GlobalFunctions []struct {
		ID        int64  `json:"id"`
		Interface string `json:"interface"`
		Name      string `json:"name"`
	} `json:"global_functions"`
	Counts reviewSummaryJSON `json:"counts"`
}

type reviewSummaryJSON struct {
	Pending         int64 `json:"pending"`
	GlobalFunctions int64 `json:"global_functions"`
}

// seedReviewItem inserts a pending review item directly, as the backfill
// and imports do, and returns its id.
func seedReviewItem(t *testing.T, d *sql.DB, kind, reason, name string, payload map[string]any) int64 {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.New(d).InsertReviewItem(t.Context(), store.InsertReviewItemParams{
		ItemKey:        kind + "|" + reason + "|" + name,
		Kind:           kind,
		Reason:         reason,
		FunctionSource: "DLL",
		FunctionName:   "LEGACY_FN",
		DeviceName:     "BT_TEST",
		Name:           name,
		Payload:        raw,
		CreatedAt:      "2026-11-30T00:00:00Z",
		UpdatedAt:      "2026-11-30T00:00:00Z",
	}); err != nil {
		t.Fatalf("seed review item %s: %v", name, err)
	}
	var id int64
	if err := d.QueryRow(`SELECT id FROM catalog_review_items WHERE item_key = $1`, kind+"|"+reason+"|"+name).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// seedGlobalFunction inserts a legacy Function with a blank interface; the
// API no longer creates them.
func seedGlobalFunction(t *testing.T, d *sql.DB, name string) int64 {
	t.Helper()
	f, err := store.New(d).InsertFunction(t.Context(), store.InsertFunctionParams{
		Source: "DLL", Interface: "", Name: name,
		CreatedAt: "2026-11-30T00:00:00Z", UpdatedAt: "2026-11-30T00:00:00Z",
	})
	if err != nil {
		t.Fatalf("seed global function: %v", err)
	}
	return f.ID
}

func parameterPayload(typ, def string) map[string]any {
	return map[string]any{
		"function_source": "DLL", "function_name": "LEGACY_FN", "device_name": "BT_TEST",
		"position": 2, "required": true, "source_file": "legacy.ini",
		"description": "Output level", "type": typ, "unit": "dBm",
		"default_value": def, "allowed_values": "", "cardinality": "SINGLE", "value_pattern": "",
	}
}

func reviewList(t *testing.T, app *fiber.App, query string) reviewListJSON {
	t.Helper()
	resp, body := doRequest(t, app, "GET", "/api/review"+query)
	if resp.StatusCode != 200 {
		t.Fatalf("review list %s: %d (body: %s)", query, resp.StatusCode, body)
	}
	var out reviewListJSON
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("decode review list: %v (body: %s)", err, body)
	}
	return out
}

func reviewSummary(t *testing.T, app *fiber.App) reviewSummaryJSON {
	t.Helper()
	resp, body := doRequest(t, app, "GET", "/api/review/summary")
	if resp.StatusCode != 200 {
		t.Fatalf("review summary: %d (body: %s)", resp.StatusCode, body)
	}
	var out reviewSummaryJSON
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("decode summary: %v (body: %s)", err, body)
	}
	return out
}

func TestReviewListAndSummary(t *testing.T) {
	app, d := newLinksTestApp(t)
	seedTwoFunctions(t, app)
	globalID := seedGlobalFunction(t, d, "OLD_GLOBAL")
	seedReviewItem(t, d, "parameter", "orphan", "A_B", parameterPayload("string", ""))
	seedReviewItem(t, d, "parameter", "cross_device", "AXB", parameterPayload("string", ""))
	discarded := seedReviewItem(t, d, "criterion", "ambiguous", "LIMIT", parameterPayload("double", ""))
	seedReviewItem(t, d, "example", "orphan", "DLLBT_TEST|LEGACY_FN|A=1", map[string]any{
		"script": "DLLBT_TEST|LEGACY_FN|A=1", "meaning": "m",
	})
	if resp, body := postJSON(t, app, "/api/review/discard", `{"ids":[`+itoa(discarded)+`]}`); resp.StatusCode != 200 {
		t.Fatalf("discard: %d (body: %s)", resp.StatusCode, body)
	}

	all := reviewList(t, app, "")
	if all.Total != 3 || len(all.Items) != 3 || all.Page != 1 {
		t.Fatalf("default list = pending only: %+v", all)
	}
	for _, it := range all.Items {
		if it.Status != "pending" || it.ResolvedFunctionID != nil || len(it.Payload) == 0 {
			t.Fatalf("pending item: %+v", it)
		}
	}
	if len(all.GlobalFunctions) != 1 || all.GlobalFunctions[0].ID != globalID || all.GlobalFunctions[0].Interface != "" {
		t.Fatalf("global functions: %+v", all.GlobalFunctions)
	}
	if all.Counts != (reviewSummaryJSON{Pending: 3, GlobalFunctions: 1}) {
		t.Fatalf("counts: %+v", all.Counts)
	}

	if got := reviewList(t, app, "?kind=parameter"); got.Total != 2 {
		t.Fatalf("kind filter: %+v", got)
	}
	if got := reviewList(t, app, "?reason=cross_device"); got.Total != 1 || got.Items[0].Name != "AXB" {
		t.Fatalf("reason filter: %+v", got)
	}
	// "_" matches literally, not as a single-character wildcard.
	if got := reviewList(t, app, "?search=a_b"); got.Total != 1 || got.Items[0].Name != "A_B" {
		t.Fatalf("literal search: %+v", got)
	}
	if got := reviewList(t, app, "?status=discarded"); got.Total != 1 || got.Items[0].ID != discarded {
		t.Fatalf("status filter: %+v", got)
	}
	if got := reviewList(t, app, "?page=2&page_size=2"); got.Total != 3 || len(got.Items) != 1 || got.PageSize != 2 {
		t.Fatalf("paging: %+v", got)
	}
	if resp, body := doRequest(t, app, "GET", "/api/review?kind=bogus"); resp.StatusCode != 422 {
		t.Fatalf("bad kind: %d (body: %s)", resp.StatusCode, body)
	}

	if got := reviewSummary(t, app); got != (reviewSummaryJSON{Pending: 3, GlobalFunctions: 1}) {
		t.Fatalf("summary: %+v", got)
	}
}

func TestAssignReviewItem(t *testing.T) {
	app, d := newLinksTestApp(t)
	seedTwoFunctions(t, app)
	globalID := seedGlobalFunction(t, d, "OLD_GLOBAL")
	param := seedReviewItem(t, d, "parameter", "orphan", "LEVEL", parameterPayload("int", "5"))
	crit := seedReviewItem(t, d, "criterion", "orphan", "LIMIT", parameterPayload("double", "1.5"))
	example := seedReviewItem(t, d, "example", "orphan", "DLLWIFI_TEST|OWN_A|A=1", map[string]any{
		"script": "DLLWIFI_TEST|OWN_A|A=1", "meaning": "legacy meaning",
	})
	invalid := seedReviewItem(t, d, "parameter", "orphan", "BROKEN", parameterPayload("int", "abc"))

	resp, body := postJSON(t, app, "/api/review/"+itoa(param)+"/assign", `{"function_id":1}`)
	if resp.StatusCode != 200 || !strings.Contains(body, `"status":"assigned"`) || !strings.Contains(body, `"resolved_function_id":1`) {
		t.Fatalf("assign parameter: %d (body: %s)", resp.StatusCode, body)
	}
	fields := listFieldsOf(t, app, "/api/functions/1/parameters")
	if len(fields) != 1 {
		t.Fatalf("parameters after assign: %+v", fields)
	}
	f := fields[0]
	if f.Name != "LEVEL" || f.Type != "int" || f.Unit != "dBm" || f.Cardinality != "SINGLE" || !f.Required ||
		f.Position == nil || *f.Position != 2 || f.DefaultValue == nil || *f.DefaultValue != "5" {
		t.Fatalf("assigned parameter: %+v", f)
	}
	if _, body := doRequest(t, app, "GET", "/api/functions/1/parameters"); !strings.Contains(body, `"source_file":"legacy.ini"`) ||
		!strings.Contains(body, `"description":"Output level"`) {
		t.Fatalf("assigned parameter payload values: %s", body)
	}
	if resp, body := postJSON(t, app, "/api/review/"+itoa(crit)+"/assign", `{"function_id":2}`); resp.StatusCode != 200 {
		t.Fatalf("assign criterion: %d (body: %s)", resp.StatusCode, body)
	}
	if got := listFieldsOf(t, app, "/api/functions/2/criteria"); len(got) != 1 {
		t.Fatalf("criteria after assign: %+v", got)
	}
	if resp, body := postJSON(t, app, "/api/review/"+itoa(example)+"/assign", `{"function_id":1}`); resp.StatusCode != 200 {
		t.Fatalf("assign example: %d (body: %s)", resp.StatusCode, body)
	}
	resp, body = doRequest(t, app, "GET", "/api/functions/1/examples")
	if resp.StatusCode != 200 || !strings.Contains(body, `"meaning":"legacy meaning"`) {
		t.Fatalf("examples after assign: %d (body: %s)", resp.StatusCode, body)
	}

	if resp, body := postJSON(t, app, "/api/review/"+itoa(param)+"/assign", `{"function_id":2}`); resp.StatusCode != 409 {
		t.Fatalf("re-assign resolved item: %d (body: %s)", resp.StatusCode, body)
	}
	if resp, body := postJSON(t, app, "/api/review/99999/assign", `{"function_id":1}`); resp.StatusCode != 404 {
		t.Fatalf("unknown item: %d (body: %s)", resp.StatusCode, body)
	}
	if resp, body := postJSON(t, app, "/api/review/"+itoa(invalid)+"/assign", `{"function_id":99999}`); resp.StatusCode != 404 {
		t.Fatalf("unknown function: %d (body: %s)", resp.StatusCode, body)
	}
	if resp, body := postJSON(t, app, "/api/review/"+itoa(invalid)+"/assign", `{"function_id":`+itoa(globalID)+`}`); resp.StatusCode != 422 ||
		!strings.Contains(body, "interface") {
		t.Fatalf("global target: %d (body: %s)", resp.StatusCode, body)
	}
	if resp, body := postJSON(t, app, "/api/review/"+itoa(invalid)+"/assign", `{"function_id":1}`); resp.StatusCode != 422 ||
		!strings.Contains(body, `"default_value"`) {
		t.Fatalf("invalid payload: %d (body: %s)", resp.StatusCode, body)
	}
	if got := reviewSummary(t, app); got.Pending != 1 {
		t.Fatalf("invalid item must stay pending: %+v", got)
	}
}

func TestAssignReviewItemConflict(t *testing.T) {
	app, d := newLinksTestApp(t)
	seedTwoFunctions(t, app)
	if resp, body := postJSON(t, app, "/api/functions/1/parameters", `{"name":"LEVEL","type":"string"}`); resp.StatusCode != 201 {
		t.Fatalf("seed parameter: %d (body: %s)", resp.StatusCode, body)
	}
	id := seedReviewItem(t, d, "parameter", "duplicate", "LEVEL", parameterPayload("int", "5"))

	resp, body := postJSON(t, app, "/api/review/"+itoa(id)+"/assign", `{"function_id":1}`)
	if resp.StatusCode != 409 || !strings.Contains(body, "LEVEL already exists on this function") {
		t.Fatalf("conflict: %d (body: %s)", resp.StatusCode, body)
	}
	got := reviewList(t, app, "")
	if got.Total != 1 || got.Items[0].ID != id || got.Items[0].Status != "pending" {
		t.Fatalf("item must stay pending: %+v", got)
	}
	fields := listFieldsOf(t, app, "/api/functions/1/parameters")
	if len(fields) != 1 {
		t.Fatalf("existing parameter must be untouched: %+v", fields)
	}
}

func TestDiscardReviewItems(t *testing.T) {
	app, d := newLinksTestApp(t)
	a := seedReviewItem(t, d, "parameter", "orphan", "A", parameterPayload("string", ""))
	b := seedReviewItem(t, d, "example", "orphan", "B", map[string]any{"script": "B", "meaning": ""})
	seedReviewItem(t, d, "criterion", "orphan", "C", parameterPayload("string", ""))

	resp, body := postJSON(t, app, "/api/review/discard", `{"ids":[`+itoa(a)+`,`+itoa(b)+`,99999]}`)
	if resp.StatusCode != 200 || !strings.Contains(body, `"discarded":2`) {
		t.Fatalf("discard: %d (body: %s)", resp.StatusCode, body)
	}
	resp, body = postJSON(t, app, "/api/review/discard", `{"ids":[`+itoa(a)+`]}`)
	if resp.StatusCode != 200 || !strings.Contains(body, `"discarded":0`) {
		t.Fatalf("discard resolved again: %d (body: %s)", resp.StatusCode, body)
	}
	if resp, body := postJSON(t, app, "/api/review/"+itoa(a)+"/assign", `{"function_id":1}`); resp.StatusCode != 409 {
		t.Fatalf("assign discarded: %d (body: %s)", resp.StatusCode, body)
	}
	if got := reviewList(t, app, "?status=discarded"); got.Total != 2 {
		t.Fatalf("discarded list: %+v", got)
	}
	if got := reviewSummary(t, app); got.Pending != 1 {
		t.Fatalf("summary after discard: %+v", got)
	}
	if resp, body := postJSON(t, app, "/api/review/discard", `not json`); resp.StatusCode != 400 {
		t.Fatalf("bad body: %d (body: %s)", resp.StatusCode, body)
	}
}
