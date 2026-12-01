package api_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestTroubleshootingGuideDetailsAndLegacySnippetValidation(t *testing.T) {
	app, d := newLinksTestApp(t)
	payload := `{"title":"Details fixture","category":"connection","symptom":"Signal lost",
		"test_log_normal":"  RX timeout\nRetrying","test_log_debug":"[DBG] rx=0\n\tretry=1","notes":"Fixed in WIFI_TEST.dll\nsince 2.4",
		"steps":[{"title":"Inspect","instruction":"Check cable","script_snippet":"DLLIOT|RX_VERIFY_PER||criteria|100000|PASS|FAIL"}]}`
	response, body := postJSON(t, app, "/api/troubleshooting", payload)
	if response.StatusCode != 201 {
		t.Fatalf("create: %d %s", response.StatusCode, body)
	}
	var guide struct {
		ID            int64  `json:"id"`
		CreatedAt     string `json:"created_at"`
		UpdatedAt     string `json:"updated_at"`
		TestLogNormal string `json:"test_log_normal"`
		TestLogDebug  string `json:"test_log_debug"`
		Notes         string `json:"notes"`
	}
	if err := json.Unmarshal([]byte(body), &guide); err != nil {
		t.Fatal(err)
	}
	if guide.TestLogNormal != "  RX timeout\nRetrying" || guide.TestLogDebug != "[DBG] rx=0\n\tretry=1" || guide.Notes != "Fixed in WIFI_TEST.dll\nsince 2.4" || guide.CreatedAt == "" || guide.UpdatedAt == "" {
		t.Fatalf("guide details not preserved: %+v", guide)
	}
	if _, err := d.Exec(`UPDATE troubleshooting_steps SET script_snippet='[SSH]' WHERE guide_id=$1`, guide.ID); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/troubleshooting/%d", guide.ID)
	invalid := strings.Replace(payload, "DLLIOT|RX_VERIFY_PER||criteria|100000|PASS|FAIL", "[SSH]", 1)
	response, body = doJSON(t, app, "PUT", path, strings.Replace(invalid, "Details fixture", "Must not save", 1))
	if response.StatusCode != 422 || !strings.Contains(body, `"steps.0.script_snippet"`) || !strings.Contains(body, "line 1") {
		t.Fatalf("unchanged invalid snippet accepted: %d %s", response.StatusCode, body)
	}
	var title string
	if err := d.QueryRow(`SELECT title FROM troubleshooting_guides WHERE id=$1`, guide.ID).Scan(&title); err != nil || title != "Details fixture" {
		t.Fatalf("invalid update changed stored guide: %q %v", title, err)
	}
	clear := `{"title":"Details fixture","category":"connection","symptom":"Signal lost","test_log_normal":"","test_log_debug":"","notes":"","steps":[{"title":"Inspect","instruction":"Check cable","script_snippet":""}]}`
	response, body = doJSON(t, app, "PUT", path, clear)
	if response.StatusCode != 200 {
		t.Fatalf("clear: %d %s", response.StatusCode, body)
	}
	var updated = guide
	if err := json.Unmarshal([]byte(body), &updated); err != nil {
		t.Fatal(err)
	}
	if updated.CreatedAt != guide.CreatedAt || updated.TestLogNormal != "" || updated.TestLogDebug != "" || updated.Notes != "" {
		t.Fatalf("clear or creation date not preserved: %+v", updated)
	}
}
