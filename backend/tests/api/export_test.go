package api_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/xuri/excelize/v2"

	"webprogfndb/internal/importer"
)

func TestWorkbookExportRefusesOversizedCell(t *testing.T) {
	app, d := newImportTestAppWithDB(t)
	ctx := context.Background()
	atLimit := strings.Repeat("🙂", 16383) + "x"
	var id int64
	err := d.QueryRowContext(ctx, `INSERT INTO functions (source, interface, name, description, created_at, updated_at)
		VALUES ('DLL', 'IOT', 'LONG_DESCRIPTION', $1, now(), now()) RETURNING id`, atLimit).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	xlsx, response := exportWorkbookBytes(t, app)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("export at limit: %d: %s", response.StatusCode, xlsx)
	}
	wb, err := importer.ParseWorkbook(bytes.NewReader(xlsx))
	if err != nil || len(wb.Functions) != 1 || wb.Functions[0].Description != atLimit {
		t.Fatalf("text at the Excel cell limit did not round-trip: %v", err)
	}

	oversized := atLimit + "tail"
	if _, err := d.ExecContext(ctx, "UPDATE functions SET description = $1 WHERE id = $2", oversized, id); err != nil {
		t.Fatal(err)
	}
	xlsx, response = exportWorkbookBytes(t, app)
	if response.StatusCode == http.StatusOK {
		wb, err := importer.ParseWorkbook(bytes.NewReader(xlsx))
		if err != nil {
			t.Fatal(err)
		}
		ct, body := multipartBody(t, "file", "roundtrip.xlsx", xlsx)
		importResponse, result := postFile(t, app, "/api/import", ct, body)
		var stored string
		if err := d.QueryRowContext(ctx, "SELECT description FROM functions WHERE id = $1", id).Scan(&stored); err != nil {
			t.Fatal(err)
		}
		t.Fatalf("export returned 200 and shortened the cell from %d to %d bytes; re-import returned %d and stored %d bytes (response: %s)",
			len(oversized), len(wb.Functions[0].Description), importResponse.StatusCode, len(stored), result)
	}
	if response.StatusCode != http.StatusConflict || response.Header.Get("Content-Disposition") != "" {
		t.Fatalf("expected a conflict without an attachment, got %d: %s", response.StatusCode, xlsx)
	}
	for _, fragment := range []string{"function_main", "D2", "description", "LONG_DESCRIPTION", "32771", "32767"} {
		if !strings.Contains(string(xlsx), fragment) {
			t.Errorf("export error did not include %q: %s", fragment, xlsx)
		}
	}
}

