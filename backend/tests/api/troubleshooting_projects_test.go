package api_test

// Operator-only PostgreSQL regressions. Do not execute on the Windows workstation.
import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestTroubleshootingProjectsAssignmentsAndAtomicValidation(t *testing.T) {
	app, d := newLinksTestApp(t)
	for _, label := range []string{"Alpha", "Beta"} {
		res, body := postJSON(t, app, "/api/troubleshooting/projects", fmt.Sprintf(`{"label":%q}`, label))
		if res.StatusCode != 201 {
			t.Fatalf("create project: %d %s", res.StatusCode, body)
		}
	}
	payload := func(title, keys string) string {
		return fmt.Sprintf(`{"title":%q,"category":"connection","project_keys":%s,"symptom":"ERRCODE:104 must stay","steps":[{"title":"Original","instruction":"Keep it"}]}`, title, keys)
	}
	res, created := postJSON(t, app, "/api/troubleshooting", payload("Assigned", `["beta","alpha","beta"]`))
	if res.StatusCode != 201 || !strings.Contains(created, `"project_keys":["alpha","beta"]`) {
		t.Fatalf("create assignment: %d %s", res.StatusCode, created)
	}
	var guide struct{ ID int64 }
	if err := json.Unmarshal([]byte(created), &guide); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/troubleshooting/%d", guide.ID)
	var stepID int64
	if err := d.QueryRow(`SELECT id FROM troubleshooting_steps WHERE guide_id=$1`, guide.ID).Scan(&stepID); err != nil {
		t.Fatal(err)
	}
	res, body := doJSON(t, app, "PUT", path, payload("Must not persist", `["alpha","unknown"]`))
	if res.StatusCode != 400 || !strings.Contains(body, `"project_keys"`) {
		t.Fatalf("unknown project: %d %s", res.StatusCode, body)
	}
	_, after := doRequest(t, app, "GET", path)
	if created != after {
		t.Fatalf("unknown project partially wrote guide/steps/assignments:\nbefore %s\nafter %s", created, after)
	}
	status, body := uploadGuideTransferBytes(t, app, "commit", "guides.json", fmt.Appendf(nil, `{"guides":[%s,{"id":%d,"title":"Must not persist","category":"connection","project_keys":["unknown"],"symptom":"Changed","steps":[{"title":"Changed","instruction":"Changed"}]}]}`, payload("Must not create", `[]`), guide.ID))
	if status != 422 || !strings.Contains(body, "unknown project key") {
		t.Fatalf("unknown import project: %d %s", status, body)
	}
	var leaked int64
	if err := d.QueryRow(`SELECT count(*) FROM troubleshooting_guides WHERE title='Must not create'`).Scan(&leaked); err != nil || leaked != 0 {
		t.Fatalf("import partially committed: %d %v", leaked, err)
	}
	_, after = doRequest(t, app, "GET", path)
	if after != created {
		t.Fatalf("import changed existing guide: %s", after)
	}
	res, body = doJSON(t, app, "PUT", "/api/troubleshooting/projects/alpha", `{"label":"Renamed Alpha","key":"wrong","built_in":true}`)
	if res.StatusCode != 200 || !strings.Contains(body, `"key":"alpha"`) || !strings.Contains(body, `"guide_count":1`) {
		t.Fatalf("project rename: %d %s", res.StatusCode, body)
	}
	res, body = postJSON(t, app, "/api/troubleshooting/projects/reorder", `{"key":"alpha","with_key":"beta"}`)
	if res.StatusCode != 200 {
		t.Fatalf("project reorder: %d %s", res.StatusCode, body)
	}
	res, body = doRequest(t, app, "DELETE", "/api/troubleshooting/projects/alpha")
	if res.StatusCode != 204 {
		t.Fatalf("delete assigned project: %d %s", res.StatusCode, body)
	}
	res, body = doRequest(t, app, "GET", path)
	if res.StatusCode != 200 || !strings.Contains(body, `"project_keys":["beta"]`) || !strings.Contains(body, "ERRCODE:104 must stay") {
		t.Fatalf("project deletion removed guide: %d %s", res.StatusCode, body)
	}
	var afterStep int64
	if err := d.QueryRow(`SELECT id FROM troubleshooting_steps WHERE guide_id=$1`, guide.ID).Scan(&afterStep); err != nil || afterStep != stepID {
		t.Fatalf("deletion changed steps: %d %v", afterStep, err)
	}
	res, body = doJSON(t, app, "PUT", path, payload("Cleared", `[]`))
	if res.StatusCode != 200 || !strings.Contains(body, `"project_keys":[]`) {
		t.Fatalf("remove assignment: %d %s", res.StatusCode, body)
	}
	res, body = doJSON(t, app, "PUT", path, payload("Reassigned", `["beta"]`))
	if res.StatusCode != 200 || !strings.Contains(body, `"project_keys":["beta"]`) {
		t.Fatalf("add assignment: %d %s", res.StatusCode, body)
	}
	res, body = doRequest(t, app, "DELETE", path)
	if res.StatusCode != 204 {
		t.Fatalf("delete guide: %d %s", res.StatusCode, body)
	}
	if err := d.QueryRow(`SELECT count(*) FROM troubleshooting_guide_projects WHERE guide_id=$1`, guide.ID).Scan(&leaked); err != nil || leaked != 0 {
		t.Fatalf("orphan assignments: %d %v", leaked, err)
	}
}

