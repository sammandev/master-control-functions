package api_test

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"webprogfndb/internal/api"
	"webprogfndb/internal/db"
	"webprogfndb/tests/support/testdb"
)

type readinessRowCounter struct {
	rows atomic.Int64
}

func (*readinessRowCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	return ctx
}

func (c *readinessRowCounter) TraceQueryEnd(_ context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	c.rows.Add(data.CommandTag.RowsAffected())
}

func TestMCPReadinessIgnoresUnrelatedCatalogRows(t *testing.T) {
	d, err := testdb.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.MigratePostgres(d); err != nil {
		t.Fatal(err)
	}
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
	counter := &readinessRowCounter{}
	config.Tracer = counter
	traced := stdlib.OpenDB(*config)
	t.Cleanup(func() { traced.Close() })
	app := api.New(traced)

	id := createFunctionID(t, app, `{"source":"DLL","interface":"WIFI_TEST","name":"SCOPED_READINESS","convention":2}`)
	if _, err := d.Exec(`
		INSERT INTO functions (source, interface, name, created_at, updated_at)
		VALUES ('DLL', 'IOT', 'SCOPED_READINESS', '', '');
		INSERT INTO function_parameters (function_id, name, required, created_at, updated_at)
		VALUES (` + id + `, 'ANT', 1, '', '');
		INSERT INTO function_criteria (function_id, name, created_at, updated_at)
		VALUES (` + id + `, 'LIMIT', '', '');
		INSERT INTO function_examples (function_id, script, created_at, updated_at)
		VALUES (` + id + `, 'bad example', '', '');
		INSERT INTO function_parameters (function_id, name, created_at, updated_at)
		SELECT id, 'OTHER_DEVICE', '', '' FROM functions WHERE interface = 'IOT';
	`); err != nil {
		t.Fatal(err)
	}
	path := "/api/functions/" + id + "/mcp-readiness"
	check := func() (string, int64) {
		t.Helper()
		before := counter.rows.Load()
		resp, body := doRequest(t, app, "GET", path)
		if resp.StatusCode != 200 {
			t.Fatalf("readiness: %d %s", resp.StatusCode, body)
		}
		return body, counter.rows.Load() - before
	}
	want, baseline := check()
	for _, fragment := range []string{
		`"device":"WIFI_TEST"`,
		`"name":"ANT","device_name":"WIFI_TEST","required":true,"has_definition":true`,
		`"name":"LIMIT","device_name":"WIFI_TEST","required":false,"has_definition":true`,
		`"field":"examples.`,
	} {
		if !strings.Contains(want, fragment) {
			t.Fatalf("missing %s in %s", fragment, want)
		}
	}
	if _, err := d.Exec(`
		INSERT INTO functions (source, interface, name, created_at, updated_at)
		SELECT 'DLL', 'WIFI_TEST', 'UNRELATED_' || n, '', '' FROM generate_series(1, 200) AS n;
		INSERT INTO functions (source, interface, name, created_at, updated_at)
		VALUES ('BUILT-IN', 'WIFI_TEST', 'SCOPED_READINESS', '', '');
		INSERT INTO function_parameters (function_id, name, created_at, updated_at)
		SELECT id, 'NOISE', '', '' FROM functions WHERE name IN ('UNRELATED_1', 'SCOPED_READINESS') AND id <> ` + id + `;
		INSERT INTO function_criteria (function_id, name, created_at, updated_at)
		SELECT id, 'NOISE', '', '' FROM functions WHERE name IN ('UNRELATED_1', 'SCOPED_READINESS') AND id <> ` + id + `;
		INSERT INTO function_examples (function_id, script, created_at, updated_at)
		SELECT id, 'bad example', '', '' FROM functions WHERE name IN ('UNRELATED_1', 'SCOPED_READINESS') AND id <> ` + id + `;
	`); err != nil {
		t.Fatal(err)
	}
	got, grown := check()
	if got != want {
		t.Errorf("response changed after unrelated inserts:\ngot %s\nwant %s", got, want)
	}
	if baseline == 0 || grown != baseline {
		t.Fatalf("SQL rows before/after unrelated inserts = %d/%d, want the same positive count", baseline, grown)
	}
	t.Logf("SQL rows before/after unrelated inserts = %d/%d", baseline, grown)
}

type readinessBody struct {
	Status  string `json:"status"`
	Grammar *struct {
		Encoding string `json:"encoding"`
		Scope    string `json:"scope"`
	} `json:"grammar"`
	Line struct {
		Ready  bool `json:"ready"`
		Issues []struct {
			Field string `json:"field"`
			Code  string `json:"code"`
		} `json:"issues"`
	} `json:"line"`
	Bundle struct {
		Ready bool `json:"ready"`
	} `json:"bundle"`
	Warnings []struct {
		Field string `json:"field"`
		Code  string `json:"code"`
	} `json:"warnings"`
}