func TestWorkbookImportRefusesOversizedCellBeforeReset(t *testing.T) {
	app, d := newImportTestAppWithDB(t)
	ctx := context.Background()
	if _, err := d.ExecContext(ctx, `INSERT INTO functions (source, interface, name, description, created_at, updated_at)
		VALUES ('DLL', 'IOT', 'LONG_DESCRIPTION', 'description-placeholder', now(), now())`); err != nil {
		t.Fatal(err)
	}
	xlsx, response := exportWorkbookBytes(t, app)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("export fixture: %d", response.StatusCode)
	}
	archive, err := zip.NewReader(bytes.NewReader(xlsx), int64(len(xlsx)))
	if err != nil {
		t.Fatal(err)
	}
	var malformed bytes.Buffer
	writer := zip.NewWriter(&malformed)
	for _, entry := range archive.File {
		if entry.Name != "xl/sharedStrings.xml" {
			if err := writer.Copy(entry); err != nil {
				t.Fatal(err)
			}
			continue
		}
		r, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		part, err := writer.Create(entry.Name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(bytes.Replace(data, []byte("description-placeholder"), []byte(strings.Repeat("x", 32768)), 1)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	ct, body := multipartBody(t, "file", "oversized.xlsx", malformed.Bytes())
	for _, path := range []string{"/api/import", "/api/import/reset"} {
		response, result := postFile(t, app, path, ct, body)
		if response.StatusCode != http.StatusUnprocessableEntity {
			t.Fatalf("%s: expected 422, got %d: %s", path, response.StatusCode, result)
		}
		for _, fragment := range []string{"function_main", "D2", "32768", "32767"} {
			if !strings.Contains(result, fragment) {
				t.Errorf("%s error did not include %q: %s", path, fragment, result)
			}
		}
	}
	var stored string
	if err := d.QueryRowContext(ctx, "SELECT description FROM functions WHERE name = 'LONG_DESCRIPTION'").Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored != "description-placeholder" {
		t.Fatal("failed import changed the stored description")
	}
}

// importFixture imports the real source workbook with reset.
func importFixture(t *testing.T, app *fiber.App) string {
	t.Helper()
	ct, body := multipartBody(t, "file", "master.xlsx", fixtureBytes(t))
	resp, res := postFile(t, app, "/api/import/reset", ct, body)
	if resp.StatusCode != 200 {
		t.Fatalf("import: %d (body: %s)", resp.StatusCode, res)
	}
	return res
}

// exportWorkbookBytes downloads the workbook via the export endpoint.
func exportWorkbookBytes(t *testing.T, app *fiber.App) ([]byte, *http.Response) {
	t.Helper()
	resp, b := doRequest(t, app, "GET", "/api/export")
	return []byte(b), resp
}

// extendedHeaders is the export's column layout per sheet.
var extendedHeaders = map[string][]string{
	"function_main": {"source", "interface", "name", "description", "convention", "category", "execution_role", "execution_phase"},
	"parameter_main": {"name", "device_name", "description", "type", "unit", "default_value",
		"allowed_values", "cardinality", "value_pattern", "required"},
	"criteria_main": {"name", "device_name", "description", "type", "unit", "default_value",
		"allowed_values", "cardinality", "value_pattern", "required"},
	"function_parameter": {"name", "function_source", "device_name", "function_name", "source_file", "position", "required",
		"function_interface", "description", "type", "unit", "default_value", "allowed_values", "cardinality", "value_pattern"},
	"function_criteria": {"name", "function_source", "device_name", "function_name", "source_file", "position", "required",
		"function_interface", "description", "type", "unit", "default_value", "allowed_values", "cardinality", "value_pattern"},
	"example": {"function_source", "device_name", "function_name", "script", "meaning", "function_interface"},
}

var workbookSheets = []string{"function_main", "parameter_main", "criteria_main",
	"function_parameter", "function_criteria", "example"}

// TestExportRoundTripCellByCell: import the source workbook → export →
// the exported file carries the six sheets under the extended headers,
// the same Functions, one function_interface row per owned row and one
// legacy-form row per pending review item.
func TestExportRoundTripCellByCell(t *testing.T) {
	app := newImportTestApp(t)
	run := decodeRun(t, importFixture(t, app))

	xlsx, resp := exportWorkbookBytes(t, app)
	if resp.StatusCode != 200 {
		t.Fatalf("export: %d (body: %s)", resp.StatusCode, string(xlsx))
	}
	if got := resp.Header.Get("Content-Type"); !strings.Contains(got, "spreadsheetml") {
		t.Fatalf("content type: %s", got)
	}
	if got := resp.Header.Get("Content-Disposition"); !strings.Contains(got, "attachment") {
		t.Fatalf("disposition: %s", got)
	}

	ef, err := excelize.OpenReader(bytes.NewReader(xlsx))
	if err != nil {
		t.Fatalf("open exported: %v", err)
	}
	defer ef.Close()
	if got := ef.GetSheetList(); !reflect.DeepEqual(got, workbookSheets) {
		t.Fatalf("sheet list: %v", got)
	}
	for _, sheet := range workbookSheets {
		got, err := ef.GetRows(sheet)
		if err != nil || len(got) == 0 {
			t.Fatalf("exported sheet %s: %v", sheet, err)
		}
		if !reflect.DeepEqual(got[0], extendedHeaders[sheet]) {
			t.Fatalf("%s header:\n got: %q\nwant: %q", sheet, got[0], extendedHeaders[sheet])
		}
	}

	exported, err := importer.ParseWorkbook(bytes.NewReader(xlsx))
	if err != nil {
		t.Fatalf("parse exported: %v", err)
	}
	source, err := importer.ParseWorkbook(bytes.NewReader(fixtureBytes(t)))
	if err != nil {
		t.Fatalf("parse source: %v", err)
	}
	compareRows(t, "functions", source.Functions, exported.Functions,
		func(i int, a, b importer.FunctionRow) {
			t.Fatalf("functions[%d]:\n got: %+v\nwant: %+v", i, b, a)
		})
	if !exported.Extended {
		t.Fatal("export is not in the extended format")
	}

	owned := map[string]int{}
	for _, rows := range [][]importer.LinkRow{exported.ParameterLinks, exported.CriteriaLinks} {
		for _, l := range rows {
			if l.Inline == nil {
				t.Fatalf("exported link without inline definition values: %+v", l)
			}
		}
	}
	for _, l := range exported.ParameterLinks {
		if l.FunctionInterface != "" {
			owned["function_parameters"]++
		}
	}
	for _, l := range exported.CriteriaLinks {
		if l.FunctionInterface != "" {
			owned["function_criteria"]++
		}
	}
	for _, e := range exported.Examples {
		if e.FunctionInterface != "" {
			owned["function_examples"]++
		}
	}
	for k, n := range owned {
		if n != run.Counts[k] {
			t.Fatalf("exported %s rows = %d, imported %d", k, n, run.Counts[k])
		}
	}
	review := len(exported.Parameters) + len(exported.Criteria) +
		len(exported.ParameterLinks) + len(exported.CriteriaLinks) + len(exported.Examples) -
		run.Counts["function_parameters"] - run.Counts["function_criteria"] - run.Counts["function_examples"]
	if review != run.Counts["review_items"] {
		t.Fatalf("exported review rows = %d, imported review items %d", review, run.Counts["review_items"])
	}

	// The exported file carries normalized values: parsing it again must
	// produce no new normalizations and no skipped rows.
	if len(exported.Normalizations) != 0 || len(exported.Skipped) != 0 {
		t.Fatalf("exported workbook not clean: norms=%v skipped=%v",
			exported.Normalizations, exported.Skipped)
	}
}

// compareRows asserts equal length + pairwise equality of a row slice.
func compareRows[T any](t *testing.T, what string, want []T, got []T, fail func(i int, a, b T)) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: exported %d rows, source %d", what, len(got), len(want))
	}
	for i := range want {
		if !reflect.DeepEqual(got[i], want[i]) {
			fail(i, want[i], got[i])
		}
	}
}

