package api_test

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"webprogfndb/internal/api"

	"github.com/gofiber/fiber/v3"

	"webprogfndb/internal/db"
	"webprogfndb/tests/support/testdb"
)

// newFunctionsTestApp boots the app with migrations (including the
// functions schema) exactly as production wiring does.
func newFunctionsTestApp(t *testing.T) *fiber.App {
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

// doJSON issues a JSON-body request through the Fiber test harness.
func doJSON(t *testing.T, app *fiber.App, method, target, body string) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequest(method, target, strings.NewReader(body))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Host = "example.com"
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp, string(b)
}

func postJSON(t *testing.T, app *fiber.App, target, body string) (*http.Response, string) {
	t.Helper()
	return doJSON(t, app, "POST", target, body)
}

func validFunctionJSON() string {
	return `{
		"source": "DLL",
		"interface": "WIFI_TEST",
		"name": "TX_MULTI_VERIFICATION",
		"description": "Measure the Wi-Fi quality of antennas",
		"convention": 2,
		"category": "wifi_test",
		"execution_role": "measurement",
		"execution_phase": "test_execution"
	}`
}

func TestCreateFunctionRoundTrip(t *testing.T) {
	app := newFunctionsTestApp(t)

	resp, body := postJSON(t, app, "/api/functions", validFunctionJSON())
	if resp.StatusCode != 201 {
		t.Fatalf("create status = %d, want 201 (body: %s)", resp.StatusCode, body)
	}
	if !strings.Contains(body, `"id":1`) {
		t.Fatalf("created body missing id: %s", body)
	}

	resp, body = doRequest(t, app, "GET", "/api/functions/1")
	if resp.StatusCode != 200 {
		t.Fatalf("get status = %d (body: %s)", resp.StatusCode, body)
	}
	if !strings.Contains(body, `"name":"TX_MULTI_VERIFICATION"`) {
		t.Fatalf("get body wrong: %s", body)
	}
	if !strings.Contains(body, `"created_at"`) {
		t.Fatalf("created_at missing: %s", body)
	}
}

// countRows runs a COUNT(*) query and returns its result.
func countRows(t *testing.T, d *sql.DB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := d.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

func seedGrammar(t *testing.T, d *sql.DB, iface, name string) {
	t.Helper()
	if _, err := d.Exec(`INSERT INTO function_grammars
		(function_source, function_interface, function_name, encoding, scope, audited_by, audited_at, created_at, updated_at)
		VALUES ('DLL', $1, $2, 'named', 'line', 'test', 'old', 'old', 'old')`, iface, name); err != nil {
		t.Fatalf("seed grammar: %v", err)
	}
}

// Owned parameters, criteria and examples belong to the Function by id, so a
// key change (rename or move to another Device) keeps them in place.
func TestFunctionKeyChangeKeepsOwnedRows(t *testing.T) {
	app, d := newDictionaryTestApp(t)
	request := func(method, path, body string, status int) string {
		t.Helper()
		resp, out := doJSON(t, app, method, path, body)
		if resp.StatusCode != status {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, resp.StatusCode, status, out)
		}
		return out
	}
	request("POST", "/api/functions", `{"source":"DLL","interface":"WIFI_TEST","name":"RENAME_ME"}`, 201)
	request("POST", "/api/functions/1/parameters", `{"name":"ANT","type":"int","position":4,"required":true}`, 201)
	request("POST", "/api/functions/1/criteria", `{"name":"POWER","type":"double","position":4,"required":true}`, 201)
	request("POST", "/api/functions/1/examples", `{"script":"DLLWIFI_TEST|RENAME_ME|ANT=1|NULL|1000|NEXT|FAIL","meaning":"original example"}`, 201)
	request("POST", "/api/functions", `{"source":"DLL","interface":"TELNET","name":"OTHER"}`, 201)
	request("POST", "/api/functions/2/parameters", `{"name":"OTHER_P","type":"int"}`, 201)
	seedGrammar(t, d, "WIFI_TEST", "RENAME_ME")

	request("PUT", "/api/functions/1", `{"source":"DLL","interface":"TELNET","name":"RENAMED"}`, 200)

	for path, want := range map[string][]string{
		"/api/functions/1/parameters": {`"name":"ANT"`, `"position":4`, `"required":true`},
		"/api/functions/1/criteria":   {`"name":"POWER"`, `"position":4`, `"required":true`},
		"/api/functions/1/examples":   {`"meaning":"original example"`, "DLLWIFI_TEST|RENAME_ME|ANT=1|NULL|1000|NEXT|FAIL"},
		"/api/functions/2/parameters": {`"name":"OTHER_P"`},
	} {
		out := request("GET", path, "", 200)
		for _, field := range append(want, `"total":1`) {
			if !strings.Contains(out, field) {
				t.Errorf("%s: missing %s: %s", path, field, out)
			}
		}
	}
	if n := countRows(t, d, `SELECT COUNT(*) FROM function_grammars WHERE function_interface = 'TELNET' AND function_name = 'RENAMED'`); n != 1 {
		t.Fatalf("grammar not rekeyed: %d", n)
	}
}

