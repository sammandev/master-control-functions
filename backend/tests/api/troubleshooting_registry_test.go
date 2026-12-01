package api_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

type registryItem struct {
	Key        string `json:"key"`
	Label      string `json:"label"`
	SortOrder  int64  `json:"sort_order"`
	BuiltIn    bool   `json:"built_in"`
	Tone       string `json:"tone"`
	GuideCount *int64 `json:"guide_count"`
}

type registryList struct {
	Items []registryItem `json:"items"`
}

func registryItems(t *testing.T, body string) []registryItem {
	t.Helper()
	var out registryList
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("decode registry list: %v (%s)", err, body)
	}
	return out.Items
}

func registryItemByKey(t *testing.T, items []registryItem, key string) registryItem {
	t.Helper()
	for _, item := range items {
		if item.Key == key {
			return item
		}
	}
	t.Fatalf("registry key %q not found in %+v", key, items)
	return registryItem{}
}

func TestTroubleshootingRegistryValidationAndKeyGeneration(t *testing.T) {
	app, _ := newLinksTestApp(t)

	for _, tc := range []struct {
		name    string
		path    string
		payload string
		field   string
	}{
		{name: "blank category", path: "/api/troubleshooting/categories", payload: `{"label":"   "}`, field: "label"},
		{name: "too long category", path: "/api/troubleshooting/categories", payload: fmt.Sprintf(`{"label":%q}`, strings.Repeat("x", 65)), field: "label"},
		{name: "duplicate category", path: "/api/troubleshooting/categories", payload: `{"label":"dut connection & setup"}`, field: "label"},
		{name: "blank project", path: "/api/troubleshooting/projects", payload: `{"label":"   "}`, field: "label"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resp, body := postJSON(t, app, tc.path, tc.payload)
			if resp.StatusCode != 422 {
				t.Fatalf("status = %d, want 422 (%s)", resp.StatusCode, body)
			}
			if !strings.Contains(body, `"`+tc.field+`"`) {
				t.Fatalf("missing %q field error: %s", tc.field, body)
			}
		})
	}

	resp, emptyDescriptionBody := postJSON(t, app, "/api/troubleshooting/categories", `{"label":"No Description Category"}`)
	if resp.StatusCode != 201 {
		t.Fatalf("create with optional description: %d (%s)", resp.StatusCode, emptyDescriptionBody)
	}

	resp, defaultProjectBody := postJSON(t, app, "/api/troubleshooting/projects", `{"label":"Default Project"}`)
	if resp.StatusCode != 201 {
		t.Fatalf("create project: %d (%s)", resp.StatusCode, defaultProjectBody)
	}
	if !strings.Contains(defaultProjectBody, `"key":"default-project"`) {
		t.Fatalf("project key missing: %s", defaultProjectBody)
	}

	resp, firstBody := postJSON(t, app, "/api/troubleshooting/categories", `{"label":"Foo Bar"}`)
	if resp.StatusCode != 201 {
		t.Fatalf("create first colliding key: %d (%s)", resp.StatusCode, firstBody)
	}
	resp, secondBody := postJSON(t, app, "/api/troubleshooting/categories", `{"label":"Foo-Bar"}`)
	if resp.StatusCode != 201 {
		t.Fatalf("create second colliding key: %d (%s)", resp.StatusCode, secondBody)
	}
	if !strings.Contains(firstBody, `"key":"foo-bar"`) || !strings.Contains(secondBody, `"key":"foo-bar-2"`) {
		t.Fatalf("collision keys not suffixed: first=%s second=%s", firstBody, secondBody)
	}

	for _, tc := range []struct{ path, payload string }{
		{path: "/api/troubleshooting/categories/foo-bar", payload: `{"label":"Foo Bar","sort_order":-1}`},
		{path: "/api/troubleshooting/categories/foo-bar", payload: `{"label":"Foo Bar","sort_order":0}`},
		{path: "/api/troubleshooting/projects/default-project", payload: `{"sort_order":0}`},
	} {
		resp, body := doJSON(t, app, "PUT", tc.path, tc.payload)
		if resp.StatusCode != 422 || !strings.Contains(body, `"sort_order"`) {
			t.Fatalf("invalid update order for %s: %d (%s)", tc.path, resp.StatusCode, body)
		}
	}
}

