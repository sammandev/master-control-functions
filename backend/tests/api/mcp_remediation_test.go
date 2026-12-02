package api_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
)

type bulkResult struct {
	FunctionID int64  `json:"function_id"`
	Status     string `json:"status"`
	Reason     string `json:"reason"`
	KeyCount   int    `json:"key_count"`
	Keys       []struct {
		Kind string `json:"kind"`
		Name string `json:"name"`
	} `json:"keys"`
}

type bulkPreviewBody struct {
	EligibleFunctionCount int          `json:"eligible_function_count"`
	SkippedFunctionCount  int          `json:"skipped_function_count"`
	CandidateKeyCount     int          `json:"candidate_key_count"`
	Results               []bulkResult `json:"results"`
}

func setupBulkFunction(t *testing.T, app *fiber.App, name string) string {
	t.Helper()
	id := createFunctionID(t, app, fmt.Sprintf(`{"source":"DLL","interface":"WIFI_TEST","name":%q,"convention":2}`, name))
	if resp, out := doJSON(t, app, "PUT", "/api/functions/"+id+"/grammar", `{"encoding":"named","scope":"line","audited_by":"tester"}`); resp.StatusCode != 200 {
		t.Fatalf("grammar: %d %s", resp.StatusCode, out)
	}
	return id
}

func addBulkField(t *testing.T, app *fiber.App, id, endpoint, name string) {
	t.Helper()
	body := fmt.Sprintf(`{"name":%q,"type":"int","value_pattern":"<v>"}`, name)
	if resp, out := postJSON(t, app, "/api/functions/"+id+"/"+endpoint, body); resp.StatusCode != 201 {
		t.Fatalf("field %s: %d %s", name, resp.StatusCode, out)
	}
}

func auditBulkKey(t *testing.T, app *fiber.App, id, kind, name, scope, actor string) {
	t.Helper()
	body := fmt.Sprintf(`{"kind":%q,"name":%q,"scope":%q,"audited_by":%q}`, kind, name, scope, actor)
	if resp, out := doJSON(t, app, "PUT", "/api/functions/"+id+"/script-keys", body); resp.StatusCode != 200 {
		t.Fatalf("audit %s: %d %s", name, resp.StatusCode, out)
	}
}

func previewBody(t *testing.T, out string) bulkPreviewBody {
	t.Helper()
	var body bulkPreviewBody
	if err := json.Unmarshal([]byte(out), &body); err != nil {
		t.Fatalf("decode preview: %v", err)
	}
	return body
}

func TestBulkScriptKeyPreviewSelectsOnlyUncoveredNamedKeys(t *testing.T) {
	app, d := newDictionaryTestApp(t)
	id := setupBulkFunction(t, app, "BULK_VALID")
	for _, row := range []struct{ endpoint, name string }{{"parameters", "P_LINE"}, {"parameters", "P_BUNDLE"}, {"parameters", "P_NONE"}, {"criteria", "C_NONE"}} {
		addBulkField(t, app, id, row.endpoint, row.name)
	}
	auditBulkKey(t, app, id, "parameter", "P_LINE", "line", "original")
	auditBulkKey(t, app, id, "parameter", "P_BUNDLE", "bundle", "original")
	var before int
	d.QueryRow(`SELECT COUNT(*) FROM script_key_audits WHERE function_name = 'BULK_VALID'`).Scan(&before)

	resp, out := postJSON(t, app, "/api/mcp-readiness/script-keys/preview", `{"function_ids":[`+id+`],"scope":"line"}`)
	if resp.StatusCode != 200 {
		t.Fatalf("preview: %d %s", resp.StatusCode, out)
	}
	body := previewBody(t, out)
	if body.EligibleFunctionCount != 1 || body.CandidateKeyCount != 3 || len(body.Results) != 1 {
		t.Fatalf("preview totals: %+v", body)
	}
	row := body.Results[0]
	if row.Status != "eligible" || row.KeyCount != 3 {
		t.Fatalf("preview row: %+v", row)
	}
	got := []string{}
	for _, key := range row.Keys {
		got = append(got, key.Kind+"/"+key.Name)
	}
	if strings.Join(got, ",") != "parameter/P_BUNDLE,parameter/P_NONE,criterion/C_NONE" {
		t.Fatalf("keys = %v", got)
	}
	var after int
	d.QueryRow(`SELECT COUNT(*) FROM script_key_audits WHERE function_name = 'BULK_VALID'`).Scan(&after)
	if before != 2 || after != before {
		t.Fatalf("preview wrote rows: before/after %d/%d", before, after)
	}
}

