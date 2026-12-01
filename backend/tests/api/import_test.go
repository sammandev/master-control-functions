package api_test

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/xuri/excelize/v2"

	"webprogfndb/internal/api"
	"webprogfndb/internal/db"
	"webprogfndb/internal/importer"
	"webprogfndb/tests/support/testdb"
	"webprogfndb/tests/support/workbook"
)

func newImportTestApp(t *testing.T) *fiber.App {
	t.Helper()
	d, err := testdb.Open(t)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { d.Close() })
	if err := db.MigratePostgres(d); err != nil {
		t.Fatalf("db.Migrate: %v", err)
	}
	return api.New(d)
}

// newImportTestAppWithDB exposes the underlying *sql.DB so a test can
// assert schema state directly (used by ADR-0009 device-scope tests to
// confirm no-overwrite semantics on the SQL side).
func newImportTestAppWithDB(t *testing.T) (*fiber.App, *sql.DB) {
	t.Helper()
	d, err := testdb.Open(t)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { d.Close() })
	if err := db.MigratePostgres(d); err != nil {
		t.Fatalf("db.Migrate: %v", err)
	}
	return api.New(d), d
}

// multipartBody builds an upload with a single file field.
func multipartBody(t *testing.T, fieldName, fileName string, content []byte) (string, *bytes.Buffer) {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fw, err := w.CreateFormFile(fieldName, fileName)
	if err != nil {
		t.Fatalf("form file: %v", err)
	}
	if _, err := fw.Write(content); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}
	return w.FormDataContentType(), &buf
}

func postFile(t *testing.T, app *fiber.App, target, contentType string, body *bytes.Buffer) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequest("POST", target, bytes.NewReader(body.Bytes()))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Host = "example.com"
	req.Header.Set("Content-Type", contentType)
	// Real-workbook imports (~535 rows) exceed fiber's default 1s test
	// timeout on slower disks; give them 30s.
	resp, err := app.Test(req, fiber.TestConfig{Timeout: 30 * time.Second})
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp, string(b)
}

// fixturePath resolves the shared fixture from this package's tests
// (go test runs with the package directory as cwd).
func fixturePath() string {
	return filepath.Join("..", "testdata", workbook.FixtureFile)
}

// fixtureBytes reads the real source workbook, copied into the shared
// testdata directory.
func fixtureBytes(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(fixturePath())
	if err != nil {
		t.Fatalf("fixture missing (%s): %v", fixturePath(), err)
	}
	return b
}

// fixtureCounts derives the fixture's per-table counts through the
// importer's count oracle — the single source every count assertion in
// this package checks against.
func fixtureCounts(t *testing.T) workbook.Counts {
	t.Helper()
	c, err := workbook.FixtureCounts(fixturePath())
	if err != nil {
		t.Fatalf("fixture oracle: %v", err)
	}
	return c
}

// countKeyValues renders the JSON fragments the import endpoints emit: the
// oracle's Function count and the placement count keys, whose values
// depend on placement and are compared run against run instead.
func countKeyValues(c workbook.Counts) []string {
	return []string{
		fmt.Sprintf(`"functions":%d`, c.Functions),
		`"function_parameters":`,
		`"function_criteria":`,
		`"function_examples":`,
		`"review_items":`,
	}
}

// placementCounts are the import counts that must not change when the
// same content is imported again.
var placementCounts = []string{"functions", "function_parameters", "function_criteria", "function_examples", "review_items"}

func decodeRun(t *testing.T, body string) importer.RunResult {
	t.Helper()
	var run importer.RunResult
	if err := json.Unmarshal([]byte(body), &run); err != nil {
		t.Fatalf("decode import result: %v (body: %s)", err, body)
	}
	return run
}

func assertSameCounts(t *testing.T, want, got importer.RunResult) {
	t.Helper()
	for _, k := range placementCounts {
		if want.Counts[k] != got.Counts[k] {
			t.Fatalf("count %s = %d, want %d (got %v, want %v)", k, got.Counts[k], want.Counts[k], got.Counts, want.Counts)
		}
	}
}