func TestTroubleshootingRegistryListIncludesCountsAndStableUpdates(t *testing.T) {
	app, _ := newLinksTestApp(t)

	resp, categoryBody := doRequest(t, app, "GET", "/api/troubleshooting/categories")
	if resp.StatusCode != 200 {
		t.Fatalf("list categories: %d (%s)", resp.StatusCode, categoryBody)
	}
	categories := registryItems(t, categoryBody)
	measurement := registryItemByKey(t, categories, "measurement")
	if measurement.GuideCount == nil || *measurement.GuideCount == 0 {
		t.Fatalf("measurement guide_count should include seeded guides: %+v", measurement)
	}
	for i := 1; i < len(categories); i++ {
		if categories[i-1].SortOrder > categories[i].SortOrder ||
			(categories[i-1].SortOrder == categories[i].SortOrder && strings.ToLower(categories[i-1].Label) > strings.ToLower(categories[i].Label)) {
			t.Fatalf("categories not ordered by sort_order, label: %+v", categories)
		}
	}

	resp, projectBody := postJSON(t, app, "/api/troubleshooting/projects", `{"label":"API Project"}`)
	if resp.StatusCode != 201 {
		t.Fatalf("create project: %d (%s)", resp.StatusCode, projectBody)
	}
	resp, guideBody := postJSON(t, app, "/api/troubleshooting", `{"title":"Assigned guide","category":"connection","project_keys":["api-project"],"symptom":"Failure","steps":[{"title":"Check","instruction":"Inspect"}]}`)
	if resp.StatusCode != 201 {
		t.Fatalf("create assigned guide: %d (%s)", resp.StatusCode, guideBody)
	}
	resp, projectBody = doRequest(t, app, "GET", "/api/troubleshooting/projects")
	if resp.StatusCode != 200 {
		t.Fatalf("list projects: %d (%s)", resp.StatusCode, projectBody)
	}
	projects := registryItems(t, projectBody)
	if project := registryItemByKey(t, projects, "api-project"); project.GuideCount == nil || *project.GuideCount != 1 {
		t.Fatalf("project guide_count should be 1: %s", projectBody)
	}

	resp, updatedBody := doJSON(t, app, "PUT", "/api/troubleshooting/projects/api-project", `{"label":"Renamed Project","sort_order":1,"key":"renamed","built_in":true}`)
	if resp.StatusCode != 200 {
		t.Fatalf("update project: %d (%s)", resp.StatusCode, updatedBody)
	}
	if !strings.Contains(updatedBody, `"key":"api-project"`) || !strings.Contains(updatedBody, `"built_in":false`) {
		t.Fatalf("update changed stable fields: %s", updatedBody)
	}
}

