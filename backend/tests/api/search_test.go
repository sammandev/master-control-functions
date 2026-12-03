package api_test

import (
	"database/sql"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
)

type searchHitJSON struct {
	Type         string `json:"type"`
	ID           any    `json:"id"`
	Title        string `json:"title"`
	Subtitle     string `json:"subtitle"`
	Device       string `json:"device"`
	FunctionID   *int64 `json:"function_id"`
	Href         string `json:"href"`
	Snippet      string `json:"snippet"`
	MatchedField string `json:"matched_field"`
	Rank         int    `json:"rank"`
}

type searchJSON struct {
	Query  string `json:"query"`
	Groups []struct {
		Type  string          `json:"type"`
		Label string          `json:"label"`
		Total int64           `json:"total"`
		Items []searchHitJSON `json:"items"`
	} `json:"groups"`
}

func search(t *testing.T, app *fiber.App, query string) searchJSON {
	t.Helper()
	resp, body := doRequest(t, app, "GET", "/api/search?"+query)
	if resp.StatusCode != 200 {
		t.Fatalf("search %s: %d (body: %s)", query, resp.StatusCode, body)
	}
	var out searchJSON
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("decode search: %v (body: %s)", err, body)
	}
	return out
}

func createdID(t *testing.T, app *fiber.App, path, body string) int64 {
	t.Helper()
	resp, result := postJSON(t, app, path, body)
	if resp.StatusCode != 201 {
		t.Fatalf("seed %s: %d (body: %s)", path, resp.StatusCode, result)
	}
	var created struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal([]byte(result), &created); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return created.ID
}

func seedSequence(t *testing.T, d *sql.DB, name string) int64 {
	t.Helper()
	var id int64
	if err := d.QueryRow(`INSERT INTO sequences (name, created_at, updated_at) VALUES ($1, $2, $2) RETURNING id`,
		name, "2026-11-30T00:00:00Z").Scan(&id); err != nil {
		t.Fatalf("seed sequence %q: %v", name, err)
	}
	return id
}

func TestSearchAllTypes(t *testing.T) {
	app, d := newLinksTestApp(t)
	fn := createdID(t, app, "/api/functions", `{"source":"DLL","interface":"ZEBRA_DEV","name":"ZEBRA_FN"}`)
	fnBase := "/api/functions/" + itoa(fn)
	var params []int64
	for _, name := range []string{"A_ZEBRA", "ZEBRA_LEVEL", "ZEBRA"} {
		params = append(params, createdID(t, app, fnBase+"/parameters", `{"name":"`+name+`","type":"string"}`))
	}
	crit := createdID(t, app, fnBase+"/criteria", `{"name":"ZEBRA_LIMIT","type":"string"}`)
	ex := createdID(t, app, fnBase+"/examples", `{"script":"DLLZEBRA_DEV|ZEBRA_FN|A=1","meaning":"m"}`)
	seq := seedSequence(t, d, "zebra sequence")
	guide := createdID(t, app, "/api/troubleshooting", `{"title":"Zebra drift","category":"measurement","severity":"warning","device_name":"ZEBRA_DEV",
		"symptom":"fails","steps":[{"title":"Check","instruction":"Look"}]}`)
	review := seedReviewItem(t, d, "parameter", "orphan", "ZEBRA_ORPHAN", parameterPayload("string", ""))
	discarded := seedReviewItem(t, d, "parameter", "orphan", "ZEBRA_GONE", parameterPayload("string", ""))
	if resp, body := postJSON(t, app, "/api/review/discard", `{"ids":[`+itoa(discarded)+`]}`); resp.StatusCode != 200 {
		t.Fatalf("discard: %d (body: %s)", resp.StatusCode, body)
	}

	if got := search(t, app, "q=%20%20"); got.Query != "" || len(got.Groups) != 0 {
		t.Fatalf("blank query: %+v", got)
	}

	got := search(t, app, "q=zebra&limit=2")
	if got.Query != "zebra" {
		t.Fatalf("query echo: %q", got.Query)
	}
	dev := "/devices/ZEBRA_DEV?function=" + itoa(fn)
	want := []struct {
		typ   string
		total int64
		first searchHitJSON
	}{
		{"device", 1, searchHitJSON{Title: "ZEBRA_DEV", Href: "/devices/ZEBRA_DEV"}},
		{"function", 1, searchHitJSON{Title: "ZEBRA_FN", Href: dev}},
		{"parameter", 3, searchHitJSON{Title: "ZEBRA", Href: dev + "&tab=parameters&field=" + itoa(params[2])}},
		{"criterion", 1, searchHitJSON{Title: "ZEBRA_LIMIT", Href: dev + "&tab=criteria&field=" + itoa(crit)}},
		{"example", 1, searchHitJSON{Title: "DLLZEBRA_DEV|ZEBRA_FN|A=1", Href: dev + "&tab=examples&example=" + itoa(ex)}},
		{"sequence", 1, searchHitJSON{Title: "zebra sequence", Href: "/sequences/" + itoa(seq)}},
		{"troubleshooting", 1, searchHitJSON{Title: "Zebra drift", Href: "/troubleshooting?guide=" + itoa(guide)}},
		{"review", 1, searchHitJSON{Title: "ZEBRA_ORPHAN", Href: "/review?item=" + itoa(review)}},
	}
	if len(got.Groups) != len(want) {
		t.Fatalf("groups = %+v", got.Groups)
	}
	for i, w := range want {
		g := got.Groups[i]
		if g.Type != w.typ || g.Total != w.total || len(g.Items) == 0 {
			t.Fatalf("group %d = %+v, want type %s total %d", i, g, w.typ, w.total)
		}
		if first := g.Items[0]; first.Type != w.typ || first.Title != w.first.Title || first.Href != w.first.Href {
			t.Fatalf("%s first hit = %+v, want %+v", w.typ, first, w.first)
		}
	}
	// limit=2 caps items while total stays the true count; exact, then prefix.
	if p := got.Groups[2].Items; len(p) != 2 || p[1].Title != "ZEBRA_LEVEL" || p[0].FunctionID == nil || *p[0].FunctionID != fn {
		t.Fatalf("parameter items: %+v", p)
	}
}