// tableCount counts rows of a table (or join) matching an optional WHERE.
func tableCount(t *testing.T, d *sql.DB, table, where string, args ...any) int {
	t.Helper()
	q := "SELECT COUNT(*) FROM " + table
	if where != "" {
		q += " WHERE " + where
	}
	var n int
	if err := d.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return n
}

// buildWorkbook writes the given sheets (first row = header) to an xlsx.
func buildWorkbook(t *testing.T, sheets map[string][][]string) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	for name := range sheets {
		f.NewSheet(name)
	}
	for name, rows := range sheets {
		for i, row := range rows {
			for j, v := range row {
				cell, _ := excelize.CoordinatesToCellName(j+1, i+1)
				if err := f.SetCellValue(name, cell, v); err != nil {
					t.Fatalf("set cell: %v", err)
				}
			}
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatalf("write workbook: %v", err)
	}
	return buf.Bytes()
}

func importWorkbook(t *testing.T, app *fiber.App, endpoint string, data []byte) importer.RunResult {
	t.Helper()
	ct, body := multipartBody(t, "file", "workbook.xlsx", data)
	resp, res := postFile(t, app, endpoint, ct, body)
	if resp.StatusCode != 200 {
		t.Fatalf("%s: %d (body: %s)", endpoint, resp.StatusCode, res)
	}
	return decodeRun(t, res)
}

// syntheticWorkbook builds a legacy-format edge-case xlsx: an orphan link
// (function absent from function_main), a duplicated link row, mixed
// device casing on cross-device rows, and the phase typo.
func syntheticWorkbook(t *testing.T) []byte {
	t.Helper()
	return buildWorkbook(t, map[string][][]string{
		"function_main": {
			{"source", "interface", "name", "description", "convention", "category", "execution_role", "execution_phase"},
			{"BUILT-IN", "RS232", "OPEN", "open port", "1", "communication", "connection", "text_execution"},
		},
		"parameter_main": {
			{"name", "description", "type", "unit", "default_value", "allowed_values", "cardinality", "value_pattern", "required"},
			{"BAUD", "baud rate", "int", "", "9600", "{9600,115200}", "SINGLE", "", "True"},
		},
		"criteria_main": {
			{"name", "description", "type", "unit", "default_value", "allowed_values", "cardinality", "value_pattern", "required"},
			{"POWER", "", "string", "", "", "", "SINGLE", "", "False"},
		},
		"function_parameter": {
			{"name", "function_source", "device_name", "function_name", "source_file", "position", "required"},
			{"BAUD", "BUILT-IN", "GoldenKV", "OPEN", "RD_SETTING.ini", "1", "True"},
			{"BAUD", "BUILT-IN", "GoldenKV", "OPEN", "RD_SETTING.ini", "1", "True"},
			{"GHOST", "DLL", "IOT", "ABSENT_FUNCTION", "", "", "False"},
		},
		"function_criteria": {
			{"name", "function_source", "device_name", "function_name", "source_file", "position", "required"},
			{"POWER", "BUILT-IN", "golden", "OPEN", "", "2", "False"},
		},
		"example": {
			{"function_source", "device_name", "function_name", "script", "meaning"},
			{"BUILT-IN", "iot", "OPEN", "BUILTRS232|OPEN|BAUD=9600|NULL|3000", "opens the port"},
		},
	})
}

