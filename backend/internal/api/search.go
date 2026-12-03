package api

import (
	"context"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v3"

	"webprogfndb/internal/store"
)

// Application-wide search for the header command palette. Each type is
// matched as a case-insensitive literal substring; groups carry the true
// match total and up to `limit` ranked items with a ready frontend href.

const (
	searchDefaultLimit = 8
	searchMaxLimit     = 20
	// searchCandidates caps the rows fetched per type before Go ranking;
	// SQL already orders exact and prefix title matches first.
	searchCandidates = 50
	searchSnippetLen = 120
)

type searchHit struct {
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

type searchGroup struct {
	Type  string      `json:"type"`
	Label string      `json:"label"`
	Total int64       `json:"total"`
	Items []searchHit `json:"items"`
}

func registerSearchRoutes(app *fiber.App, q *store.Queries) {
	app.Get("/api/search", searchHandler(q))
}

func searchLimit(raw string) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < 1 {
		return searchDefaultLimit
	}
	return min(n, searchMaxLimit)
}

// rankHit orders a hit by how its title matches the term: 0 exact,
// 1 prefix, 2 substring, 3 matched on another field only.
func rankHit(title, q string) int {
	t, term := strings.ToLower(title), strings.ToLower(strings.TrimSpace(q))
	switch {
	case t == term:
		return 0
	case strings.HasPrefix(t, term):
		return 1
	case strings.Contains(t, term):
		return 2
	default:
		return 3
	}
}

// rankHits sorts by rank then title (stable, so equal titles keep the
// query order) and keeps the first limit hits.
func rankHits(hits []searchHit, q string, limit int) []searchHit {
	for i := range hits {
		hits[i].Rank = rankHit(hits[i].Title, q)
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].Rank != hits[j].Rank {
			return hits[i].Rank < hits[j].Rank
		}
		return strings.ToLower(hits[i].Title) < strings.ToLower(hits[j].Title)
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits
}

// deviceSegment mirrors the frontend devicePath: the blank device is the
// reserved "_global" segment, everything else is percent-encoded.
func deviceSegment(name string) string {
	if name == "" {
		return globalDeviceSegment
	}
	return strings.ReplaceAll(url.QueryEscape(name), "+", "%20")
}

func deviceHrefFor(name string) string { return "/devices/" + deviceSegment(name) }

func functionHref(device string, functionID int64) string {
	return deviceHrefFor(device) + "?function=" + strconv.FormatInt(functionID, 10)
}

// fieldHref deep-links a parameter or criterion; tab is "parameters" or "criteria".
func fieldHref(device string, functionID int64, tab string, fieldID int64) string {
	return functionHref(device, functionID) + "&tab=" + tab + "&field=" + strconv.FormatInt(fieldID, 10)
}

func exampleHref(device string, functionID, exampleID int64) string {
	return functionHref(device, functionID) + "&tab=examples&example=" + strconv.FormatInt(exampleID, 10)
}

func sequenceHref(id int64) string { return "/sequences/" + strconv.FormatInt(id, 10) }

func troubleshootingHref(id int64) string {
	return "/troubleshooting?guide=" + strconv.FormatInt(id, 10)
}

func reviewHref(id int64) string { return "/review?item=" + strconv.FormatInt(id, 10) }

// snippet collapses whitespace and truncates long text for a subtitle.
func snippet(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > searchSnippetLen {
		return string(r[:searchSnippetLen-1]) + "…"
	}
	return s
}

// snippetAround returns a whitespace-collapsed excerpt centered on the first
// case-insensitive literal occurrence of term. Ellipses mark truncated edges.
func snippetAround(text, term string, maxRunes int) (string, bool) {
	collapsed := strings.Join(strings.Fields(text), " ")
	needle := strings.TrimSpace(term)
	if collapsed == "" || needle == "" || maxRunes < 1 {
		return "", false
	}
	byteIndex := strings.Index(strings.ToLower(collapsed), strings.ToLower(needle))
	if byteIndex < 0 {
		return "", false
	}
	runes := []rune(collapsed)
	if len(runes) <= maxRunes {
		return collapsed, true
	}
	matchIndex := len([]rune(collapsed[:byteIndex]))
	matchRunes := len([]rune(needle))
	room := maxRunes - matchRunes
	if room < 0 {
		room = 0
	}
	start := matchIndex - room/2
	maxStart := len(runes) - maxRunes
	if start < 0 {
		start = 0
	}
	if start > maxStart {
		start = maxStart
	}
	end := start + maxRunes
	out := string(runes[start:end])
	if start > 0 {
		out = "…" + out
	}
	if end < len(runes) {
		out += "…"
	}
	return out, true
}

type searchTextField struct {
	name string
	text string
}