func TestParameterDeviceHeaderImportExportCompatibility(t *testing.T) {
	for _, endpoint := range []string{"/api/import", "/api/import/reset"} {
		for _, header := range []string{"device_name", "interface", "canonical blank"} {
			t.Run(endpoint+"/"+header, func(t *testing.T) {
				app := newImportTestApp(t)
				if resp, body := postJSON(t, app, "/api/devices", `{"device_name":"MANUAL_DEVICE","source":"BUILT-IN"}`); resp.StatusCode != 201 {
					t.Fatalf("register Type: %d %s", resp.StatusCode, body)
				}
				file, err := excelize.OpenReader(bytes.NewReader(syntheticWorkbook(t)))
				if err != nil {
					t.Fatal(err)
				}
				defer file.Close()
				// GOLDENKV is not OPEN's Device, so the link stays a
				// cross-device review row; a blank scope places it on the
				// only OPEN (RS232).
				wantScope, wantInterface := "GOLDENKV", ""
				if header == "canonical blank" {
					wantScope, wantInterface = "RS232", "RS232"
					for cell, value := range map[string]string{"C2": "", "C3": "", "H1": "interface", "H2": "WIFI_TEST", "H3": "WIFI_TEST"} {
						if err := file.SetCellValue("function_parameter", cell, value); err != nil {
							t.Fatal(err)
						}
					}
				} else if err := file.SetCellValue("function_parameter", "C1", header); err != nil {
					t.Fatal(err)
				}
				buffer, err := file.WriteToBuffer()
				if err != nil {
					t.Fatal(err)
				}
				contentType, body := multipartBody(t, "file", "scope.xlsx", buffer.Bytes())
				if resp, result := postFile(t, app, endpoint, contentType, body); resp.StatusCode != 200 {
					t.Fatalf("import: %d %s", resp.StatusCode, result)
				}
				exportedBytes, resp := exportWorkbookBytes(t, app)
				if resp.StatusCode != 200 {
					t.Fatalf("export: %d", resp.StatusCode)
				}
				exportedFile, err := excelize.OpenReader(bytes.NewReader(exportedBytes))
				if err != nil {
					t.Fatal(err)
				}
				defer exportedFile.Close()
				if got, err := exportedFile.GetCellValue("function_parameter", "C1"); err != nil || got != "device_name" {
					t.Fatalf("export scope header: %q %v", got, err)
				}
				parsed, err := importer.ParseWorkbook(bytes.NewReader(exportedBytes))
				if err != nil {
					t.Fatal(err)
				}
				found := false
				for _, link := range parsed.ParameterLinks {
					if link.Name == "BAUD" {
						found = true
						if link.DeviceName != wantScope || link.FunctionInterface != wantInterface {
							t.Fatalf("exported scope: %+v, want %q/%q", link, wantScope, wantInterface)
						}
					}
				}
				if !found {
					t.Fatal("parameter link missing from export")
				}
				_, result := doRequest(t, app, "GET", "/api/devices")
				var index struct {
					Items []struct {
						DeviceName string `json:"device_name"`
						Source     string `json:"source"`
					} `json:"items"`
				}
				if err := json.Unmarshal([]byte(result), &index); err != nil {
					t.Fatal(err)
				}
				found = false
				for _, item := range index.Items {
					if item.DeviceName == "MANUAL_DEVICE" {
						found = item.Source == "BUILT-IN"
					}
				}
				if !found {
					t.Fatalf("Type lost during import/reset: %s", result)
				}
			})
		}
	}
}