func TestImportRealWorkbookAndIdempotency(t *testing.T) {
	app := newImportTestApp(t)
	data := fixtureBytes(t)

	ct, body := multipartBody(t, "file", "master.xlsx", data)
	resp, res := postFile(t, app, "/api/import", ct, body)
	if resp.StatusCode != 200 {
		t.Fatalf("import status = %d (body: %s)", resp.StatusCode, res)
	}
	// The Function count comes from the fixture oracle, not a literal: a
	// workbook batch requires zero test edits.
	c := fixtureCounts(t)
	for _, want := range countKeyValues(c) {
		if !strings.Contains(res, want) {
			t.Fatalf("counts missing %s: %s", want, res)
		}
	}
	firstRun := decodeRun(t, res)
	if firstRun.Counts["function_parameters"] == 0 || firstRun.Counts["function_examples"] == 0 {
		t.Fatalf("nothing placed: %s", res)
	}

	// Idempotent: importing the same workbook again keeps counts identical
	// AND content stable — the same normalizations apply deterministically.
	ct, body = multipartBody(t, "file", "master.xlsx", data)
	resp, res = postFile(t, app, "/api/import", ct, body)
	if resp.StatusCode != 200 {
		t.Fatalf("re-import status = %d (body: %s)", resp.StatusCode, res)
	}
	assertSameCounts(t, firstRun, decodeRun(t, res))

	// Content stability: a workbook row's content matches after re-import.
	resp, res = doRequest(t, app, "GET", "/api/functions/1")
	if resp.StatusCode != 200 || !strings.Contains(res, `"created_at"`) {
		t.Fatalf("function 1 readback failed: %s", res)
	}
	first := res

	ct, body = multipartBody(t, "file", "master.xlsx", data)
	if resp, _ := postFile(t, app, "/api/import", ct, body); resp.StatusCode != 200 {
		t.Fatalf("third import failed")
	}
	resp, res = doRequest(t, app, "GET", "/api/functions/1")
	if resp.StatusCode != 200 {
		t.Fatalf("function 1 readback after re-import failed: %s", res)
	}
	// Same natural-key row: description and source content unchanged
	// (only updated_at may differ).
	if stripTimestamps(first) != stripTimestamps(res) {
		t.Fatalf("content drifted across re-import:\nfirst:  %s\nsecond: %s", first, res)
	}

	// Change log lists the runs.
	resp, res = doRequest(t, app, "GET", "/api/import/runs")
	if resp.StatusCode != 200 || !strings.Contains(res, "master.xlsx") {
		t.Fatalf("runs log incomplete: %s", res)
	}
}

// stripTimestamps removes the mutable fields from a function JSON payload
// so two imports can be compared for content equality.
func stripTimestamps(body string) string {
	for _, k := range []string{`"created_at":"…"`, `"updated_at"`, `"id"`} {
		_ = k
	}
	cut := func(s, key string) string {
		i := strings.Index(s, `"`+key+`"`)
		if i < 0 {
			return s
		}
		end := strings.Index(s[i:], ",")
		if end < 0 {
			return s[:i]
		}
		return s[:i] + s[i+end+1:]
	}
	return cut(cut(cut(body, "created_at"), "updated_at"), "id")
}

func TestImportNormalizationsLoggedAndViewable(t *testing.T) {
	app := newImportTestApp(t)

	ct, body := multipartBody(t, "file", "synthetic.xlsx", syntheticWorkbook(t))
	resp, res := postFile(t, app, "/api/import", ct, body)
	if resp.StatusCode != 200 {
		t.Fatalf("import status = %d (body: %s)", resp.StatusCode, res)
	}
	if !strings.Contains(res, `"run_id":1`) {
		t.Fatalf("run_id missing: %s", res)
	}

	// Per-run view carries the applied normalizations: phase typo +
	// three device-scope casing fixes.
	resp, res = doRequest(t, app, "GET", "/api/import/runs/1")
	if resp.StatusCode != 200 {
		t.Fatalf("run detail status = %d (body: %s)", resp.StatusCode, res)
	}
	for _, want := range []string{
		"phase-typo-text-execution", "device-scope-uppercase",
		"GoldenKV", "GOLDENKV",
	} {
		if !strings.Contains(res, want) {
			t.Fatalf("normalizations missing %s: %s", want, res)
		}
	}
}

func TestImportSurvivesWebEdits(t *testing.T) {
	app := newImportTestApp(t)
	data := fixtureBytes(t)

	ct, body := multipartBody(t, "file", "master.xlsx", data)
	if resp, _ := postFile(t, app, "/api/import", ct, body); resp.StatusCode != 200 {
		t.Fatalf("first import failed")
	}

	webOnly := `{"source": "BUILT-IN", "interface": "CMD_CONSOLE", "name": "WEB_EDITED", "description": "created in UI"}`
	if resp, b := postJSON(t, app, "/api/functions", webOnly); resp.StatusCode != 201 {
		t.Fatalf("web edit failed: %s", b)
	}

	ct, body = multipartBody(t, "file", "master.xlsx", data)
	if resp, _ := postFile(t, app, "/api/import", ct, body); resp.StatusCode != 200 {
		t.Fatalf("re-import failed")
	}

	resp, res := doRequest(t, app, "GET", "/api/functions?search=WEB_EDITED")
	if resp.StatusCode != 200 || !strings.Contains(res, `"name":"WEB_EDITED"`) {
		t.Fatalf("web-edited row did not survive re-import: %s", res)
	}
}