func TestSearchSnippetsAndTypes(t *testing.T) {
	app, _ := newLinksTestApp(t)
	term := "unusually_specific_failure_phrase"
	finalTerm := "unusually_specific_resolution_phrase"
	rootCause := strings.Repeat("context before ", 20) + term + strings.Repeat(" context after", 20)
	finalSolution := strings.Repeat("resolution before ", 20) + finalTerm + strings.Repeat(" resolution after", 20)
	payload := `{"title":"Plain guide","category":"connection","symptom":"ordinary symptom","root_cause":` + strconv.Quote(rootCause) + `,"final_solution":` + strconv.Quote(finalSolution) + `,"steps":[{"title":"Check","instruction":"Look"}]}`
	guide := createdID(t, app, "/api/troubleshooting", payload)
	got := search(t, app, "q="+term+"&types=troubleshooting")
	if len(got.Groups) != 1 || got.Groups[0].Type != "troubleshooting" || len(got.Groups[0].Items) == 0 {
		t.Fatalf("troubleshooting-only search: %+v", got.Groups)
	}
	hit := got.Groups[0].Items[0]
	if hit.Href != "/troubleshooting?guide="+itoa(guide) || hit.MatchedField != "root_cause" || hit.Rank != 3 {
		t.Fatalf("hit metadata: %+v", hit)
	}
	if !strings.Contains(hit.Snippet, term) || !strings.HasPrefix(hit.Snippet, "…") || !strings.HasSuffix(hit.Snippet, "…") {
		t.Fatalf("centered root-cause snippet: %+v", hit)
	}
	finalGot := search(t, app, "q="+finalTerm+"&types=troubleshooting")
	if len(finalGot.Groups) != 1 || len(finalGot.Groups[0].Items) == 0 {
		t.Fatalf("final-solution search: %+v", finalGot.Groups)
	}
	finalHit := finalGot.Groups[0].Items[0]
	if finalHit.Href != "/troubleshooting?guide="+itoa(guide) || finalHit.MatchedField != "final_solution" || finalHit.Rank != 3 {
		t.Fatalf("final-solution hit metadata: %+v", finalHit)
	}
	if !strings.Contains(finalHit.Snippet, finalTerm) {
		t.Fatalf("final-solution snippet: %+v", finalHit)
	}
	filtered := search(t, app, "q="+term+"&types=device,function")
	for _, group := range filtered.Groups {
		if group.Type == "troubleshooting" {
			t.Fatalf("troubleshooting returned despite type filter: %+v", filtered.Groups)
		}
	}
	literal := search(t, app, "q="+url.QueryEscape("100%")+"&types=troubleshooting")
	for _, group := range literal.Groups {
		for _, item := range group.Items {
			if strings.Contains(strings.ToLower(item.Snippet), "100x") {
				t.Fatalf("percent behaved as wildcard: %+v", item)
			}
		}
	}
	resp, body := doRequest(t, app, "GET", "/api/search?q=x&types=unknown")
	if resp.StatusCode != 422 || !strings.Contains(body, `"types"`) {
		t.Fatalf("unknown type validation: %d %s", resp.StatusCode, body)
	}
}

// Review focus 5: %, _ and \ are matched literally, never as wildcards.
func TestSearchLiteralWildcards(t *testing.T) {
	app, d := newLinksTestApp(t)
	needle := seedSequence(t, d, `rate 50%_a\b`)
	// As LIKE patterns every term below would also match the decoy.
	seedSequence(t, d, "rate 50Xyab")

	for _, term := range []string{`50%_a`, `%_a\b`, `a\b`, `50%_a\b`} {
		got := search(t, app, "q="+url.QueryEscape(term))
		var seqs int
		for _, g := range got.Groups {
			if g.Type != "sequence" {
				continue
			}
			seqs++
			if g.Total != 1 || len(g.Items) != 1 || g.Items[0].Href != "/sequences/"+itoa(needle) {
				t.Fatalf("search %q: %+v", term, g)
			}
		}
		if seqs != 1 {
			t.Fatalf("search %q: no sequence group in %+v", term, got.Groups)
		}
	}
}
