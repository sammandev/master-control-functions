package api_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestTroubleshootingScopeTagsPersistAndFilter(t *testing.T) {
	app, _ := newLinksTestApp(t)
	payload := `{"title":"Multiple scopes","symptom":"Timeout","final_solution":"Legacy text","scope_tags":{"device_names":["WIFI_TEST","SECONDARY_DEVICE"],"function_names":["CHECK_RX","SECONDARY_FUNCTION"],"category_keys":["connection","measurement"]},"steps":[{"title":"Retry","instruction":"Reconnect"}]}`
	resp, body := postJSON(t, app, "/api/troubleshooting", payload)
	if resp.StatusCode != 201 {
		t.Fatalf("create: %d %s", resp.StatusCode, body)
	}
	var created struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal([]byte(body), &created); err != nil || created.ID == 0 {
		t.Fatalf("invalid created guide: %v %s", err, body)
	}
	path := fmt.Sprintf("/api/troubleshooting/%d", created.ID)
	resp, body = doRequest(t, app, "GET", path)
	if resp.StatusCode != 200 || !strings.Contains(body, `"function_names":["CHECK_RX","SECONDARY_FUNCTION"]`) {
		t.Fatalf("read saved selections: %d %s", resp.StatusCode, body)
	}
	for _, endpoint := range []string{"/api/troubleshooting", "/api/troubleshooting/groups"} {
		resp, body = doRequest(t, app, "GET", endpoint+"?device=SECONDARY_DEVICE&category=measurement&search=SECONDARY_FUNCTION")
		if resp.StatusCode != 200 || !strings.Contains(body, `"total":1`) || !strings.Contains(body, `"device_name":"WIFI_TEST"`) {
			t.Fatalf("filter %s: %d %s", endpoint, resp.StatusCode, body)
		}
	}
	update := strings.Replace(payload, "SECONDARY_FUNCTION", "OTHER_FUNCTION", 1)
	resp, body = doJSON(t, app, "PUT", path, update)
	if resp.StatusCode != 200 || !strings.Contains(body, `"function_names":["CHECK_RX","OTHER_FUNCTION"]`) || !strings.Contains(body, `"final_solution":"Legacy text"`) {
		t.Fatalf("update selections: %d %s", resp.StatusCode, body)
	}
}

