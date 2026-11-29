package api_test

import (
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
)

// List-search % and _ regression: the term matches literally on every list
// endpoint, never as LIKE wildcards. Each endpoint gets a needle row whose
// searched text carries literal % and _ marks and a decoy row carrying
// neither; a % or _ search must return the needle and not the decoy.
//
// Fails on master for the likePattern endpoints (Examples, Sequences,
// Troubleshooting, dictionary definitions): % was stripped so a % search
// listed everything, and _ stayed a single-character wildcard.

// literalSearchCase is one endpoint's seed plus the needles/decoy markers.
type literalSearchCase struct {
	name       string
	seed       func(t *testing.T, app *fiber.App)
	listPath   string
	needleMark string
	decoyMark  string
	// mixedTerm is a URL-encoded search term combining wildcard characters
	// (%, _, or \\) that the needle's searched text contains literally.
	mixedTerm string
	// partialSeed adds a near-match row: it contains % but not _, so a
	// literal mixedTerm misses it while a _ wildcard would hit it. The
	// miss assertion for mixedTerm uses partialMark instead of decoyMark.
	partialSeed func(t *testing.T, app *fiber.App)
	partialMark string
}

// wantSearchHits asserts every row the search returns contains hit and not
// miss: the needle must be listed, the decoy must not.
func wantSearchHits(t *testing.T, app *fiber.App, listPath, search, hit, miss string) {
	t.Helper()
	resp, body := doRequest(t, app, "GET", listPath+"?search="+search)
	if resp.StatusCode != 200 {
		t.Fatalf("%s search=%s: status %d (body: %s)", listPath, search, resp.StatusCode, body)
	}
	if !strings.Contains(body, hit) {
		t.Fatalf("%s search=%s: missing %q (body: %s)", listPath, search, hit, body)
	}
	if strings.Contains(body, miss) {
		t.Fatalf("%s search=%s: matched %q literally (body: %s)", listPath, search, miss, body)
	}
}

func postOrFail(t *testing.T, app *fiber.App, path, body string) {
	t.Helper()
	if resp, b := postJSON(t, app, path, body); resp.StatusCode != 201 {
		t.Fatalf("seed %s %s: %d (body: %s)", path, body, resp.StatusCode, b)
	}
}

const literalStep = `{"function_source":"DLL","function_interface":"TELNET","function_name":"FN_A","parameters":{"FREQ":"10"},"criteria":{},"timeout_ms":"1000","flow":"NEXT","on_fail":"FAIL","device_name":"RACK1","note":""}`