func TestTroubleshootingRegistryDeleteValidationAndAtomicReassignment(t *testing.T) {
	app, d := newLinksTestApp(t)
	resp, categoryBody := postJSON(t, app, "/api/troubleshooting/categories", `{"label":"API Fixture Category"}`)
	if resp.StatusCode != 201 {
		t.Fatalf("create category: %d (%s)", resp.StatusCode, categoryBody)
	}
	resp, projectBody := postJSON(t, app, "/api/troubleshooting/projects", `{"label":"API Fixture Project"}`)
	if resp.StatusCode != 201 {
		t.Fatalf("create project: %d (%s)", resp.StatusCode, projectBody)
	}

	guide := `{
		"title":"Registry Transaction Fixture","category":"api-fixture-category","project_keys":["api-fixture-project"],
		"device_name":"WIFI_TEST","symptom":"Fixture symptom","steps":[{"title":"Inspect","instruction":"Inspect it"}]
	}`
	resp, guideBody := postJSON(t, app, "/api/troubleshooting", guide)
	if resp.StatusCode != 201 {
		t.Fatalf("create guide: %d (%s)", resp.StatusCode, guideBody)
	}
	var createdGuide struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal([]byte(guideBody), &createdGuide); err != nil {
		t.Fatalf("decode guide: %v (%s)", err, guideBody)
	}

	for _, tc := range []struct{ path, field string }{
		{path: "/api/troubleshooting/categories/connection?reassign_to=measurement", field: "key"},
		{path: "/api/troubleshooting/categories/api-fixture-category", field: "reassign_to"},
		{path: "/api/troubleshooting/categories/api-fixture-category?reassign_to=api-fixture-category", field: "reassign_to"},
		{path: "/api/troubleshooting/categories/api-fixture-category?reassign_to=api-fixture-project", field: "reassign_to"},
		{path: "/api/troubleshooting/categories/api-fixture-category?reassign_to=missing", field: "reassign_to"},
	} {
		resp, body := doRequest(t, app, "DELETE", tc.path)
		if resp.StatusCode != 422 || !strings.Contains(body, `"`+tc.field+`"`) {
			t.Fatalf("delete %s = %d, want 422 field %s (%s)", tc.path, resp.StatusCode, tc.field, body)
		}
	}

	resp, body := doRequest(t, app, "DELETE", "/api/troubleshooting/categories/api-fixture-category?reassign_to=measurement")
	if resp.StatusCode != 204 {
		t.Fatalf("successful category reassignment: %d (%s)", resp.StatusCode, body)
	}
	resp, body = doRequest(t, app, "GET", fmt.Sprintf("/api/troubleshooting/%d", createdGuide.ID))
	if resp.StatusCode != 200 || !strings.Contains(body, `"category":"measurement"`) {
		t.Fatalf("guide category not reassigned: %d (%s)", resp.StatusCode, body)
	}

	resp, body = postJSON(t, app, "/api/troubleshooting/categories", `{"label":"Rollback Category"}`)
	if resp.StatusCode != 201 {
		t.Fatalf("create rollback category: %d (%s)", resp.StatusCode, body)
	}
	resp, body = doJSON(t, app, "PUT", fmt.Sprintf("/api/troubleshooting/%d", createdGuide.ID), `{"title":"Registry Transaction Fixture","category":"rollback-category","project_keys":["api-fixture-project"],"device_name":"WIFI_TEST","symptom":"Fixture symptom","steps":[{"title":"Inspect","instruction":"Inspect it"}]}`)
	if resp.StatusCode != 200 {
		t.Fatalf("assign rollback category: %d (%s)", resp.StatusCode, body)
	}
	if _, err := d.Exec(`CREATE FUNCTION fail_troubleshooting_reassignment() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF OLD.category = 'rollback-category' THEN RAISE EXCEPTION 'forced reassignment failure'; END IF;
  RETURN NEW;
END
$$`); err != nil {
		t.Fatalf("create rollback trigger function: %v", err)
	}
	if _, err := d.Exec(`CREATE TRIGGER fail_troubleshooting_reassignment_trigger
BEFORE UPDATE OF category ON troubleshooting_guides
FOR EACH ROW EXECUTE FUNCTION fail_troubleshooting_reassignment()`); err != nil {
		t.Fatalf("create rollback trigger: %v", err)
	}
	resp, body = doRequest(t, app, "DELETE", "/api/troubleshooting/categories/rollback-category?reassign_to=measurement")
	if resp.StatusCode != 500 {
		t.Fatalf("forced reassignment failure: %d (%s)", resp.StatusCode, body)
	}
	resp, categoryList := doRequest(t, app, "GET", "/api/troubleshooting/categories")
	if resp.StatusCode != 200 {
		t.Fatalf("list categories after rollback: %d (%s)", resp.StatusCode, categoryList)
	}
	_ = registryItemByKey(t, registryItems(t, categoryList), "rollback-category")
	resp, body = doRequest(t, app, "GET", fmt.Sprintf("/api/troubleshooting/%d", createdGuide.ID))
	if resp.StatusCode != 200 || !strings.Contains(body, `"category":"rollback-category"`) || !strings.Contains(body, `"project_keys":["api-fixture-project"]`) {
		t.Fatalf("guide changed after rollback: %d (%s)", resp.StatusCode, body)
	}
}

func TestTroubleshootingRegistryReorderRollsBackBothRows(t *testing.T) {
	app, d := newLinksTestApp(t)

	originalOrders := map[string]int64{}
	rows, err := d.Query(`SELECT key, sort_order FROM troubleshooting_categories WHERE key IN ('connection', 'execution')`)
	if err != nil {
		t.Fatalf("read category orders: %v", err)
	}
	for rows.Next() {
		var key string
		var order int64
		if err := rows.Scan(&key, &order); err != nil {
			t.Fatalf("scan category order: %v", err)
		}
		originalOrders[key] = order
	}
	if err := rows.Close(); err != nil {
		t.Fatalf("close category order rows: %v", err)
	}

	if _, err := d.Exec(`CREATE FUNCTION fail_troubleshooting_reorder() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF NEW.key = 'execution' THEN RAISE EXCEPTION 'forced reorder failure'; END IF;
  RETURN NEW;
END
$$`); err != nil {
		t.Fatalf("create reorder trigger function: %v", err)
	}
	if _, err := d.Exec(`CREATE TRIGGER fail_troubleshooting_reorder_trigger
BEFORE UPDATE OF sort_order ON troubleshooting_categories
FOR EACH ROW EXECUTE FUNCTION fail_troubleshooting_reorder()`); err != nil {
		t.Fatalf("create reorder trigger: %v", err)
	}

	resp, body := postJSON(t, app, "/api/troubleshooting/categories/reorder", `{"key":"connection","with_key":"execution"}`)
	if resp.StatusCode != 500 {
		t.Fatalf("forced reorder failure = %d, want 500 (%s)", resp.StatusCode, body)
	}
	for key, want := range originalOrders {
		var got int64
		if err := d.QueryRow(`SELECT sort_order FROM troubleshooting_categories WHERE key = $1`, key).Scan(&got); err != nil {
			t.Fatalf("read %s after rollback: %v", key, err)
		}
		if got != want {
			t.Fatalf("%s sort_order = %d after rollback, want %d", key, got, want)
		}
	}
}