// A pending Global Function (blank interface, from older data) can still be
// edited in place and moved onto a Device, but nothing can move back to blank.
func TestMoveGlobalFunctionToDevice(t *testing.T) {
	app, d := newDictionaryTestApp(t)
	if _, err := d.Exec(`INSERT INTO functions (source, interface, name, created_at, updated_at)
		VALUES ('DLL', '', 'GLOBAL_FN', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`); err != nil {
		t.Fatalf("seed Global Function: %v", err)
	}
	var id int64
	if err := d.QueryRow(`SELECT id FROM functions WHERE name = 'GLOBAL_FN'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/functions/%d", id)
	for _, seed := range []struct{ path, body string }{
		{path + "/parameters", `{"name":"ANT","type":"int","position":1}`},
		{path + "/examples", `{"script":"DLL|GLOBAL_FN|ANT=1|NULL|1000|NEXT|FAIL","meaning":"global example"}`},
		{"/api/functions", `{"source":"DLL","interface":"WIFI_TEST","name":"TAKEN"}`},
	} {
		if resp, body := postJSON(t, app, seed.path, seed.body); resp.StatusCode != 201 {
			t.Fatalf("seed %s: %d %s", seed.path, resp.StatusCode, body)
		}
	}
	seedGrammar(t, d, "", "GLOBAL_FN")

	resp, body := doJSON(t, app, "PUT", path, `{"source":"DLL","interface":"","name":"GLOBAL_FN","description":"still pending"}`)
	if resp.StatusCode != 200 || !strings.Contains(body, `"interface":""`) || !strings.Contains(body, `"description":"still pending"`) {
		t.Fatalf("edit Global Function in place: %d %s", resp.StatusCode, body)
	}
	if resp, body = doJSON(t, app, "PUT", path, `{"source":"DLL","interface":"WIFI_TEST","name":"TAKEN"}`); resp.StatusCode != 409 {
		t.Fatalf("move onto taken key: %d %s", resp.StatusCode, body)
	}
	resp, body = doJSON(t, app, "PUT", path, `{"source":"DLL","interface":" wifi_test ","name":"GLOBAL_FN"}`)
	if resp.StatusCode != 200 || !strings.Contains(body, `"interface":"WIFI_TEST"`) {
		t.Fatalf("move to Device: %d %s", resp.StatusCode, body)
	}
	for sub, want := range map[string]string{"/parameters": `"name":"ANT"`, "/examples": `"meaning":"global example"`} {
		if resp, body := doRequest(t, app, "GET", path+sub); resp.StatusCode != 200 || !strings.Contains(body, want) {
			t.Fatalf("owned rows after move %s: %d %s", sub, resp.StatusCode, body)
		}
	}
	if n := countRows(t, d, `SELECT COUNT(*) FROM function_grammars WHERE function_interface = 'WIFI_TEST' AND function_name = 'GLOBAL_FN'`); n != 1 {
		t.Fatalf("grammar not rekeyed: %d", n)
	}
	resp, body = doJSON(t, app, "PUT", path, `{"source":"DLL","interface":"","name":"GLOBAL_FN"}`)
	if resp.StatusCode != 422 || !strings.Contains(body, `"interface":"is required"`) {
		t.Fatalf("move back to blank: %d %s", resp.StatusCode, body)
	}
	if resp, body = doRequest(t, app, "GET", "/api/devices"); strings.Contains(body, `"device_name":""`) {
		t.Fatalf("blank device still listed with no Global Functions: %d %s", resp.StatusCode, body)
	}
}

func TestCreateFunctionRequiresDevice(t *testing.T) {
	app := newFunctionsTestApp(t)
	for _, iface := range []string{"", "   "} {
		resp, body := postJSON(t, app, "/api/functions", fmt.Sprintf(`{"source":"DLL","interface":%q,"name":"NO_DEVICE"}`, iface))
		if resp.StatusCode != 422 || !strings.Contains(body, `"interface":"is required"`) {
			t.Fatalf("interface %q: %d %s", iface, resp.StatusCode, body)
		}
	}
}

func TestCreateFunctionValidationFieldErrors(t *testing.T) {
	app := newFunctionsTestApp(t)

	missing := `{"source": "DLL", "interface": "WIFI_TEST"}`
	resp, body := postJSON(t, app, "/api/functions", missing)
	if resp.StatusCode != 422 {
		t.Fatalf("status = %d, want 422 (body: %s)", resp.StatusCode, body)
	}
	if !strings.Contains(body, `"name"`) {
		t.Fatalf("field error for name missing: %s", body)
	}

	badSource := `{"source": "MAGIC", "interface": "WIFI_TEST", "name": "X"}`
	resp, body = postJSON(t, app, "/api/functions", badSource)
	if resp.StatusCode != 422 {
		t.Fatalf("status = %d, want 422 (body: %s)", resp.StatusCode, body)
	}
	if !strings.Contains(body, `"source"`) {
		t.Fatalf("field error for source missing: %s", body)
	}
}

func TestCreateFunctionDuplicateKeyRejected(t *testing.T) {
	app := newFunctionsTestApp(t)

	if resp, _ := postJSON(t, app, "/api/functions", validFunctionJSON()); resp.StatusCode != 201 {
		t.Fatalf("first create failed")
	}
	resp, body := postJSON(t, app, "/api/functions", validFunctionJSON())
	if resp.StatusCode != 409 {
		t.Fatalf("status = %d, want 409 (body: %s)", resp.StatusCode, body)
	}
	if !strings.Contains(body, "already exists") {
		t.Fatalf("conflict message unclear: %s", body)
	}
}

func TestFunctionCRUDRoundTrip(t *testing.T) {
	app := newFunctionsTestApp(t)

	resp, body := postJSON(t, app, "/api/functions", validFunctionJSON())
	if resp.StatusCode != 201 {
		t.Fatalf("create status = %d (body: %s)", resp.StatusCode, body)
	}

	update := `{
		"source": "DLL",
		"interface": "WIFI_TEST",
		"name": "TX_MULTI_VERIFICATION",
		"description": "Updated description",
		"category": "rf",
		"execution_role": "verification",
		"execution_phase": "post_test"
	}`
	resp, body = doJSON(t, app, "PUT", "/api/functions/1", update)
	if resp.StatusCode != 200 {
		t.Fatalf("update status = %d (body: %s)", resp.StatusCode, body)
	}
	if !strings.Contains(body, `"description":"Updated description"`) {
		t.Fatalf("update not applied: %s", body)
	}

	resp, body = doRequest(t, app, "DELETE", "/api/functions/1")
	if resp.StatusCode != 204 {
		t.Fatalf("delete status = %d (body: %s)", resp.StatusCode, body)
	}

	resp, _ = doRequest(t, app, "GET", "/api/functions/1")
	if resp.StatusCode != 404 {
		t.Fatalf("get after delete status = %d, want 404", resp.StatusCode)
	}

	resp, _ = doRequest(t, app, "DELETE", "/api/functions/1")
	if resp.StatusCode != 404 {
		t.Fatalf("re-delete status = %d, want 404", resp.StatusCode)
	}
}

func TestUpdateFunctionKeyConflict(t *testing.T) {
	app := newFunctionsTestApp(t)

	a := `{"source": "BUILT-IN", "interface": "RS232", "name": "OPEN"}`
	if resp, _ := postJSON(t, app, "/api/functions", a); resp.StatusCode != 201 {
		t.Fatalf("create A failed")
	}
	b := `{"source": "BUILT-IN", "interface": "TELNET", "name": "OPEN"}`
	if resp, _ := postJSON(t, app, "/api/functions", b); resp.StatusCode != 201 {
		t.Fatalf("create B failed")
	}

	// Rename B onto A's key → conflict.
	conflict := `{"source": "BUILT-IN", "interface": "RS232", "name": "OPEN", "description": "x"}`
	resp, body := doJSON(t, app, "PUT", "/api/functions/2", conflict)
	if resp.StatusCode != 409 {
		t.Fatalf("status = %d, want 409 (body: %s)", resp.StatusCode, body)
	}
}

func seedFunctions(t *testing.T, app *fiber.App) {
	t.Helper()
	seeds := []string{
		`{"source": "BUILT-IN", "interface": "RS232", "name": "CLOSE", "description": "close port"}`,
		`{"source": "BUILT-IN", "interface": "RS232", "name": "OPEN", "description": "open port"}`,
		`{"source": "BUILT-IN", "interface": "TELNET", "name": "CLOSE", "description": "close session"}`,
		`{"source": "DLL", "interface": "WIFI_TEST", "name": "TX_MULTI_VERIFICATION", "description": "measure wifi quality"}`,
		`{"source": "DLL", "interface": "DMM", "name": "READ_VOLTAGE", "description": "read voltage"}`,
	}
	for _, s := range seeds {
		if resp, body := postJSON(t, app, "/api/functions", s); resp.StatusCode != 201 {
			t.Fatalf("seed failed: %s → %s", s, body)
		}
	}
}

func TestListFunctionsPaginationContract(t *testing.T) {
	app := newFunctionsTestApp(t)
	seedFunctions(t, app)

	resp, body := doRequest(t, app, "GET", "/api/functions?page=1&page_size=2&sort=name&order=asc")
	if resp.StatusCode != 200 {
		t.Fatalf("list status = %d (body: %s)", resp.StatusCode, body)
	}
	if !strings.Contains(body, `"total":5`) {
		t.Fatalf("total missing: %s", body)
	}
	if !strings.Contains(body, `"page":1`) || !strings.Contains(body, `"page_size":2`) {
		t.Fatalf("paging metadata missing: %s", body)
	}
	// Sorted by name asc: CLOSE/RS232, CLOSE/TELNET first (tiebreak by
	// interface), then OPEN, READ_VOLTAGE, TX_MULTI_VERIFICATION.
	if !strings.Contains(body, `"name":"CLOSE"`) {
		t.Fatalf("expected CLOSE first: %s", body)
	}
	if strings.Count(body, `"name":"CLOSE"`) != 2 {
		t.Fatalf("expected both CLOSE rows on page 1: %s", body)
	}

	// Name-asc order: CLOSE, CLOSE, OPEN, READ_VOLTAGE, TX_MULTI_VERIFICATION.
	// Page 2 (rows 3-4): OPEN, READ_VOLTAGE.
	resp, body = doRequest(t, app, "GET", "/api/functions?page=2&page_size=2&sort=name&order=asc")
	if resp.StatusCode != 200 {
		t.Fatalf("list status = %d", resp.StatusCode)
	}
	if !strings.Contains(body, `"name":"OPEN"`) || !strings.Contains(body, `"name":"READ_VOLTAGE"`) {
		t.Fatalf("page 2 should contain OPEN and READ_VOLTAGE: %s", body)
	}
	// Page 3 (row 5): TX_MULTI_VERIFICATION.
	resp, body = doRequest(t, app, "GET", "/api/functions?page=3&page_size=2&sort=name&order=asc")
	if resp.StatusCode != 200 {
		t.Fatalf("list status = %d", resp.StatusCode)
	}
	if !strings.Contains(body, `"name":"TX_MULTI_VERIFICATION"`) {
		t.Fatalf("page 3 should contain TX_MULTI_VERIFICATION: %s", body)
	}
}

func TestListFunctionsNamePagesMatchGoSort(t *testing.T) {
	d, err := testdb.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.MigratePostgres(d); err != nil {
		t.Fatal(err)
	}
	app := api.New(d)
	for _, row := range []struct{ source, device, name string }{
		{"DLL", "RS232", "a"},
		{"DLL", "RS232", "é"},
		{"DLL", "RS232", "Z"},
		{"DLL", "RS232", "B2"},
		{"DLL", "RS232", "B10"},
		{"DLL", "TELNET", "Twin"},
		{"BUILT-IN", "RS232", "Twin"},
		{"DLL", "RS232", "Twin"},
		// Distinct natural keys can compare equal when concatenated.
		{"DLL", "X", "Twin"},
		{"DLLX", "", "Twin"},
		{"DLL", "RS232", "ä"},
	} {
		if _, err := d.Exec(`
			INSERT INTO functions (source, interface, name, created_at, updated_at)
			VALUES ($1, $2, $3, '', '')`, row.source, row.device, row.name); err != nil {
			t.Fatal(err)
		}
	}

	for _, order := range []string{"asc", "desc"} {
		for _, filter := range []string{"", "&search=tWiN&source=DLL"} {
			for _, page := range []string{"1", "2", "3", "4", "5", "6", "7", "999999999999999999999"} {
				url := fmt.Sprintf("/api/functions?sort=name&order=%s&page_size=2&page=%s%s", order, page, filter)
				// An unknown positive locate ID uses Go sorting without moving the page.
				wantResp, want := doRequest(t, app, "GET", url+"&function_id=9223372036854775807")
				gotResp, got := doRequest(t, app, "GET", url)
				if gotResp.StatusCode != http.StatusOK || wantResp.StatusCode != http.StatusOK || got != want {
					t.Errorf("%s: SQL page (%d) %s; Go page (%d) %s", url, gotResp.StatusCode, got, wantResp.StatusCode, want)
				}
			}
		}
	}
}

func TestListFunctionsLocatesRowByID(t *testing.T) {
	app := newFunctionsTestApp(t)
	seedFunctions(t, app)

	_, body := doRequest(t, app, "GET", "/api/functions?search=TX_MULTI_VERIFICATION")
	id := firstIDIn(t, body)

	// Name-asc puts TX_MULTI_VERIFICATION fifth: page 3 at page_size 2.
	resp, body := doRequest(t, app, "GET", fmt.Sprintf("/api/functions?page=1&page_size=2&sort=name&order=asc&function_id=%d", id))
	if resp.StatusCode != 200 {
		t.Fatalf("list status = %d (body: %s)", resp.StatusCode, body)
	}
	if !strings.Contains(body, `"page":3`) || !strings.Contains(body, `"name":"TX_MULTI_VERIFICATION"`) {
		t.Fatalf("function_id should open the page holding the row: %s", body)
	}

	_, body = doRequest(t, app, "GET", "/api/functions?page=2&page_size=2&sort=name&order=asc&function_id=999999")
	if !strings.Contains(body, `"page":2`) || !strings.Contains(body, `"name":"OPEN"`) {
		t.Fatalf("an unknown function_id should keep the requested page: %s", body)
	}
}

// firstIDIn returns the id of the first item in a list response body.
func firstIDIn(t *testing.T, body string) int64 {
	t.Helper()
	var list struct {
		Items []struct {
			ID int64 `json:"id"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(body), &list); err != nil || len(list.Items) == 0 {
		t.Fatalf("no items in list body (%v): %s", err, body)
	}
	return list.Items[0].ID
}