func populateSearchSnippet(hit *searchHit, term string, fields ...searchTextField) {
	for _, field := range fields {
		if excerpt, ok := snippetAround(field.text, term, searchSnippetLen); ok {
			hit.Snippet = excerpt
			hit.MatchedField = field.name
			return
		}
	}
	for _, field := range fields {
		if field.text != "" {
			hit.Snippet = snippet(field.text)
			hit.MatchedField = field.name
			return
		}
	}
}

var validSearchTypes = map[string]bool{
	"device": true, "function": true, "parameter": true, "criterion": true,
	"example": true, "sequence": true, "troubleshooting": true, "review": true,
}

func parseSearchTypes(raw string) (map[string]bool, error) {
	selected := map[string]bool{}
	if strings.TrimSpace(raw) == "" {
		return selected, nil
	}
	for _, part := range strings.Split(raw, ",") {
		typ := strings.TrimSpace(part)
		if !validSearchTypes[typ] {
			return nil, errInvalidSearchType
		}
		selected[typ] = true
	}
	return selected, nil
}

var errInvalidSearchType = errSearchType("invalid search type")

type errSearchType string

func (e errSearchType) Error() string { return string(e) }

func int64Ptr(v int64) *int64 { return &v }

type searchSource struct {
	typ, label string
	run        func(ctx context.Context, q *store.Queries, p string) ([]searchHit, int64, error)
}