// TestExportReimportIdempotent: export → reset import → export is
// lossless — the same counts, no skips, no normalizations, and every sheet
// of the second export equals the first cell by cell.
func TestExportReimportIdempotent(t *testing.T) {
	app := newImportTestApp(t)
	firstRun := decodeRun(t, importFixture(t, app))

	xlsx1, resp := exportWorkbookBytes(t, app)
	if resp.StatusCode != 200 {
		t.Fatalf("export 1: %d", resp.StatusCode)
	}
	ct, body := multipartBody(t, "file", "export.xlsx", xlsx1)
	resp, res := postFile(t, app, "/api/import/reset", ct, body)
	if resp.StatusCode != 200 {
		t.Fatalf("reset re-import: %d (body: %s)", resp.StatusCode, res)
	}
	for _, want := range append(countKeyValues(fixtureCounts(t)), `"skipped":null`, `"normalizations":null`) {
		if !strings.Contains(res, want) {
			t.Fatalf("re-import result missing %s: %s", want, res)
		}
	}
	assertSameCounts(t, firstRun, decodeRun(t, res))

	xlsx2, resp := exportWorkbookBytes(t, app)
	if resp.StatusCode != 200 {
		t.Fatalf("export 2: %d", resp.StatusCode)
	}
	first, err := excelize.OpenReader(bytes.NewReader(xlsx1))
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := excelize.OpenReader(bytes.NewReader(xlsx2))
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	for _, sheet := range workbookSheets {
		a, err := first.GetRows(sheet)
		if err != nil {
			t.Fatal(err)
		}
		b, err := second.GetRows(sheet)
		if err != nil {
			t.Fatal(err)
		}
		if len(a) != len(b) {
			t.Fatalf("%s: %d rows after re-import, %d before", sheet, len(b), len(a))
		}
		for i := range a {
			if !reflect.DeepEqual(a[i], b[i]) {
				t.Fatalf("%s row %d changed after re-import:\n got: %q\nwant: %q", sheet, i+1, b[i], a[i])
			}
		}
	}
}