func TestBulkScriptKeyPreviewSkipsIneligibleRows(t *testing.T) {
	app, _ := newDictionaryTestApp(t)
	valid := setupBulkFunction(t, app, "BULK_MIX_VALID")
	addBulkField(t, app, valid, "parameters", "P")
	raw := createFunctionID(t, app, `{"source":"BUILT-IN","interface":"SSH","name":"BULK_RAW","convention":1}`)
	doJSON(t, app, "PUT", "/api/functions/"+raw+"/grammar", `{"encoding":"raw","scope":"line","audited_by":"tester"}`)
	missing := createFunctionID(t, app, `{"source":"DLL","interface":"WIFI_TEST","name":"BULK_MISSING","convention":2}`)
	resp, out := postJSON(t, app, "/api/mcp-readiness/script-keys/preview", `{"function_ids":[`+valid+`,`+raw+`,`+missing+`,999999],"scope":"line"}`)
	if resp.StatusCode != 200 {
		t.Fatalf("preview: %d %s", resp.StatusCode, out)
	}
	body := previewBody(t, out)
	if body.EligibleFunctionCount != 1 || body.SkippedFunctionCount != 3 || len(body.Results) != 4 {
		t.Fatalf("preview totals: %+v", body)
	}
	wantReasons := []string{"", "named_grammar_required", "named_grammar_required", "function_not_found"}
	for i, want := range wantReasons {
		if body.Results[i].Reason != want {
			t.Fatalf("result %d reason = %q, want %q: %+v", i, body.Results[i].Reason, want, body.Results[i])
		}
	}
}

func TestBulkScriptKeyPreviewRejectsDuplicateIDs(t *testing.T) {
	app, _ := newDictionaryTestApp(t)
	resp, out := postJSON(t, app, "/api/mcp-readiness/script-keys/preview", `{"function_ids":[1,1],"scope":"line"}`)
	if resp.StatusCode != 422 || !strings.Contains(out, `"function_ids"`) {
		t.Fatalf("duplicate ids: %d %s", resp.StatusCode, out)
	}
}

type bulkCommitBody struct {
	AuditedFunctionCount int          `json:"audited_function_count"`
	SkippedFunctionCount int          `json:"skipped_function_count"`
	AppliedKeyCount      int          `json:"applied_key_count"`
	Results              []bulkResult `json:"results"`
}

func commitBody(t *testing.T, out string) bulkCommitBody {
	t.Helper()
	var body bulkCommitBody
	if err := json.Unmarshal([]byte(out), &body); err != nil {
		t.Fatalf("decode commit: %v", err)
	}
	return body
}

func TestBulkScriptKeyCommitWritesExactAudits(t *testing.T) {
	app, d := newDictionaryTestApp(t)
	id := setupBulkFunction(t, app, "BULK_COMMIT")
	for _, row := range []struct{ endpoint, name string }{{"parameters", "P_LINE"}, {"parameters", "P_BUNDLE"}, {"parameters", "P_NONE"}, {"criteria", "C_NONE"}} {
		addBulkField(t, app, id, row.endpoint, row.name)
	}
	auditBulkKey(t, app, id, "parameter", "P_LINE", "line", "original")
	auditBulkKey(t, app, id, "parameter", "P_BUNDLE", "bundle", "original")
	addBulkField(t, app, id, "parameters", "NEW_AFTER_PREVIEW")
	resp, out := postJSON(t, app, "/api/mcp-readiness/script-keys/bulk", `{"function_ids":[`+id+`],"scope":"line","audited_by":"integration tester","note":"bulk reviewed","reviewed_keys":[{"function_id":`+id+`,"kind":"parameter","name":"P_BUNDLE"},{"function_id":`+id+`,"kind":"parameter","name":"P_NONE"},{"function_id":`+id+`,"kind":"criterion","name":"C_NONE"}]}`)
	if resp.StatusCode != 200 {
		t.Fatalf("commit: %d %s", resp.StatusCode, out)
	}
	body := commitBody(t, out)
	if body.AuditedFunctionCount != 1 || body.AppliedKeyCount != 3 || body.Results[0].Status != "audited" {
		t.Fatalf("commit body: %+v", body)
	}
	var scope, actor, note string
	if err := d.QueryRow(`SELECT scope,audited_by,note FROM script_key_audits WHERE function_name='BULK_COMMIT' AND kind='parameter' AND name='P_BUNDLE'`).Scan(&scope, &actor, &note); err != nil {
		t.Fatal(err)
	}
	if scope != "line" || actor != "integration tester" || note != "bulk reviewed" {
		t.Fatalf("upgraded row = %s/%s/%s", scope, actor, note)
	}
	if err := d.QueryRow(`SELECT audited_by FROM script_key_audits WHERE function_name='BULK_COMMIT' AND kind='parameter' AND name='P_LINE'`).Scan(&actor); err != nil || actor != "original" {
		t.Fatalf("line audit overwritten actor=%q err=%v", actor, err)
	}
	var unreviewed int
	d.QueryRow(`SELECT COUNT(*) FROM script_key_audits WHERE function_name='BULK_COMMIT' AND name='NEW_AFTER_PREVIEW'`).Scan(&unreviewed)
	if unreviewed != 0 {
		t.Fatalf("unreviewed key was audited")
	}
}