func createFunctionID(t *testing.T, app *fiber.App, body string) string {
	t.Helper()
	resp, out := postJSON(t, app, "/api/functions", body)
	if resp.StatusCode != 201 {
		t.Fatalf("create function: %d %s", resp.StatusCode, out)
	}
	var created struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal([]byte(out), &created); err != nil {
		t.Fatalf("decode function: %s", out)
	}
	return strconv.FormatInt(created.ID, 10)
}

func readiness(t *testing.T, app *fiber.App, id string) readinessBody {
	t.Helper()
	resp, out := doRequest(t, app, "GET", "/api/functions/"+id+"/mcp-readiness")
	if resp.StatusCode != 200 {
		t.Fatalf("readiness: %d %s", resp.StatusCode, out)
	}
	var r readinessBody
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		t.Fatalf("decode readiness: %s", out)
	}
	return r
}

func TestMCPReadinessUsesSeededGrammar(t *testing.T) {
	app, d := newDictionaryTestApp(t)

	var grammars, audits int
	if err := d.QueryRow(`SELECT COUNT(*) FROM function_grammars`).Scan(&grammars); err != nil || grammars != 12 {
		t.Fatalf("seeded grammars = %d (%v), want 12", grammars, err)
	}
	if err := d.QueryRow(`SELECT COUNT(*) FROM script_key_audits WHERE function_name = 'TX_MULTI_VERIFICATION'`).Scan(&audits); err != nil || audits != 17 {
		t.Fatalf("TX_MULTI_VERIFICATION audits = %d (%v), want 17", audits, err)
	}

	id := createFunctionID(t, app, `{"source":"DLL","interface":"WIFI_TEST","name":"TX_MULTI_VERIFICATION","convention":2}`)
	r := readiness(t, app, id)
	if r.Grammar == nil || r.Grammar.Encoding != "named" || r.Grammar.Scope != "line" {
		t.Fatalf("seeded grammar not applied: %+v", r.Grammar)
	}
	if r.Status != "ready" {
		t.Fatalf("function without fields should be ready, got %+v", r)
	}

	// An unaudited key blocks composition until its mapping is audited.
	field := `{"name":"MYSTERY","type":"int","value_pattern":"<v>"}`
	if resp, out := postJSON(t, app, "/api/functions/"+id+"/parameters", field); resp.StatusCode != 201 {
		t.Fatalf("attach: %d %s", resp.StatusCode, out)
	}
	r = readiness(t, app, id)
	if r.Status != "not_ready" || len(r.Line.Issues) != 1 || r.Line.Issues[0].Field != "params.MYSTERY" {
		t.Fatalf("unaudited key not reported: %+v", r)
	}
	key := `{"kind":"parameter","name":"MYSTERY","scope":"bundle","audited_by":"tester"}`
	if resp, out := doJSON(t, app, "PUT", "/api/functions/"+id+"/script-keys", key); resp.StatusCode != 200 {
		t.Fatalf("audit key: %d %s", resp.StatusCode, out)
	}
	if r = readiness(t, app, id); r.Status != "bundle_ready" {
		t.Fatalf("bundle-scoped key should make the function bundle_ready: %+v", r)
	}
	key = strings.Replace(key, `"bundle"`, `"line"`, 1)
	doJSON(t, app, "PUT", "/api/functions/"+id+"/script-keys", key)
	if r = readiness(t, app, id); r.Status != "ready" {
		t.Fatalf("line-scoped key should make the function ready: %+v", r)
	}

	// Renaming the function carries its grammar and key audits.
	rename := `{"source":"DLL","interface":"WIFI_TEST","name":"TX_RENAMED","convention":2}`
	if resp, out := doJSON(t, app, "PUT", "/api/functions/"+id, rename); resp.StatusCode != 200 {
		t.Fatalf("rename: %d %s", resp.StatusCode, out)
	}
	var moved int
	d.QueryRow(`SELECT COUNT(*) FROM script_key_audits WHERE function_name = 'TX_RENAMED'`).Scan(&moved)
	if moved != 18 {
		t.Fatalf("renamed audits = %d, want 18", moved)
	}
	resp, out := doRequest(t, app, "GET", "/api/functions/"+id+"/grammar")
	if resp.StatusCode != 200 || !strings.Contains(out, `"encoding":"named"`) {
		t.Fatalf("grammar did not follow rename: %d %s", resp.StatusCode, out)
	}

	if resp, out := doJSON(t, app, "DELETE", "/api/functions/"+id+"/grammar", ""); resp.StatusCode != 204 {
		t.Fatalf("delete grammar: %d %s", resp.StatusCode, out)
	}
	if r = readiness(t, app, id); r.Status != "not_ready" || r.Grammar != nil {
		t.Fatalf("function without grammar must be not_ready: %+v", r)
	}
	body := `{"encoding":"named","scope":"sideways","audited_by":""}`
	if resp, out := doJSON(t, app, "PUT", "/api/functions/"+id+"/grammar", body); resp.StatusCode != 422 ||
		!strings.Contains(out, `"scope"`) || !strings.Contains(out, `"audited_by"`) {
		t.Fatalf("invalid grammar accepted: %d %s", resp.StatusCode, out)
	}
}