func TestTroubleshootingRegistryConcurrentSlugAllocation(t *testing.T) {
	app, _ := newLinksTestApp(t)

	start := make(chan struct{})
	results := make(chan registryItem, 2)
	errors := make(chan error, 2)
	for _, label := range []string{"Concurrent Collision", "Concurrent-Collision"} {
		label := label
		go func() {
			<-start
			resp, body := postJSON(t, app, "/api/troubleshooting/categories", fmt.Sprintf(`{"label":%q}`, label))
			if resp.StatusCode != 201 {
				errors <- fmt.Errorf("create %q: %d (%s)", label, resp.StatusCode, body)
				return
			}
			var item registryItem
			if err := json.Unmarshal([]byte(body), &item); err != nil {
				errors <- fmt.Errorf("decode %q: %w (%s)", label, err, body)
				return
			}
			results <- item
		}()
	}
	close(start)

	keys := map[string]bool{}
	for range 2 {
		select {
		case err := <-errors:
			t.Fatal(err)
		case item := <-results:
			if len(item.Key) > 64 {
				t.Fatalf("key %q exceeds 64 bytes", item.Key)
			}
			keys[item.Key] = true
		}
	}
	if !keys["concurrent-collision"] || !keys["concurrent-collision-2"] {
		t.Fatalf("concurrent keys = %v, want base and -2 suffix", keys)
	}
}

func TestTroubleshootingGuideRegistryValidationPrecedesWrites(t *testing.T) {
	app, _ := newLinksTestApp(t)
	resp, body := postJSON(t, app, "/api/troubleshooting", `{
		"title":"Unknown Registry Keys","category":"not-a-category","project_keys":["not-a-project"],
		"device_name":"WIFI_TEST","symptom":"symptom",
		"steps":[{"title":"Check","instruction":"Check it"}]
	}`)
	if resp.StatusCode != 400 || !strings.Contains(body, `"category"`) || !strings.Contains(body, `"project_keys"`) {
		t.Fatalf("unknown registry validation: %d (%s)", resp.StatusCode, body)
	}

	resp, body = postJSON(t, app, "/api/troubleshooting", `{
		"title":"Registry Preservation","category":"connection","project_keys":[],
		"device_name":"WIFI_TEST","symptom":"known symptom",
		"steps":[{"title":"Original Step","instruction":"Keep this step"}]
	}`)
	if resp.StatusCode != 201 {
		t.Fatalf("create guide for update validation: %d (%s)", resp.StatusCode, body)
	}
	var created struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal([]byte(body), &created); err != nil {
		t.Fatalf("decode created guide: %v (%s)", err, body)
	}
	resp, body = doJSON(t, app, "PUT", fmt.Sprintf("/api/troubleshooting/%d", created.ID), `{
		"title":"Should Not Persist","category":"not-a-category","project_keys":["not-a-project"],
		"device_name":"WIFI_TEST","symptom":"new symptom",
		"steps":[{"title":"Replacement Step","instruction":"Do not write this"}]
	}`)
	if resp.StatusCode != 400 {
		t.Fatalf("unknown registry update validation: %d (%s)", resp.StatusCode, body)
	}
	resp, body = doRequest(t, app, "GET", fmt.Sprintf("/api/troubleshooting/%d", created.ID))
	if resp.StatusCode != 200 || !strings.Contains(body, `"title":"Registry Preservation"`) || !strings.Contains(body, `"Original Step"`) {
		t.Fatalf("guide changed after invalid registry update: %d (%s)", resp.StatusCode, body)
	}
}