func TestExportResetRestoresGlobalFunctions(t *testing.T) {
	app, database := newImportTestAppWithDB(t)
	if _, err := database.Exec(`INSERT INTO functions (source, interface, name, description, created_at, updated_at)
		VALUES ('DLL', '', 'GLOBAL_FN', 'Global function', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`); err != nil {
		t.Fatalf("seed legacy Global Function: %v", err)
	}
	if resp, body := postJSON(t, app, "/api/functions", `{"source":"DLL","interface":"WIFI_TEST","name":"SCOPED_FN"}`); resp.StatusCode != http.StatusCreated {
		t.Fatalf("create function: %d (body: %s)", resp.StatusCode, body)
	}

	xlsx, resp := exportWorkbookBytes(t, app)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("export: %d (body: %s)", resp.StatusCode, xlsx)
	}
	ct, body := multipartBody(t, "file", "export.xlsx", xlsx)
	resp, result := postFile(t, app, "/api/import/reset", ct, body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("reset import: %d (body: %s)", resp.StatusCode, result)
	}
	var run importer.RunResult
	if err := json.Unmarshal([]byte(result), &run); err != nil {
		t.Fatalf("decode reset import: %v", err)
	}
	if run.Counts["functions"] != 2 || len(run.Skipped) != 0 {
		t.Fatalf("reset import did not restore both functions: %s", result)
	}

	restored, resp := exportWorkbookBytes(t, app)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("export after reset: %d (body: %s)", resp.StatusCode, restored)
	}
	wb, err := importer.ParseWorkbook(bytes.NewReader(restored))
	if err != nil {
		t.Fatalf("parse export after reset: %v", err)
	}
	want := []importer.FunctionRow{
		{Source: "DLL", Interface: "", Name: "GLOBAL_FN", Description: "Global function"},
		{Source: "DLL", Interface: "WIFI_TEST", Name: "SCOPED_FN"},
	}
	if !reflect.DeepEqual(wb.Functions, want) {
		t.Fatalf("restored functions = %+v, want %+v", wb.Functions, want)
	}
}

// TestExportIncludesOrphans: rows the import could not place are pending
// review items, and the export writes them back in their legacy form —
// blank function_interface, the normalized device scope, exactly as the
// review queue stores them.
func TestExportIncludesOrphans(t *testing.T) {
	app := newImportTestApp(t)
	ct, body := multipartBody(t, "file", "synthetic.xlsx", syntheticWorkbook(t))
	resp, res := postFile(t, app, "/api/import/reset", ct, body)
	if resp.StatusCode != 200 {
		t.Fatalf("import: %d (body: %s)", resp.StatusCode, res)
	}

	xlsx, _ := exportWorkbookBytes(t, app)
	exported, err := importer.ParseWorkbook(bytes.NewReader(xlsx))
	if err != nil {
		t.Fatalf("parse exported: %v", err)
	}

	// The GHOST→ABSENT_FUNCTION link (position empty, source_file empty)
	// must survive, with device scope upper-cased as imported.
	var ghost *importer.LinkRow
	for i := range exported.ParameterLinks {
		l := exported.ParameterLinks[i]
		if l.Name == "GHOST" {
			ghost = &l
		}
	}
	if ghost == nil {
		t.Fatalf("orphan GHOST link not exported: %+v", exported.ParameterLinks)
	}
	if ghost.FunctionSource != "DLL" || ghost.FunctionName != "ABSENT_FUNCTION" ||
		ghost.DeviceName != "IOT" || ghost.Position != nil || ghost.SourceFile != "" || ghost.FunctionInterface != "" {
		t.Fatalf("orphan link values wrong: %+v", ghost)
	}

	// The criteria link with lowercase device scope exports normalized.
	if len(exported.CriteriaLinks) != 1 || exported.CriteriaLinks[0].DeviceName != "GOLDEN" ||
		exported.CriteriaLinks[0].FunctionInterface != "" {
		t.Fatalf("criteria links wrong: %+v", exported.CriteriaLinks)
	}

	// The example with lowercase device scope exports normalized.
	if len(exported.Examples) != 1 || exported.Examples[0].DeviceName != "IOT" ||
		exported.Examples[0].FunctionInterface != "" {
		t.Fatalf("examples wrong: %+v", exported.Examples)
	}
}

// TestExportEmptyDatabase: exporting a fresh database yields a valid
// workbook with the six sheets and headers but no rows.
func TestExportEmptyDatabase(t *testing.T) {
	app := newImportTestApp(t)
	xlsx, resp := exportWorkbookBytes(t, app)
	if resp.StatusCode != 200 {
		t.Fatalf("export: %d", resp.StatusCode)
	}
	wb, err := importer.ParseWorkbook(bytes.NewReader(xlsx))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(wb.Functions)+len(wb.Parameters)+len(wb.Criteria)+
		len(wb.ParameterLinks)+len(wb.CriteriaLinks)+len(wb.Examples) != 0 {
		t.Fatalf("empty database exported rows: %+v", wb)
	}
}