func TestImportResetClearsAndReimports(t *testing.T) {
	app := newImportTestApp(t)
	data := fixtureBytes(t)

	ct, body := multipartBody(t, "file", "master.xlsx", data)
	if resp, _ := postFile(t, app, "/api/import", ct, body); resp.StatusCode != 200 {
		t.Fatalf("first import failed")
	}

	webOnly := `{"source": "BUILT-IN", "interface": "CMD_CONSOLE", "name": "WEB_EDITED"}`
	if resp, _ := postJSON(t, app, "/api/functions", webOnly); resp.StatusCode != 201 {
		t.Fatalf("web edit failed")
	}

	ct, body = multipartBody(t, "file", "master.xlsx", data)
	resp, res := postFile(t, app, "/api/import/reset", ct, body)
	if resp.StatusCode != 200 {
		t.Fatalf("reset status = %d (body: %s)", resp.StatusCode, res)
	}
	for _, want := range append(countKeyValues(fixtureCounts(t)), `"reset":true`) {
		if !strings.Contains(res, want) {
			t.Fatalf("reset result missing %s: %s", want, res)
		}
	}

	// Reset cleared the web-only row and re-imported deterministically.
	resp, res = doRequest(t, app, "GET", "/api/functions?search=WEB_EDITED")
	if resp.StatusCode != 200 || strings.Contains(res, `"name":"WEB_EDITED"`) {
		t.Fatalf("reset did not clear: %s", res)
	}
}

func TestImportRejectsInvalidHeadersWithoutDeletingFunctions(t *testing.T) {
	app := newImportTestApp(t)
	const functionName = "KEEP_EXISTING"
	if resp, body := postJSON(t, app, "/api/functions", `{"source":"BUILT-IN","interface":"CMD_CONSOLE","name":"`+functionName+`"}`); resp.StatusCode != http.StatusCreated {
		t.Fatalf("create existing function: %d %s", resp.StatusCode, body)
	}

	file := excelize.NewFile()
	defer file.Close()
	for _, sheet := range []string{"function_main", "parameter_main", "criteria_main", "function_parameter", "function_criteria", "example"} {
		if _, err := file.NewSheet(sheet); err != nil {
			t.Fatal(err)
		}
		if err := file.SetCellValue(sheet, "A1", "unrecognized_header"); err != nil {
			t.Fatal(err)
		}
		if err := file.SetCellValue(sheet, "A2", "nonempty data"); err != nil {
			t.Fatal(err)
		}
	}
	if err := file.DeleteSheet("Sheet1"); err != nil {
		t.Fatal(err)
	}
	data, err := file.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}

	for _, endpoint := range []string{"/api/import", "/api/import/reset"} {
		ct, body := multipartBody(t, "file", "invalid-headers.xlsx", data.Bytes())
		resp, result := postFile(t, app, endpoint, ct, body)
		if resp.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(result, "sheet function_main: missing required columns: source, interface (or device_name), name") {
			t.Errorf("%s: want 422 with missing headers, got %d %s", endpoint, resp.StatusCode, result)
		}
	}

	resp, result := doRequest(t, app, "GET", "/api/functions?search="+functionName)
	if resp.StatusCode != http.StatusOK || !strings.Contains(result, `"name":"`+functionName+`"`) {
		t.Fatalf("existing function did not survive the rejected reset: %d %s", resp.StatusCode, result)
	}
}

