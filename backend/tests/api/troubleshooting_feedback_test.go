package api_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestTroubleshootingFeedback(t *testing.T) {
	app, db := newLinksTestApp(t)
	var tableName string
	if err := db.QueryRow(`SELECT tablename FROM pg_tables WHERE tablename='troubleshooting_feedback'`).Scan(&tableName); err != nil {
		t.Fatalf("feedback table missing: %v", err)
	}
	guide := createdID(t, app, "/api/troubleshooting", `{"title":"Feedback fixture","category":"connection","symptom":"Signal lost","steps":[{"title":"Inspect","instruction":"Check cable"}]}`)
	path := fmt.Sprintf("/api/troubleshooting/%d/feedback", guide)

	resp, body := postJSON(t, app, path, `{"note":"missing boolean"}`)
	if resp.StatusCode != 422 || !strings.Contains(body, `"helpful"`) {
		t.Fatalf("missing helpful: %d %s", resp.StatusCode, body)
	}
	resp, body = postJSON(t, app, fmt.Sprintf("/api/troubleshooting/%d/feedback", 99999999), `{"helpful":true}`)
	if resp.StatusCode != 404 {
		t.Fatalf("unknown guide: %d %s", resp.StatusCode, body)
	}
	resp, body = postJSON(t, app, path, `{"helpful":true,"note":"`+strings.Repeat("x", 501)+`"}`)
	if resp.StatusCode != 422 || !strings.Contains(body, `"note"`) {
		t.Fatalf("long note: %d %s", resp.StatusCode, body)
	}
	for _, payload := range []string{`{"helpful":true,"note":"  precise fix  "}`, `{"helpful":true}`, `{"helpful":false}`} {
		resp, body = postJSON(t, app, path, payload)
		if resp.StatusCode != 201 {
			t.Fatalf("submit %s: %d %s", payload, resp.StatusCode, body)
		}
	}
	var counts struct {
		HelpfulCount    int64 `json:"helpful_count"`
		NotHelpfulCount int64 `json:"not_helpful_count"`
	}
	if err := json.Unmarshal([]byte(body), &counts); err != nil || counts.HelpfulCount != 2 || counts.NotHelpfulCount != 1 {
		t.Fatalf("aggregate counts: %s err=%v counts=%+v", body, err, counts)
	}
	var stored string
	if err := db.QueryRow(`SELECT note FROM troubleshooting_feedback WHERE guide_id=$1 ORDER BY id LIMIT 1`, guide).Scan(&stored); err != nil || stored != "precise fix" {
		t.Fatalf("trimmed note %q err=%v", stored, err)
	}
	resp, body = doRequest(t, app, "GET", fmt.Sprintf("/api/troubleshooting/%d", guide))
	if resp.StatusCode != 200 || !strings.Contains(body, `"feedback":{"helpful_count":2,"not_helpful_count":1}`) {
		t.Fatalf("detail feedback: %d %s", resp.StatusCode, body)
	}
}