func TestListSearchMatchesPercentAndUnderscoreLiterally(t *testing.T) {
	cases := []literalSearchCase{
		{
			name: "functions",
			seed: func(t *testing.T, app *fiber.App) {
				postOrFail(t, app, "/api/functions",
					`{"source":"DLL","interface":"TELNET","name":"LITNEEDLEFN","description":"rate is 100% of the DUT_load"}`)
				postOrFail(t, app, "/api/functions",
					`{"source":"DLL","interface":"TELNET","name":"LITDECOYFN","description":"plain text here"}`)
			},
			listPath:   "/api/functions",
			needleMark: "LITNEEDLEFN",
			decoyMark:  "LITDECOYFN",
			mixedTerm:  "0%25%20of%20the%20DUT_load",
			partialSeed: func(t *testing.T, app *fiber.App) {
				postOrFail(t, app, "/api/functions",
					`{"source":"DLL","interface":"TELNET","name":"LITPARTFN","description":"0% of the DUTXload"}`)
			},
			partialMark: "DUTXload",
		},
		{
			name: "examples",
			seed: func(t *testing.T, app *fiber.App) {
				postOrFail(t, app, "/api/functions",
					`{"source":"DLL","interface":"TELNET","name":"LITNEEDLEEX"}`)
				postOrFail(t, app, "/api/functions",
					`{"source":"DLL","interface":"TELNET","name":"LITDECOYEX"}`)
				postOrFail(t, app, "/api/examples",
					`{"function_source":"DLL","function_name":"LITNEEDLEEX","device_name":"","script":"DLLX|F|A=1","meaning":"rate is 100% of the DUT_load"}`)
				postOrFail(t, app, "/api/examples",
					`{"function_source":"DLL","function_name":"LITDECOYEX","device_name":"","script":"DLLX|G|B=2","meaning":"plain text here"}`)
			},
			listPath:   "/api/examples",
			needleMark: "DUT_load",
			decoyMark:  "LITDECOYEX",
			mixedTerm:  "0%25%20of%20the%20DUT_load",
			partialSeed: func(t *testing.T, app *fiber.App) {
				postOrFail(t, app, "/api/functions",
					`{"source":"DLL","interface":"TELNET","name":"LITPARTEX"}`)
				postOrFail(t, app, "/api/examples",
					`{"function_source":"DLL","function_name":"LITPARTEX","device_name":"","script":"DLLX|H|C=3","meaning":"0% of the DUTXload"}`)
			},
			partialMark: "DUTXload",
		},
		{
			name: "sequences",
			seed: func(t *testing.T, app *fiber.App) {
				seedSequenceFunctions(t, app)
				postOrFail(t, app, "/api/sequences",
					`{"name":"LITNEEDLE %_ SEQ","description":"d","steps":[`+literalStep+`]}`)
				postOrFail(t, app, "/api/sequences",
					`{"name":"LITDECOY SEQ","description":"d","steps":[`+literalStep+`]}`)
			},
			listPath:   "/api/sequences",
			needleMark: "LITNEEDLE",
			decoyMark:  "LITDECOY",
			mixedTerm:  "%25_",
			partialSeed: func(t *testing.T, app *fiber.App) {
				postOrFail(t, app, "/api/sequences",
					`{"name":"LITPARTIAL %X SEQ","description":"d","steps":[`+literalStep+`]}`)
			},
			partialMark: "LITPARTIAL",
		},
		{
			name: "troubleshooting",
			seed: func(t *testing.T, app *fiber.App) {
				postOrFail(t, app, "/api/troubleshooting", `{"title":"LITNEEDLE %_ guide","category":"measurement","severity":"critical","device_name":"wifi_test","function_name":"TX_MULTI_VERIFICATION","error_code":"ERRCODE:910","symptom":"plain text","root_cause":"plain text","steps":[{"title":"s","instruction":"i","script_snippet":"","verification":"v"}]}`)
				postOrFail(t, app, "/api/troubleshooting", `{"title":"LITDECOY guide","category":"measurement","severity":"critical","device_name":"wifi_test","function_name":"MAINFLOW","error_code":"ERRCODE:911","symptom":"plain text","root_cause":"plain text","steps":[{"title":"s","instruction":"i","script_snippet":"","verification":"v"}]}`)
			},
			listPath:   "/api/troubleshooting",
			needleMark: "LITNEEDLE",
			decoyMark:  "LITDECOY",
			mixedTerm:  "%25_",
			partialSeed: func(t *testing.T, app *fiber.App) {
				postOrFail(t, app, "/api/troubleshooting", `{"title":"LITPARTIAL %X guide","category":"measurement","severity":"critical","device_name":"wifi_test","function_name":"MAINFLOW","error_code":"ERRCODE:912","symptom":"plain text","root_cause":"plain text","steps":[{"title":"s","instruction":"i","script_snippet":"","verification":"v"}]}`)
			},
			partialMark: "LITPARTIAL",
		},
		{
			name: "parameter-definitions",
			seed: func(t *testing.T, app *fiber.App) {
				postOrFail(t, app, "/api/parameter-definitions",
					`{"name":"LITNEEDLE P","description":"rate is 100% of the DUT_load","type":"int","cardinality":"SINGLE"}`)
				postOrFail(t, app, "/api/parameter-definitions",
					`{"name":"LITDECOY P","description":"plain text here","type":"int","cardinality":"SINGLE"}`)
			},
			listPath:   "/api/parameter-definitions",
			needleMark: "LITNEEDLE",
			decoyMark:  "LITDECOY",
			mixedTerm:  "0%25%20of%20the%20DUT_load",
			partialSeed: func(t *testing.T, app *fiber.App) {
				postOrFail(t, app, "/api/parameter-definitions",
					`{"name":"LITPARTIAL P","description":"0% of the DUTXload","type":"int","cardinality":"SINGLE"}`)
			},
			partialMark: "DUTXload",
		},
		{
			name: "criteria-definitions",
			seed: func(t *testing.T, app *fiber.App) {
				postOrFail(t, app, "/api/criteria-definitions",
					`{"name":"LITNEEDLE C","description":"rate is 100% of the DUT_load","type":"int","cardinality":"SINGLE"}`)
				postOrFail(t, app, "/api/criteria-definitions",
					`{"name":"LITDECOY C","description":"plain text here","type":"int","cardinality":"SINGLE"}`)
			},
			listPath:   "/api/criteria-definitions",
			needleMark: "LITNEEDLE",
			decoyMark:  "LITDECOY",
			mixedTerm:  "0%25%20of%20the%20DUT_load",
			partialSeed: func(t *testing.T, app *fiber.App) {
				postOrFail(t, app, "/api/criteria-definitions",
					`{"name":"LITPARTIAL C","description":"0% of the DUTXload","type":"int","cardinality":"SINGLE"}`)
			},
			partialMark: "DUTXload",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app, _ := newLinksTestApp(t)
			tc.seed(t, app)
			if tc.partialSeed != nil {
				tc.partialSeed(t, app)
			}
			// A literal % term is only a match where a % appears; a literal _
			// only where an _ appears. Neither may widen the search.
			wantSearchHits(t, app, tc.listPath, "%25", tc.needleMark, tc.decoyMark)
			wantSearchHits(t, app, tc.listPath, "_", tc.needleMark, tc.decoyMark)
			// A term mixing wildcard characters is one literal substring match:
			// neither the decoy nor the near-match row (a _ wildcard would
			// hit it) may come back.
			wantSearchHits(t, app, tc.listPath, tc.mixedTerm, tc.needleMark, tc.decoyMark)
			wantSearchHits(t, app, tc.listPath, tc.mixedTerm, tc.needleMark, tc.partialMark)
		})
	}
}