func TestTroubleshootingGroupsCompleteAndIsolated(t *testing.T) {
	app, d := newLinksTestApp(t)
	for _, stmt := range []string{
		`DELETE FROM troubleshooting_guides`,
		`INSERT INTO troubleshooting_projects(key,label,sort_order) VALUES('alpha','Alpha',1),('beta','Beta',2)`,
		`INSERT INTO troubleshooting_guides(title,category,device_name,function_name,symptom,created_at,updated_at)
		 SELECT CASE WHEN n=1 THEN 'needle' ELSE 'Sibling '||n END,'connection','','SAME','Symptom','','' FROM generate_series(1,205) n`,
		`INSERT INTO troubleshooting_guide_projects(guide_id,project_key)
		 SELECT id,CASE WHEN title='needle' THEN 'alpha' ELSE 'beta' END FROM troubleshooting_guides`,
		`INSERT INTO troubleshooting_guides(title,category,device_name,function_name,symptom,created_at,updated_at) VALUES
		 ('Other device','connection','SSH','SAME','needle','',''),
		 ('Other category','execution','','SAME','needle','',''),
		 ('Other function','connection','','OTHER','needle','','')`,
	} {
		if _, err := d.Exec(stmt); err != nil {
			t.Fatal(err)
		}

	}
	res, body := doRequest(t, app, "GET", "/api/troubleshooting/groups?search=needle&page_size=1")
	var groups struct {
		Items []struct {
			DeviceName   string `json:"device_name"`
			FunctionName string `json:"function_name"`
			Category     string
			ProjectKeys  []string `json:"project_keys"`
			GuideCount   int64    `json:"guide_count"`
		}
		Total    int64
		Page     int64
		PageSize int64 `json:"page_size"`
	}
	if err := json.Unmarshal([]byte(body), &groups); err != nil || res.StatusCode != 200 || groups.Total != 4 || len(groups.Items) != 1 || groups.PageSize != 1 {
		t.Fatalf("group pagination: %d %s (%v)", res.StatusCode, body, err)
	}
	res, body = doRequest(t, app, "GET", "/api/troubleshooting/groups?search=needle&device=&category=connection")
	if err := json.Unmarshal([]byte(body), &groups); err != nil || res.StatusCode != 200 || groups.Total != 2 {
		t.Fatalf("Global filter: %d %s (%v)", res.StatusCode, body, err)
	}
	found := false
	for _, g := range groups.Items {
		if g.FunctionName == "SAME" {
			found = true
			if g.DeviceName != "" || g.Category != "connection" || g.GuideCount != 205 || strings.Join(g.ProjectKeys, ",") != "alpha,beta" {
				t.Fatalf("search truncated group count/union: %+v", g)
			}
		}
	}
	if !found {
		t.Fatalf("group missing: %s", body)
	}
	res, body = doRequest(t, app, "GET", "/api/troubleshooting/groups/guides?device=&function_name=SAME&category=connection&page_size=1")
	var guides struct {
		Items []struct {
			ID          int64
			DeviceName  string `json:"device_name"`
			Category    string
			ProjectKeys []string `json:"project_keys"`
		}
	}
	if err := json.Unmarshal([]byte(body), &guides); err != nil || res.StatusCode != 200 || len(guides.Items) != 205 {
		t.Fatalf("complete group: %d len %d (%v)", res.StatusCode, len(guides.Items), err)
	}
	for _, g := range guides.Items {
		if g.DeviceName != "" || g.Category != "connection" || g.ProjectKeys == nil {
			t.Fatalf("cross-group guide: %+v", g)
		}
	}
	res, body = doRequest(t, app, "GET", fmt.Sprintf("/api/troubleshooting/%d/related", guides.Items[0].ID))
	if err := json.Unmarshal([]byte(body), &guides); err != nil || res.StatusCode != 200 || len(guides.Items) != 204 {
		t.Fatalf("isolated related guides: %d len %d (%v)", res.StatusCode, len(guides.Items), err)
	}
	for _, g := range guides.Items {
		if g.DeviceName != "" || g.Category != "connection" {
			t.Fatalf("cross-group related guide: %+v", g)
		}
	}
	res, body = doRequest(t, app, "GET", "/api/troubleshooting/groups?search=needle&device=&category=connection&page=2&page_size=1")
	if err := json.Unmarshal([]byte(body), &groups); err != nil || res.StatusCode != 200 || groups.Total != 2 || len(groups.Items) != 1 || groups.Items[0].FunctionName != "SAME" {
		t.Fatalf("stable next page: %d %s (%v)", res.StatusCode, body, err)
	}
}