func TestListFunctionsSearch(t *testing.T) {
	app := newFunctionsTestApp(t)
	seedFunctions(t, app)

	resp, body := doRequest(t, app, "GET", "/api/functions?search=clos")
	if resp.StatusCode != 200 {
		t.Fatalf("list status = %d", resp.StatusCode)
	}
	if !strings.Contains(body, `"total":2`) {
		t.Fatalf("search should match 2 CLOSE rows: %s", body)
	}
	if strings.Contains(body, "READ_VOLTAGE") {
		t.Fatalf("non-matching row leaked: %s", body)
	}

	// Description search: "wifi quality" only in TX_MULTI_VERIFICATION.
	_, body = doRequest(t, app, "GET", "/api/functions?search=wifi%20quality")
	if !strings.Contains(body, `"total":1`) {
		t.Fatalf("description search should match 1 row: %s", body)
	}
}

func TestListFunctionsSearchAcrossNameAndDescription(t *testing.T) {
	app := newFunctionsTestApp(t)
	if resp, body := postJSON(t, app, "/api/functions", `{"source":"BUILT-IN","interface":"TEST PROGRAM","name":"ARITHMETIC","description":"Performs arithmetic at 100% using C:\\TEMP"}`); resp.StatusCode != http.StatusCreated {
		t.Fatalf("seed failed: %s", body)
	}

	wantNames(t, app, "?search=%20aRiThMeTiC%20Performs%20", "ARITHMETIC")
	wantNames(t, app, "?search=arithmetic%20%20performs")
	wantNames(t, app, "?search=ARITHMETI_%20Performs")
	wantNames(t, app, "?search=Performs%25")
	wantNames(t, app, "?search=100%25%20using%20C%3A%5CTEMP", "ARITHMETIC")
}

func TestListFunctionsFilter(t *testing.T) {
	app := newFunctionsTestApp(t)
	seedFunctions(t, app)

	_, body := doRequest(t, app, "GET", "/api/functions?source=DLL")
	if !strings.Contains(body, `"total":2`) {
		t.Fatalf("source filter should match 2 rows: %s", body)
	}

	_, body = doRequest(t, app, "GET", "/api/functions?execution_phase=nothing")
	if !strings.Contains(body, `"total":0`) {
		t.Fatalf("unknown phase should match 0 rows: %s", body)
	}
}