// TestImportStoresOrphansAsReviewItems: rows that cannot be placed are
// stored as review items, never dropped (ADR-0003); duplicate workbook
// rows collapse to one item; legacy tables are not written.
func TestImportStoresOrphansAsReviewItems(t *testing.T) {
	app, d := newImportTestAppWithDB(t)
	run := importWorkbook(t, app, "/api/import", syntheticWorkbook(t))
	if run.Counts["function_parameters"] != 0 || run.Counts["review_items"] != 4 {
		t.Fatalf("counts: %v", run.Counts)
	}

	got := map[string]string{}
	for _, it := range reviewList(t, app, "?status=pending").Items {
		got[it.Kind+"/"+it.Name] = it.Reason + "/" + it.DeviceName
	}
	want := map[string]string{
		"parameter/GHOST": "orphan/IOT",
		"parameter/BAUD":  "cross_device/GOLDENKV",
		"criterion/POWER": "cross_device/GOLDEN",
		"example/BUILTRS232|OPEN|BAUD=9600|NULL|3000": "cross_device/IOT",
	}
	if len(got) != len(want) {
		t.Fatalf("review items = %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("review item %s = %q, want %q (all: %v)", k, got[k], v, got)
		}
	}
	for _, table := range []string{"parameter_definitions", "criteria_definitions", "parameter_links", "criteria_links", "examples"} {
		if n := tableCount(t, d, table, ""); n != 0 {
			t.Fatalf("legacy table %s written: %d rows", table, n)
		}
	}
}