var searchSources = []searchSource{
	{"device", "Devices", func(ctx context.Context, q *store.Queries, term string) ([]searchHit, int64, error) {
		rows, err := q.SearchDevices(ctx, store.SearchDevicesParams{Q: term, MaxRows: searchCandidates})
		hits, total := make([]searchHit, 0, len(rows)), int64(0)
		for _, r := range rows {
			total = r.Total
			hit := searchHit{Type: "device", ID: r.Name, Title: r.Name, Subtitle: r.Source,
				Device: r.Name, Href: deviceHrefFor(r.Name)}
			populateSearchSnippet(&hit, term, searchTextField{"name", r.Name}, searchTextField{"source", r.Source})
			hits = append(hits, hit)
		}
		return hits, total, err
	}},
	{"function", "Functions", func(ctx context.Context, q *store.Queries, term string) ([]searchHit, int64, error) {
		rows, err := q.SearchFunctions(ctx, store.SearchFunctionsParams{Q: term, MaxRows: searchCandidates})
		hits, total := make([]searchHit, 0, len(rows)), int64(0)
		for _, r := range rows {
			total = r.Total
			hit := searchHit{Type: "function", ID: r.ID, Title: r.Name, Subtitle: snippet(r.Description),
				Device: r.Interface, FunctionID: int64Ptr(r.ID), Href: functionHref(r.Interface, r.ID)}
			populateSearchSnippet(&hit, term, searchTextField{"name", r.Name}, searchTextField{"description", r.Description})
			hits = append(hits, hit)
		}
		return hits, total, err
	}},
	{"parameter", "Parameters", func(ctx context.Context, q *store.Queries, term string) ([]searchHit, int64, error) {
		rows, err := q.SearchFunctionParameters(ctx, store.SearchFunctionParametersParams{Q: term, MaxRows: searchCandidates})
		hits, total := make([]searchHit, 0, len(rows)), int64(0)
		for _, r := range rows {
			total = r.Total
			hit := searchHit{Type: "parameter", ID: r.ID, Title: r.Name, Subtitle: r.FunctionName,
				Device: r.Interface, FunctionID: int64Ptr(r.FunctionID),
				Href: fieldHref(r.Interface, r.FunctionID, "parameters", r.ID)}
			populateSearchSnippet(&hit, term, searchTextField{"name", r.Name}, searchTextField{"description", r.Description})
			hits = append(hits, hit)
		}
		return hits, total, err
	}},
	{"criterion", "Criteria", func(ctx context.Context, q *store.Queries, term string) ([]searchHit, int64, error) {
		rows, err := q.SearchFunctionCriteria(ctx, store.SearchFunctionCriteriaParams{Q: term, MaxRows: searchCandidates})
		hits, total := make([]searchHit, 0, len(rows)), int64(0)
		for _, r := range rows {
			total = r.Total
			hit := searchHit{Type: "criterion", ID: r.ID, Title: r.Name, Subtitle: r.FunctionName,
				Device: r.Interface, FunctionID: int64Ptr(r.FunctionID),
				Href: fieldHref(r.Interface, r.FunctionID, "criteria", r.ID)}
			populateSearchSnippet(&hit, term, searchTextField{"name", r.Name}, searchTextField{"description", r.Description})
			hits = append(hits, hit)
		}
		return hits, total, err
	}},
	{"example", "Examples", func(ctx context.Context, q *store.Queries, term string) ([]searchHit, int64, error) {
		rows, err := q.SearchFunctionExamples(ctx, store.SearchFunctionExamplesParams{Q: term, MaxRows: searchCandidates})
		hits, total := make([]searchHit, 0, len(rows)), int64(0)
		for _, r := range rows {
			total = r.Total
			hit := searchHit{Type: "example", ID: r.ID, Title: r.Script, Subtitle: r.FunctionName,
				Device: r.Interface, FunctionID: int64Ptr(r.FunctionID),
				Href: exampleHref(r.Interface, r.FunctionID, r.ID)}
			populateSearchSnippet(&hit, term, searchTextField{"script", r.Script}, searchTextField{"meaning", r.Meaning})
			hits = append(hits, hit)
		}
		return hits, total, err
	}},
	{"sequence", "Sequences", func(ctx context.Context, q *store.Queries, term string) ([]searchHit, int64, error) {
		rows, err := q.SearchSequences(ctx, store.SearchSequencesParams{Q: term, MaxRows: searchCandidates})
		hits, total := make([]searchHit, 0, len(rows)), int64(0)
		for _, r := range rows {
			total = r.Total
			hit := searchHit{Type: "sequence", ID: r.ID, Title: r.Name, Subtitle: snippet(r.Description),
				Href: sequenceHref(r.ID)}
			populateSearchSnippet(&hit, term, searchTextField{"name", r.Name}, searchTextField{"description", r.Description})
			hits = append(hits, hit)
		}
		return hits, total, err
	}},
	{"troubleshooting", "Troubleshooting", func(ctx context.Context, q *store.Queries, term string) ([]searchHit, int64, error) {
		rows, err := q.SearchTroubleshootingGuides(ctx, store.SearchTroubleshootingGuidesParams{Q: term, MaxRows: searchCandidates})
		hits, total := make([]searchHit, 0, len(rows)), int64(0)
		for _, r := range rows {
			total = r.Total
			hit := searchHit{Type: "troubleshooting", ID: r.ID, Title: r.Title, Subtitle: snippet(r.Symptom),
				Device: r.DeviceName, Href: troubleshootingHref(r.ID)}
			populateSearchSnippet(&hit, term, searchTextField{"title", r.Title}, searchTextField{"description", r.Description}, searchTextField{"symptom", r.Symptom}, searchTextField{"root_cause", r.RootCause}, searchTextField{"final_solution", r.FinalSolution})
			hits = append(hits, hit)
		}
		return hits, total, err
	}},
	{"review", "Review", func(ctx context.Context, q *store.Queries, term string) ([]searchHit, int64, error) {
		rows, err := q.SearchPendingReviewItems(ctx, store.SearchPendingReviewItemsParams{Q: term, MaxRows: searchCandidates})
		hits, total := make([]searchHit, 0, len(rows)), int64(0)
		for _, r := range rows {
			total = r.Total
			subtitle := r.Kind + " · " + r.Reason
			if r.FunctionName != "" {
				subtitle += " · " + r.FunctionName
			}
			hit := searchHit{Type: "review", ID: r.ID, Title: r.Name, Subtitle: subtitle,
				Device: r.DeviceName, Href: reviewHref(r.ID)}
			populateSearchSnippet(&hit, term, searchTextField{"name", r.Name}, searchTextField{"function_name", r.FunctionName}, searchTextField{"reason", r.Reason})
			hits = append(hits, hit)
		}
		return hits, total, err
	}},
}

// searchHandler serves GET /api/search?q=&limit=. Groups follow the fixed
// type order; types without a match are omitted.
func searchHandler(q *store.Queries) fiber.Handler {
	return func(c fiber.Ctx) error {
		term := strings.TrimSpace(c.Query("q"))
		groups := []searchGroup{}
		if term == "" {
			return c.JSON(fiber.Map{"query": "", "groups": groups})
		}
		limit := searchLimit(c.Query("limit"))
		selectedTypes, err := parseSearchTypes(c.Query("types"))
		if err != nil {
			return c.Status(fiber.StatusUnprocessableEntity).JSON(fiber.Map{
				"error":  "invalid search types",
				"fields": fiber.Map{"types": "unknown type"},
			})
		}
		for _, src := range searchSources {
			if len(selectedTypes) > 0 && !selectedTypes[src.typ] {
				continue
			}
			hits, total, err := src.run(c.Context(), q, term)
			if err != nil {
				return serverError(c, "search "+src.typ, err)
			}
			if total == 0 {
				continue
			}
			groups = append(groups, searchGroup{
				Type: src.typ, Label: src.label, Total: total, Items: rankHits(hits, term, limit),
			})
		}
		return c.JSON(fiber.Map{"query": term, "groups": groups})
	}
}