func TestBulkScriptKeyCommitRecomputesCandidates(t *testing.T) {
	app, d := newDictionaryTestApp(t)
	id := setupBulkFunction(t, app, "BULK_RACE")
	addBulkField(t, app, id, "parameters", "P_X")
	resp, out := postJSON(t, app, "/api/mcp-readiness/script-keys/preview", `{"function_ids":[`+id+`],"scope":"line"}`)
	if resp.StatusCode != 200 {
		t.Fatalf("preview: %d %s", resp.StatusCode, out)
	}
	auditBulkKey(t, app, id, "parameter", "P_X", "line", "other actor")
	resp, out = postJSON(t, app, "/api/mcp-readiness/script-keys/bulk", `{"function_ids":[`+id+`],"scope":"line","audited_by":"integration tester","reviewed_keys":[{"function_id":`+id+`,"kind":"parameter","name":"P_X"}]}`)
	if resp.StatusCode != 200 {
		t.Fatalf("commit: %d %s", resp.StatusCode, out)
	}
	body := commitBody(t, out)
	if body.AuditedFunctionCount != 0 || body.SkippedFunctionCount != 1 || body.AppliedKeyCount != 0 || body.Results[0].Reason != "no_unaudited_keys" {
		t.Fatalf("stale preview committed: %+v", body)
	}
	var actor string
	d.QueryRow(`SELECT audited_by FROM script_key_audits WHERE function_name='BULK_RACE' AND name='P_X'`).Scan(&actor)
	if actor != "other actor" {
		t.Fatalf("concurrent actor overwritten: %q", actor)
	}
}

func TestBulkScriptKeyCommitValidation(t *testing.T) {
	app, _ := newDictionaryTestApp(t)
	ids := make([]string, 501)
	for i := range ids {
		ids[i] = fmt.Sprint(i + 1)
	}
	for _, tc := range []struct{ name, body string }{
		{"empty", `{"function_ids":[],"scope":"line","audited_by":"tester"}`},
		{"duplicate", `{"function_ids":[1,1],"scope":"line","audited_by":"tester"}`},
		{"too many", `{"function_ids":[` + strings.Join(ids, ",") + `],"scope":"line","audited_by":"tester"}`},
		{"scope", `{"function_ids":[1],"scope":"sideways","audited_by":"tester"}`},
		{"auditor", `{"function_ids":[1],"scope":"line","audited_by":" ","reviewed_keys":[{"function_id":1,"kind":"parameter","name":"P"}]}`},
		{"reviewed keys", `{"function_ids":[1],"scope":"line","audited_by":"tester"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resp, out := postJSON(t, app, "/api/mcp-readiness/script-keys/bulk", tc.body)
			if resp.StatusCode != 422 || !strings.Contains(out, `"fields"`) {
				t.Fatalf("validation: %d %s", resp.StatusCode, out)
			}
		})
	}
}

func TestBulkScriptKeyCommitRollsBackOnWriteError(t *testing.T) {
	app, d := newDictionaryTestApp(t)
	id := setupBulkFunction(t, app, "BULK_ROLLBACK")
	addBulkField(t, app, id, "parameters", "FIRST_KEY")
	addBulkField(t, app, id, "parameters", "FAIL_KEY")
	if _, err := d.Exec(`
		CREATE OR REPLACE FUNCTION reject_fail_key() RETURNS trigger AS $$
		BEGIN
			IF NEW.name = 'FAIL_KEY' THEN RAISE EXCEPTION 'forced failure'; END IF;
			RETURN NEW;
		END $$ LANGUAGE plpgsql;
		CREATE TRIGGER reject_fail_key BEFORE INSERT ON script_key_audits FOR EACH ROW EXECUTE FUNCTION reject_fail_key();
	`); err != nil {
		t.Fatal(err)
	}
	resp, out := postJSON(t, app, "/api/mcp-readiness/script-keys/bulk", `{"function_ids":[`+id+`],"scope":"line","audited_by":"integration tester","reviewed_keys":[{"function_id":`+id+`,"kind":"parameter","name":"FIRST_KEY"},{"function_id":`+id+`,"kind":"parameter","name":"FAIL_KEY"}]}`)
	if resp.StatusCode != 500 {
		t.Fatalf("forced write error: %d %s", resp.StatusCode, out)
	}
	var count int
	d.QueryRow(`SELECT COUNT(*) FROM script_key_audits WHERE function_name='BULK_ROLLBACK'`).Scan(&count)
	if count != 0 {
		t.Fatalf("partial writes survived rollback: %d", count)
	}
}