// TestImportLegacyWorkbookPlaces: legacy rows are placed on their owning
// Function by the placement rules; the definition values come from
// parameter_main, device-scoped first, then global.
func TestImportLegacyWorkbookPlaces(t *testing.T) {
	app, d := newImportTestAppWithDB(t)
	run := importWorkbook(t, app, "/api/import", buildWorkbook(t, map[string][][]string{
		"function_main": {
			{"source", "interface", "name", "description", "convention", "category", "execution_role", "execution_phase"},
			{"BUILT-IN", "RS232", "OPEN", "", "", "", "", ""},
			{"BUILT-IN", "Iot", "OPEN", "", "", "", "", ""},
			{"DLL", "WIFI_TEST", "SCAN", "", "", "", "", ""},
		},
		"parameter_main": {
			{"name", "device_name", "description", "type", "unit", "default_value", "allowed_values", "cardinality", "value_pattern", "required"},
			{"BAUD", "", "baud rate", "int", "", "9600", "", "SINGLE", "", "False"},
			{"BAUD", "IOT", "iot baud", "string", "", "", "", "MULTI", "", "False"},
			{"UNUSED", "", "", "string", "", "", "", "SINGLE", "", "False"},
		},
		"criteria_main": {
			{"name", "device_name", "description", "type", "unit", "default_value", "allowed_values", "cardinality", "value_pattern", "required"},
		},
		"function_parameter": {
			{"name", "function_source", "device_name", "function_name", "source_file", "position", "required"},
			{"BAUD", "BUILT-IN", "RS232", "OPEN", "a.ini", "1", "True"},
			{"BAUD", "BUILT-IN", "iot", "OPEN", "", "2", "False"},
			{"CHAN", "DLL", "", "SCAN", "", "", "False"},
			{"TIMEOUT", "BUILT-IN", "", "OPEN", "", "", "False"},
			{"GHOST", "DLL", "IOT", "ABSENT_FUNCTION", "", "", "False"},
		},
		"function_criteria": {
			{"name", "function_source", "device_name", "function_name", "source_file", "position", "required"},
		},
		"example": {
			{"function_source", "device_name", "function_name", "script", "meaning"},
			{"BUILT-IN", "rs232", "OPEN", "OPEN|1", "opens"},
		},
	}))
	if run.Counts["function_parameters"] != 3 || run.Counts["function_examples"] != 1 || run.Counts["review_items"] != 3 {
		t.Fatalf("counts: %v", run.Counts)
	}

	type owned struct {
		typ, cardinality, def, sourceFile string
		position                          sql.NullInt64
		required                          int64
	}
	rows, err := d.Query(`SELECT upper(f.interface), fp.name, fp.type, fp.cardinality, COALESCE(fp.default_value, ''),
		fp.source_file, fp.position, fp.required
		FROM function_parameters fp JOIN functions f ON f.id = fp.function_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string]owned{}
	for rows.Next() {
		var o owned
		var iface, name string
		if err := rows.Scan(&iface, &name, &o.typ, &o.cardinality, &o.def, &o.sourceFile, &o.position, &o.required); err != nil {
			t.Fatal(err)
		}
		got[iface+"/"+name] = o
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	want := map[string]owned{
		"RS232/BAUD":     {"int", "SINGLE", "9600", "a.ini", sql.NullInt64{Int64: 1, Valid: true}, 1},
		"IOT/BAUD":       {"string", "MULTI", "", "", sql.NullInt64{Int64: 2, Valid: true}, 0},
		"WIFI_TEST/CHAN": {"string", "SINGLE", "", "", sql.NullInt64{}, 0},
	}
	if len(got) != len(want) {
		t.Fatalf("owned parameters = %+v, want %+v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("owned %s = %+v, want %+v", k, got[k], v)
		}
	}
	if n := tableCount(t, d, "function_examples fe JOIN functions f ON f.id = fe.function_id",
		"f.interface = 'RS232' AND fe.script = 'OPEN|1'"); n != 1 {
		t.Fatalf("example not placed on RS232 OPEN: %d", n)
	}

	reasons := map[string]string{}
	for _, it := range reviewList(t, app, "?status=pending").Items {
		reasons[it.Name] = it.Reason
	}
	if len(reasons) != 3 || reasons["TIMEOUT"] != "ambiguous" || reasons["GHOST"] != "orphan" || reasons["UNUSED"] != "unlinked_definition" {
		t.Fatalf("review reasons: %v", reasons)
	}
}

// TestReimportKeepsReviewResolutions: re-importing the same legacy workbook
// after the user assigned or discarded review items neither reopens them
// nor duplicates owned rows.
func TestReimportKeepsReviewResolutions(t *testing.T) {
	app, d := newImportTestAppWithDB(t)
	data := syntheticWorkbook(t)
	importWorkbook(t, app, "/api/import", data)

	var openID int64
	if err := d.QueryRow(`SELECT id FROM functions WHERE name = 'OPEN'`).Scan(&openID); err != nil {
		t.Fatal(err)
	}
	ids := map[string]int64{}
	for _, it := range reviewList(t, app, "?status=pending").Items {
		ids[it.Name] = it.ID
	}
	if resp, body := postJSON(t, app, "/api/review/"+itoa(ids["BAUD"])+"/assign", `{"function_id":`+itoa(openID)+`}`); resp.StatusCode != 200 {
		t.Fatalf("assign: %d (body: %s)", resp.StatusCode, body)
	}
	if resp, body := postJSON(t, app, "/api/review/discard", `{"ids":[`+itoa(ids["GHOST"])+`]}`); resp.StatusCode != 200 {
		t.Fatalf("discard: %d (body: %s)", resp.StatusCode, body)
	}

	for i := 0; i < 2; i++ {
		importWorkbook(t, app, "/api/import", data)
	}

	for status, want := range map[string]int{"pending": 2, "assigned": 1, "discarded": 1} {
		if n := tableCount(t, d, "catalog_review_items", "status = $1", status); n != want {
			t.Fatalf("%s review items = %d, want %d", status, n, want)
		}
	}
	if n := tableCount(t, d, "function_parameters", "function_id = $1 AND name = 'BAUD'", openID); n != 1 {
		t.Fatalf("BAUD owned rows = %d, want 1", n)
	}
	if n := tableCount(t, d, "function_parameters", ""); n != 1 {
		t.Fatalf("owned parameters = %d, want 1", n)
	}
}

// TestImportExtendedMissingFunction: an extended row naming a
// function_interface that has no Function becomes a missing_function item
// and is never placed by the legacy rules; a matching interface places the
// row exactly with its own inline definition values.
func TestImportExtendedMissingFunction(t *testing.T) {
	app, d := newImportTestAppWithDB(t)
	header := []string{"name", "function_source", "device_name", "function_name", "source_file", "position", "required",
		"function_interface", "description", "type", "unit", "default_value", "allowed_values", "cardinality", "value_pattern"}
	run := importWorkbook(t, app, "/api/import", buildWorkbook(t, map[string][][]string{
		"function_main": {
			{"source", "interface", "name", "description", "convention", "category", "execution_role", "execution_phase"},
			{"BUILT-IN", "RS232", "OPEN", "", "", "", "", ""},
		},
		"parameter_main": {
			{"name", "device_name", "description", "type", "unit", "default_value", "allowed_values", "cardinality", "value_pattern", "required"},
			{"BAUD", "", "dictionary", "double", "", "", "", "SINGLE", "", "False"},
		},
		"criteria_main": {
			{"name", "device_name", "description", "type", "unit", "default_value", "allowed_values", "cardinality", "value_pattern", "required"},
		},
		"function_parameter": {
			header,
			{"BAUD", "BUILT-IN", "", "OPEN", "", "1", "True", "rs232", "inline", "int", "bps", "9600", "", "SINGLE", ""},
			{"PARITY", "BUILT-IN", "", "OPEN", "", "2", "False", "IOT", "", "string", "", "", "", "SINGLE", ""},
		},
		"function_criteria": {header},
		"example": {
			{"function_source", "device_name", "function_name", "script", "meaning", "function_interface"},
			{"BUILT-IN", "", "OPEN", "OPEN|IOT", "", "IOT"},
		},
	}))
	if run.Counts["function_parameters"] != 1 || run.Counts["function_examples"] != 0 {
		t.Fatalf("counts: %v", run.Counts)
	}

	var desc, typ, unit, def string
	if err := d.QueryRow(`SELECT fp.description, fp.type, fp.unit, fp.default_value FROM function_parameters fp
		JOIN functions f ON f.id = fp.function_id WHERE f.interface = 'RS232' AND fp.name = 'BAUD'`).Scan(&desc, &typ, &unit, &def); err != nil {
		t.Fatalf("BAUD not placed exactly: %v", err)
	}
	if desc != "inline" || typ != "int" || unit != "bps" || def != "9600" {
		t.Fatalf("BAUD values = %q %q %q %q, want the inline values", desc, typ, unit, def)
	}

	for _, name := range []string{"PARITY", "OPEN|IOT"} {
		var reason, iface string
		if err := d.QueryRow(`SELECT reason, function_interface FROM catalog_review_items WHERE name = $1`, name).Scan(&reason, &iface); err != nil {
			t.Fatalf("review item %s: %v", name, err)
		}
		if reason != "missing_function" || iface != "IOT" {
			t.Fatalf("review item %s = %s/%s, want missing_function/IOT", name, reason, iface)
		}
	}
	// The dictionary row no inline row used stays reviewable.
	if n := tableCount(t, d, "catalog_review_items", "reason = 'unlinked_definition' AND name = 'BAUD'"); n != 1 {
		t.Fatalf("unlinked BAUD definition items = %d, want 1", n)
	}
}

// TestImportPreservesDeviceScopedDefinitions: ADR-0009 device scope keeps
// its meaning under ownership — ANT and FREQ are owned by WIFI_TEST
// Functions with the WIFI_TEST-scoped values and by OSP Functions with the
// OSP-scoped values, never collapsed onto one definition.
func TestImportPreservesDeviceScopedDefinitions(t *testing.T) {
	app, d := newImportTestAppWithDB(t)
	importWorkbook(t, app, "/api/import", fixtureBytes(t))

	for _, name := range []string{"ANT", "FREQ"} {
		rows, err := d.Query(`SELECT DISTINCT upper(f.interface), fp.type FROM function_parameters fp
			JOIN functions f ON f.id = fp.function_id WHERE fp.name = $1`, name)
		if err != nil {
			t.Fatal(err)
		}
		types := map[string][]string{}
		for rows.Next() {
			var iface, typ string
			if err := rows.Scan(&iface, &typ); err != nil {
				t.Fatal(err)
			}
			types[iface] = append(types[iface], typ)
		}
		rows.Close()
		if len(types) != 2 || len(types["WIFI_TEST"]) != 1 || len(types["OSP"]) != 1 || types["WIFI_TEST"][0] == types["OSP"][0] {
			t.Fatalf("%s owned types per device = %v, want one distinct type on WIFI_TEST and on OSP", name, types)
		}
	}
}