func TestDeviceRenameCarriesGrammarAndKeyAudits(t *testing.T) {
	app, d := newDictionaryTestApp(t)
	id := createFunctionID(t, app, `{"source":"DLL","interface":"WIFI_TEST","name":"TX_MULTI_VERIFICATION","convention":2}`)

	if resp, out := doJSON(t, app, "PUT", "/api/devices/WIFI_TEST", `{"device_name":"WIFI_BENCH"}`); resp.StatusCode != 200 {
		t.Fatalf("rename device: %d %s", resp.StatusCode, out)
	}
	var stale, moved int
	d.QueryRow(`SELECT COUNT(*) FROM function_grammars WHERE function_interface = 'WIFI_TEST'`).Scan(&stale)
	d.QueryRow(`SELECT COUNT(*) FROM script_key_audits WHERE function_interface = 'WIFI_BENCH' AND function_name = 'TX_MULTI_VERIFICATION'`).Scan(&moved)
	if stale != 0 || moved != 17 {
		t.Fatalf("grammar rows left on old device = %d, audits moved = %d (want 0, 17)", stale, moved)
	}
	if r := readiness(t, app, id); r.Grammar == nil || r.Status != "ready" {
		t.Fatalf("grammar did not follow device rename: %+v", r)
	}
}

func TestMCPReadinessWarnsAboutExamples(t *testing.T) {
	app, _ := newDictionaryTestApp(t)

	id := createFunctionID(t, app, `{"source":"BUILT-IN","interface":"SSH","name":"OPEN","convention":1}`)
	resp, out := postJSON(t, app, "/api/functions/"+id+"/examples", `{"script":"SSH|OPEN|host"}`)
	if resp.StatusCode != 201 || !strings.Contains(out, `"code":"field_count"`) {
		t.Fatalf("example save should succeed with a field_count warning: %d %s", resp.StatusCode, out)
	}
	if resp, out := postJSON(t, app, "/api/functions/"+id+"/examples", `{"script":"SSH|OPEN|host|NULL|5|NEXT|FAIL"}`); resp.StatusCode != 201 || !strings.Contains(out, `"script_issues":[]`) {
		t.Fatalf("valid example flagged: %d %s", resp.StatusCode, out)
	}

	// A same-named Function on another Device no longer makes the key
	// ambiguous: owned rows belong to exactly one Function.
	createFunctionID(t, app, `{"source":"BUILT-IN","interface":"TELNET","name":"OPEN","convention":1}`)
	r := readiness(t, app, id)
	if len(r.Warnings) != 1 || r.Warnings[0].Code != "field_count" {
		t.Fatalf("expected one example warning, got %+v", r.Warnings)
	}

	resp, out = doRequest(t, app, "GET", "/api/mcp-readiness")
	if resp.StatusCode != 200 || !strings.Contains(out, `"total":2`) {
		t.Fatalf("summary: %d %s", resp.StatusCode, out)
	}
}