func TestTroubleshootingProjectTransfersAcrossFormats(t *testing.T) {
	app, d := newLinksTestApp(t)
	for _, label := range []string{"Alpha", "Beta"} {
		if res, body := postJSON(t, app, "/api/troubleshooting/projects", fmt.Sprintf(`{"label":%q}`, label)); res.StatusCode != 201 {
			t.Fatalf("create project: %d %s", res.StatusCode, body)
		}
	}
	res, body := postJSON(t, app, "/api/troubleshooting", `{"title":"Project roundtrip","category":"connection","project_keys":["beta","alpha"],"symptom":"ERRCODE:104","steps":[{"title":"First","instruction":"First\n\nKeep text"},{"title":"Second","instruction":"Then second"}]}`)
	if res.StatusCode != 201 {
		t.Fatalf("create guide: %d %s", res.StatusCode, body)
	}
	var guide struct{ ID int64 }
	if err := json.Unmarshal([]byte(body), &guide); err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"json", "xlsx"} {
		res, export := postJSON(t, app, "/api/troubleshooting/export", fmt.Sprintf(`{"format":%q,"ids":[%d]}`, format, guide.ID))
		if res.StatusCode != 200 {
			t.Fatalf("%s export: %d %s", format, res.StatusCode, export)
		}
		for _, action := range []string{"preview", "commit"} {
			status, result := uploadGuideTransferBytes(t, app, action, "guides."+format, []byte(export))
			if status != 200 {
				t.Fatalf("%s %s: %d %s", format, action, status, result)
			}
		}
		res, result := doRequest(t, app, "GET", fmt.Sprintf("/api/troubleshooting/%d", guide.ID))
		if res.StatusCode != 200 || !strings.Contains(result, `"project_keys":["alpha","beta"]`) || !strings.Contains(result, `First\n\nKeep text`) {
			t.Fatalf("%s roundtrip lost assignments/text: %d %s", format, res.StatusCode, result)
		}
	}
	status, result := uploadGuideTransferBytes(t, app, "commit", "guides.json", fmt.Appendf(nil, `{"guides":[{"id":%d,"title":"Project roundtrip","category":"connection","symptom":"ERRCODE:104","steps":[{"title":"First","instruction":"First"}]}]}`, guide.ID))
	if status != 200 {
		t.Fatalf("optional projects import: %d %s", status, result)
	}
	var assignments int64
	if err := d.QueryRow(`SELECT count(*) FROM troubleshooting_guide_projects WHERE guide_id=$1`, guide.ID).Scan(&assignments); err != nil || assignments != 0 {
		t.Fatalf("omitted import projects did not clear assignments: %d %v", assignments, err)
	}
}
