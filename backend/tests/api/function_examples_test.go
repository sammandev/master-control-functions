package api_test

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestFunctionExampleCRUD(t *testing.T) {
	app, _ := newLinksTestApp(t)
	seedTwoFunctions(t, app)
	base := "/api/functions/1/examples"

	type exampleJSON struct {
		ID           int64             `json:"id"`
		FunctionID   int64             `json:"function_id"`
		Script       string            `json:"script"`
		Meaning      string            `json:"meaning"`
		ScriptIssues []json.RawMessage `json:"script_issues"`
	}
	type pageJSON struct {
		Items    []exampleJSON `json:"items"`
		Total    int64         `json:"total"`
		Page     int           `json:"page"`
		PageSize int           `json:"page_size"`
	}

	var ids []int64
	for _, script := range []string{"DLLWIFI_TEST|OWN_A|A=1", "DLLWIFI_TEST|OWN_A|A=2", "DLLWIFI_TEST|OWN_A|A=3"} {
		resp, body := postJSON(t, app, base, `{"script":"`+script+`","meaning":"m"}`)
		if resp.StatusCode != 201 {
			t.Fatalf("create %s: %d (body: %s)", script, resp.StatusCode, body)
		}
		var e exampleJSON
		if err := json.Unmarshal([]byte(body), &e); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if e.FunctionID != 1 || e.Script != script || e.ScriptIssues == nil {
			t.Fatalf("created example: %+v (body: %s)", e, body)
		}
		ids = append(ids, e.ID)
	}

	resp, body := doRequest(t, app, "GET", base+"?page=2&page_size=2")
	if resp.StatusCode != 200 {
		t.Fatalf("list: %d (body: %s)", resp.StatusCode, body)
	}
	var page pageJSON
	if err := json.Unmarshal([]byte(body), &page); err != nil {
		t.Fatalf("decode page: %v", err)
	}
	if page.Total != 3 || page.Page != 2 || page.PageSize != 2 || len(page.Items) != 1 {
		t.Fatalf("page: %+v", page)
	}

	if resp, body := postJSON(t, app, base, `{"script":"DLLWIFI_TEST|OWN_A|A=1","meaning":"dup"}`); resp.StatusCode != 409 ||
		!strings.Contains(body, "already exists on this function") {
		t.Fatalf("duplicate: %d (body: %s)", resp.StatusCode, body)
	}
	// The same script may be an Example of another Function.
	if resp, body := postJSON(t, app, "/api/functions/2/examples", `{"script":"DLLWIFI_TEST|OWN_A|A=1"}`); resp.StatusCode != 201 {
		t.Fatalf("same script on function 2: %d (body: %s)", resp.StatusCode, body)
	}
	if resp, body := postJSON(t, app, base, `{"script":"  ","meaning":"x"}`); resp.StatusCode != 422 ||
		!strings.Contains(body, `"script"`) {
		t.Fatalf("empty script: %d (body: %s)", resp.StatusCode, body)
	}

	target := base + "/" + itoa(ids[0])
	if resp, body := doJSON(t, app, "PUT", target, `{"script":"DLLWIFI_TEST|OWN_A|A=9","meaning":"edited"}`); resp.StatusCode != 200 ||
		!strings.Contains(body, `"meaning":"edited"`) {
		t.Fatalf("update: %d (body: %s)", resp.StatusCode, body)
	}
	if resp, body := doJSON(t, app, "PUT", "/api/functions/2/examples/"+itoa(ids[0]), `{"script":"x"}`); resp.StatusCode != 404 {
		t.Fatalf("cross-function update: %d (body: %s)", resp.StatusCode, body)
	}
	if resp, body := doRequest(t, app, "GET", "/api/functions/99/examples"); resp.StatusCode != 404 ||
		!strings.Contains(body, "function not found") {
		t.Fatalf("unknown function: %d (body: %s)", resp.StatusCode, body)
	}

	if resp, body := doRequest(t, app, "DELETE", target); resp.StatusCode != 204 {
		t.Fatalf("delete: %d (body: %s)", resp.StatusCode, body)
	}
	if resp, _ := doRequest(t, app, "DELETE", target); resp.StatusCode != 404 {
		t.Fatalf("second delete: %d", resp.StatusCode)
	}
	resp, body = doRequest(t, app, "GET", base)
	if resp.StatusCode != 200 || !strings.Contains(body, `"total":2`) {
		t.Fatalf("list after delete: %d (body: %s)", resp.StatusCode, body)
	}
}