func TestMCPViewsReportOwningInterface(t *testing.T) {
	app, d := newDictionaryTestApp(t)

	for _, fn := range []string{
		`{"source":"DLL","interface":"WIFI_TEST","name":"ONLY","convention":2}`,
		`{"source":"DLL","interface":"WIFI_TEST","name":"TWIN","convention":2}`,
		`{"source":"DLL","interface":"IOT","name":"TWIN","convention":2}`,
	} {
		id := createFunctionID(t, app, fn)
		if resp, out := postJSON(t, app, "/api/functions/"+id+"/parameters", `{"name":"ANT","type":"int","value_pattern":"<a>"}`); resp.StatusCode != 201 {
			t.Fatalf("add parameter: %d %s", resp.StatusCode, out)
		}
	}

	rows, err := d.Query(`SELECT function_name, function_interface FROM mcp_v1_parameter_links ORDER BY function_name, function_interface`)
	if err != nil {
		t.Fatalf("query view: %v", err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var name, iface string
		if err := rows.Scan(&name, &iface); err != nil {
			t.Fatal(err)
		}
		got = append(got, name+"/"+iface)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate view rows: %v", err)
	}
	if want := "ONLY/WIFI_TEST,TWIN/IOT,TWIN/WIFI_TEST"; strings.Join(got, ",") != want {
		t.Fatalf("view interfaces = %v, want %s", got, want)
	}
	var encoding string
	if err := d.QueryRow(`SELECT grammar_encoding FROM mcp_v1_functions WHERE name = 'ONLY'`).Scan(&encoding); err != nil || encoding != "" {
		t.Fatalf("unaudited function grammar_encoding = %q (%v)", encoding, err)
	}
}

func TestDefinitionValuePatternAndConstraintRules(t *testing.T) {
	app, _ := newDictionaryTestApp(t)
	id := createFunctionID(t, app, `{"source":"DLL","interface":"WIFI_TEST","name":"RULES"}`)
	for _, tc := range []struct {
		body   string
		status int
		field  string
	}{
		{`{"name":"A","type":"int","value_pattern":"[<a>]"}`, 422, "value_pattern"},
		{`{"name":"B","type":"int","cardinality":"SINGLE","value_pattern":"<a>,<b>,..."}`, 422, "value_pattern"},
		{`{"name":"C","type":"double","allowed_values":"[-10..30]","default_value":"40"}`, 422, "default_value"},
		{`{"name":"D","type":"string","allowed_values":"[5..1]"}`, 422, "allowed_values"},
		{`{"name":"E","type":"double","allowed_values":"[-10..30]","default_value":"5","value_pattern":"<v>"}`, 201, ""},
		{`{"name":"F","type":"string","allowed_values":"[A-Z0-9]","default_value":"AB1"}`, 201, ""},
		{`{"name":"G","type":"string","allowed_values":"{}"}`, 201, ""},
	} {
		resp, out := postJSON(t, app, "/api/functions/"+id+"/parameters", tc.body)
		if resp.StatusCode != tc.status || (tc.field != "" && !strings.Contains(out, `"`+tc.field+`"`)) {
			t.Fatalf("%s: %d %s", tc.body, resp.StatusCode, out)
		}
	}
}

func TestMCPReadinessSummaryIncludesKeyGapCounts(t *testing.T) {
	app, _ := newDictionaryTestApp(t)
	id := createFunctionID(t, app, `{"source":"DLL","interface":"WIFI_TEST","name":"SUMMARY_KEYS","convention":2}`)
	if resp, out := doJSON(t, app, "PUT", "/api/functions/"+id+"/grammar", `{"encoding":"named","scope":"line","audited_by":"tester"}`); resp.StatusCode != 200 {
		t.Fatalf("save grammar: %d %s", resp.StatusCode, out)
	}
	for _, row := range []struct{ endpoint, name string }{
		{"parameters", "P_LINE"}, {"parameters", "P_BUNDLE"}, {"parameters", "P_NONE"}, {"criteria", "C_NONE"},
	} {
		body := `{"name":"` + row.name + `","type":"int","value_pattern":"<v>"}`
		if resp, out := postJSON(t, app, "/api/functions/"+id+"/"+row.endpoint, body); resp.StatusCode != 201 {
			t.Fatalf("attach %s: %d %s", row.name, resp.StatusCode, out)
		}
	}
	for _, row := range []struct{ name, scope string }{{"P_LINE", "line"}, {"P_BUNDLE", "bundle"}} {
		body := `{"kind":"parameter","name":"` + row.name + `","scope":"` + row.scope + `","audited_by":"tester"}`
		if resp, out := doJSON(t, app, "PUT", "/api/functions/"+id+"/script-keys", body); resp.StatusCode != 200 {
			t.Fatalf("audit %s: %d %s", row.name, resp.StatusCode, out)
		}
	}
	resp, out := doRequest(t, app, "GET", "/api/mcp-readiness")
	if resp.StatusCode != 200 {
		t.Fatalf("summary: %d %s", resp.StatusCode, out)
	}
	var body struct {
		Items []struct {
			Name                 string `json:"name"`
			ParameterCount       int    `json:"parameter_count"`
			CriteriaCount        int    `json:"criteria_count"`
			UnauditedLineCount   int    `json:"unaudited_line_key_count"`
			UnauditedBundleCount int    `json:"unaudited_bundle_key_count"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(out), &body); err != nil {
		t.Fatalf("decode summary: %v", err)
	}
	for _, item := range body.Items {
		if item.Name == "SUMMARY_KEYS" {
			if item.ParameterCount != 3 || item.CriteriaCount != 1 || item.UnauditedLineCount != 3 || item.UnauditedBundleCount != 2 {
				t.Fatalf("counts = %+v, want 3/1/3/2", item)
			}
			return
		}
	}
	t.Fatalf("SUMMARY_KEYS missing from summary")
}