func TestTroubleshootingCRUDAndMultiSolutionPerGroup(t *testing.T) {
	app, _ := newLinksTestApp(t)

	resp, body := doRequest(t, app, "GET", "/api/troubleshooting?search=TX_MULTI_VERIFICATION")
	if resp.StatusCode != 200 {
		t.Fatalf("list by function: %d (%s)", resp.StatusCode, body)
	}
	if !strings.Contains(body, `"total":2`) {
		t.Fatalf("expected 2 seeded guides for TX_MULTI_VERIFICATION, got: %s", body)
	}

	payload1 := `{
		"title": "TX_MULTI_VERIFICATION Fails on 6GHz Due to Regulatory Country Code",
		"category": "measurement",
		"project_keys": [],
		"device_name": "wifi_test",
		"function_name": "TX_MULTI_VERIFICATION",
		"symptom": "6GHz channels return -40 dBm while 2.4GHz and 5GHz pass.",
		"root_cause": "DUT country code in nvram locks 6GHz band transmit chains.",
		"final_solution": "Set the regulatory country code before initializing the DUT.",
		"steps": [
			{
				"title": "Set regulatory country code before DUT_INITIALIZE",
				"instruction": "Configure country code in RD_SETTING.ini so 6GHz channels are unlocked.",
				"script_snippet": "BUILT-IN:SSH,SENDSTR_AND_WAITSTR,wl country US,*V:SSH-PROMPT#,,5000,NEXT,FAIL",
				"verification": "wl channels includes 6GHz UNII-5 frequencies."
			}
		]
	}`
	resp, createdBody := postJSON(t, app, "/api/troubleshooting", payload1)
	if resp.StatusCode != 201 {
		t.Fatalf("create guide: %d (%s)", resp.StatusCode, createdBody)
	}
	if !strings.Contains(createdBody, `"device_name":"WIFI_TEST"`) {
		t.Fatalf("expected normalized WIFI_TEST device_name: %s", createdBody)
	}
	if !strings.Contains(createdBody, `"final_solution":"Set the regulatory country code before initializing the DUT."`) {
		t.Fatalf("expected final_solution in created guide: %s", createdBody)
	}

	resp, listBody := doRequest(t, app, "GET", "/api/troubleshooting?search=TX_MULTI_VERIFICATION")
	if resp.StatusCode != 200 || !strings.Contains(listBody, `"total":3`) {
		t.Fatalf("expected 3 guides for TX_MULTI_VERIFICATION, got %d (%s)", resp.StatusCode, listBody)
	}
	var list struct {
		Items []struct {
			RelatedCount int `json:"related_count"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(listBody), &list); err != nil {
		t.Fatalf("decode list: %v (%s)", err, listBody)
	}
	if len(list.Items) != 3 {
		t.Fatalf("expected 3 items, got %d (%s)", len(list.Items), listBody)
	}
	for i, item := range list.Items {
		if item.RelatedCount != 2 {
			t.Fatalf("item %d related_count = %d, want 2 (%s)", i, item.RelatedCount, listBody)
		}
	}

	resp, finalSolutionListBody := doRequest(t, app, "GET", "/api/troubleshooting?search=before%20initializing")
	if resp.StatusCode != 200 || !strings.Contains(finalSolutionListBody, `"total":1`) || !strings.Contains(finalSolutionListBody, `"final_solution":"Set the regulatory country code before initializing the DUT."`) {
		t.Fatalf("expected final-solution list search to return the created guide, got %d (%s)", resp.StatusCode, finalSolutionListBody)
	}

	var created struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal([]byte(createdBody), &created); err != nil {
		t.Fatalf("decode created guide: %v (%s)", err, createdBody)
	}
	updatePayload := `{
		"title":"Updated 6GHz troubleshooting guide",
		"category":"measurement",
		"project_keys":[],
		"device_name":"WIFI_TEST",
		"function_name":"TX_MULTI_VERIFICATION",
		"symptom":"Updated symptom",
		"root_cause":"Updated root cause",
		"final_solution":"Updated final solution",
		"steps":[{"title":"Replacement step","instruction":"Run the replacement procedure","script_snippet":"[WIFI]\nCOUNTRY=US","verification":"Country includes 6GHz"}]
	}`
	resp, updatedBody := doJSON(t, app, "PUT", fmt.Sprintf("/api/troubleshooting/%d", created.ID), updatePayload)
	if resp.StatusCode != 200 {
		t.Fatalf("update guide: %d (%s)", resp.StatusCode, updatedBody)
	}
	for _, want := range []string{`"title":"Updated 6GHz troubleshooting guide"`, `"project_keys":[]`, `"final_solution":"Updated final solution"`, `"Replacement step"`} {
		if !strings.Contains(updatedBody, want) {
			t.Fatalf("updated guide missing %s: %s", want, updatedBody)
		}
	}
	if strings.Contains(updatedBody, "Set regulatory country code") {
		t.Fatalf("old steps survived replacement update: %s", updatedBody)
	}

	resp, deletedBody := doRequest(t, app, "DELETE", fmt.Sprintf("/api/troubleshooting/%d", created.ID))
	if resp.StatusCode != 204 {
		t.Fatalf("delete guide: %d (%s)", resp.StatusCode, deletedBody)
	}
	resp, missingBody := doRequest(t, app, "GET", fmt.Sprintf("/api/troubleshooting/%d", created.ID))
	if resp.StatusCode != 404 {
		t.Fatalf("deleted guide still readable: %d (%s)", resp.StatusCode, missingBody)
	}
}

func TestTroubleshootingGuideMarkdownEndpoint(t *testing.T) {
	app, _ := newLinksTestApp(t)
	payload := `{"title":"Markdown export fixture","description":"Operator summary","category":"connection","device_name":"WIFI_TEST","function_name":"TX_MULTI_VERIFICATION","symptom":"**Signal lost**","root_cause":"Cable mismatch","final_solution":"Replaced the mismatched cable","steps":[{"title":"Inspect","instruction":"Check cable","script_snippet":"LINE 1\n  INDENTED","verification":"Link returns"}]}`
	resp, body := postJSON(t, app, "/api/troubleshooting", payload)
	if resp.StatusCode != 201 {
		t.Fatalf("create: %d %s", resp.StatusCode, body)
	}
	var created struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal([]byte(body), &created); err != nil {
		t.Fatal(err)
	}
	resp, body = doRequest(t, app, "GET", fmt.Sprintf("/api/troubleshooting/%d/markdown", created.ID))
	if resp.StatusCode != 200 {
		t.Fatalf("markdown status: %d %s", resp.StatusCode, body)
	}
	if got := resp.Header.Get("Content-Type"); got != "text/markdown; charset=utf-8" {
		t.Fatalf("content type = %q", got)
	}
	for _, want := range []string{"# Markdown export fixture", "Operator summary", "## Observed Symptom", "**Signal lost**", "```text\nLINE 1\n  INDENTED\n```", "**Expected verification:**"} {
		if !strings.Contains(body, want) {
			t.Errorf("markdown missing %q:\n%s", want, body)
		}
	}
	resp, body = doRequest(t, app, "GET", "/api/troubleshooting/99999999/markdown")
	if resp.StatusCode != 404 {
		t.Fatalf("unknown guide status: %d %s", resp.StatusCode, body)
	}
}

func TestTroubleshootingUpdateWithoutDescriptionPreservesExistingValue(t *testing.T) {
	app, _ := newLinksTestApp(t)
	payload := `{"title":"Description fixture","description":"Keep this operator summary","category":"connection","symptom":"Signal lost","steps":[{"title":"Inspect","instruction":"Check cable"}]}`
	resp, body := postJSON(t, app, "/api/troubleshooting", payload)
	if resp.StatusCode != 201 {
		t.Fatalf("create: %d %s", resp.StatusCode, body)
	}
	var created struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal([]byte(body), &created); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/troubleshooting/%d", created.ID)
	legacyEditorPayload := `{"title":"Description fixture edited","category":"connection","symptom":"Signal lost","steps":[{"title":"Inspect","instruction":"Check cable"}]}`
	resp, body = doJSON(t, app, "PUT", path, legacyEditorPayload)
	if resp.StatusCode != 200 {
		t.Fatalf("legacy update: %d %s", resp.StatusCode, body)
	}
	if !strings.Contains(body, `"description":"Keep this operator summary"`) {
		t.Fatalf("legacy editor erased description: %s", body)
	}
	clearPayload := `{"title":"Description fixture edited","description":"","category":"connection","symptom":"Signal lost","steps":[{"title":"Inspect","instruction":"Check cable"}]}`
	resp, body = doJSON(t, app, "PUT", path, clearPayload)
	if resp.StatusCode != 200 {
		t.Fatalf("clear update: %d %s", resp.StatusCode, body)
	}
	if !strings.Contains(body, `"description":""`) {
		t.Fatalf("explicit empty description did not clear: %s", body)
	}
}

func TestTroubleshootingRelatedEndpointReturnsMoreThanOneHundredSiblings(t *testing.T) {
	app, d := newLinksTestApp(t)

	const insertedGuides = 102
	for i := 0; i < insertedGuides; i++ {
		_, err := d.Exec(`INSERT INTO troubleshooting_guides
			(title, category, device_name, function_name, symptom, root_cause, final_solution, created_at, updated_at)
			VALUES ($1, 'measurement', '', 'BULK_RELATED', $2, '', '', '2026-11-19T00:00:00Z', '2026-11-19T00:00:00Z')`,
			fmt.Sprintf("Bulk sibling %03d", i), fmt.Sprintf("Symptom %03d", i))
		if err != nil {
			t.Fatalf("seed sibling %d: %v", i, err)
		}
	}

	var sourceID int64
	if err := d.QueryRow(`SELECT id FROM troubleshooting_guides WHERE function_name = 'BULK_RELATED' ORDER BY id LIMIT 1`).Scan(&sourceID); err != nil {
		t.Fatalf("find source guide: %v", err)
	}
	resp, body := doRequest(t, app, "GET", fmt.Sprintf("/api/troubleshooting/%d/related", sourceID))
	if resp.StatusCode != 200 {
		t.Fatalf("related endpoint: %d (%s)", resp.StatusCode, body)
	}
	var result struct {
		Items []json.RawMessage `json:"items"`
		Total int               `json:"total"`
	}
	if err := json.Unmarshal([]byte(body), &result); err != nil {
		t.Fatalf("decode related response: %v", err)
	}
	wantSiblings := insertedGuides - 1
	if result.Total != wantSiblings || len(result.Items) != wantSiblings {
		t.Fatalf("related result = total %d, items %d; want %d excluding source", result.Total, len(result.Items), wantSiblings)
	}
}

func TestTroubleshootingDevicesIncludeImportedDeviceNames(t *testing.T) {
	app, _ := newLinksTestApp(t)
	guide := `{"guides":[{"title":"Bench guide","category":"connection","project_keys":[],"device_name":"imported_bench","symptom":"Signal lost","steps":[{"title":"Reset","instruction":"Restart"}]}]}`
	if status, body := uploadGuideTransferBytes(t, app, "commit", "guides.json", []byte(guide)); status != 200 {
		t.Fatalf("import guide: %d %s", status, body)
	}
	if _, body := doRequest(t, app, "GET", "/api/devices"); strings.Contains(body, `"device_name":"IMPORTED_BENCH"`) {
		t.Fatalf("fixture Device must not be in the Device catalog: %s", body)
	}
	resp, body := doRequest(t, app, "GET", "/api/troubleshooting/devices")
	if resp.StatusCode != 200 {
		t.Fatalf("list troubleshooting devices: %d %s", resp.StatusCode, body)
	}
	var got struct {
		Items []string `json:"items"`
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("decode devices: %v (%s)", err, body)
	}
	// Migration 0009 seeds guides on SSH, WIFI_TEST and the blank (Global) scope.
	if want := []string{"IMPORTED_BENCH", "SSH", "WIFI_TEST"}; strings.Join(got.Items, ",") != strings.Join(want, ",") {
		t.Fatalf("devices = %v, want %v", got.Items, want)
	}
}
