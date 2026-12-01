package api_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
)

type fieldJSON struct {
	ID            int64   `json:"id"`
	FunctionID    int64   `json:"function_id"`
	Name          string  `json:"name"`
	Position      *int64  `json:"position"`
	Required      bool    `json:"required"`
	Type          string  `json:"type"`
	Unit          string  `json:"unit"`
	DefaultValue  *string `json:"default_value"`
	AllowedValues string  `json:"allowed_values"`
	Cardinality   string  `json:"cardinality"`
	ValuePattern  string  `json:"value_pattern"`
}

// seedTwoFunctions creates functions 1 and 2 on a fresh database.
func seedTwoFunctions(t *testing.T, app *fiber.App) {
	t.Helper()
	for _, name := range []string{"OWN_A", "OWN_B"} {
		resp, body := postJSON(t, app, "/api/functions",
			`{"source":"DLL","interface":"WIFI_TEST","name":"`+name+`"}`)
		if resp.StatusCode != 201 {
			t.Fatalf("seed %s: %d (body: %s)", name, resp.StatusCode, body)
		}
	}
}

func decodeField(t *testing.T, body string) fieldJSON {
	t.Helper()
	var f fieldJSON
	if err := json.Unmarshal([]byte(body), &f); err != nil {
		t.Fatalf("decode field: %v (body: %s)", err, body)
	}
	return f
}

func listFieldsOf(t *testing.T, app *fiber.App, target string) []fieldJSON {
	t.Helper()
	resp, body := doRequest(t, app, "GET", target)
	if resp.StatusCode != 200 {
		t.Fatalf("list %s: %d (body: %s)", target, resp.StatusCode, body)
	}
	var items []fieldJSON
	if err := json.Unmarshal(extractItems(t, body), &items); err != nil {
		t.Fatalf("decode items: %v (body: %s)", err, body)
	}
	return items
}

func TestFunctionParameterCRUD(t *testing.T) {
	for _, kind := range []string{"parameters", "criteria"} {
		t.Run(kind, func(t *testing.T) {
			app, _ := newLinksTestApp(t)
			seedTwoFunctions(t, app)
			base := "/api/functions/1/" + kind

			resp, body := postJSON(t, app, base,
				`{"name":"  ANT ","type":"int","allowed_values":"{1,2}","cardinality":"single","default_value":"1","required":true,"position":1}`)
			if resp.StatusCode != 201 {
				t.Fatalf("create: %d (body: %s)", resp.StatusCode, body)
			}
			created := decodeField(t, body)
			if created.Name != "ANT" || created.FunctionID != 1 || !created.Required ||
				created.Position == nil || *created.Position != 1 || created.Cardinality != "SINGLE" {
				t.Fatalf("created field: %+v", created)
			}

			if items := listFieldsOf(t, app, base); len(items) != 1 || items[0].ID != created.ID {
				t.Fatalf("list after create: %+v", items)
			}

			resp, body = postJSON(t, app, base, `{"name":"ANT","type":"int"}`)
			if resp.StatusCode != 409 || !strings.Contains(body, "ANT already exists on this function") {
				t.Fatalf("duplicate: %d (body: %s)", resp.StatusCode, body)
			}

			target := base + "/" + itoa(created.ID)
			resp, body = doJSON(t, app, "PUT", target,
				`{"name":"ANT","type":"int","allowed_values":"{1,2,3}","cardinality":"SINGLE","required":false}`)
			if resp.StatusCode != 200 {
				t.Fatalf("update: %d (body: %s)", resp.StatusCode, body)
			}
			if updated := decodeField(t, body); updated.AllowedValues != "{1,2,3}" || updated.Required || updated.Position != nil {
				t.Fatalf("updated field: %+v", updated)
			}

			// The same field id is not reachable through another Function.
			other := "/api/functions/2/" + kind + "/" + itoa(created.ID)
			if resp, body := doJSON(t, app, "PUT", other, `{"name":"ANT","type":"int"}`); resp.StatusCode != 404 {
				t.Fatalf("cross-function update: %d (body: %s)", resp.StatusCode, body)
			}
			if resp, body := doRequest(t, app, "DELETE", other); resp.StatusCode != 404 {
				t.Fatalf("cross-function delete: %d (body: %s)", resp.StatusCode, body)
			}

			if resp, body := doRequest(t, app, "GET", "/api/functions/99/"+kind); resp.StatusCode != 404 ||
				!strings.Contains(body, "function not found") {
				t.Fatalf("unknown function: %d (body: %s)", resp.StatusCode, body)
			}

			if resp, body := doRequest(t, app, "DELETE", target); resp.StatusCode != 204 {
				t.Fatalf("delete: %d (body: %s)", resp.StatusCode, body)
			}
			if resp, _ := doRequest(t, app, "DELETE", target); resp.StatusCode != 404 {
				t.Fatalf("second delete: %d", resp.StatusCode)
			}
			if items := listFieldsOf(t, app, base); len(items) != 0 {
				t.Fatalf("list after delete: %+v", items)
			}
		})
	}
}

// TestFunctionParameterIndependentPerFunction: two Functions may own a
// field of the same name with different definitions; editing one never
// changes the other.
func TestFunctionParameterIndependentPerFunction(t *testing.T) {
	app, _ := newLinksTestApp(t)
	seedTwoFunctions(t, app)

	resp, body := postJSON(t, app, "/api/functions/1/parameters", `{"name":"FREQ","type":"int","allowed_values":"{10,20}"}`)
	if resp.StatusCode != 201 {
		t.Fatalf("create on 1: %d (body: %s)", resp.StatusCode, body)
	}
	first := decodeField(t, body)
	if resp, body := postJSON(t, app, "/api/functions/2/parameters", `{"name":"FREQ","type":"string","unit":"MHz"}`); resp.StatusCode != 201 {
		t.Fatalf("create on 2: %d (body: %s)", resp.StatusCode, body)
	}

	if resp, body := doJSON(t, app, "PUT", "/api/functions/1/parameters/"+itoa(first.ID),
		`{"name":"FREQ","type":"int","allowed_values":"{30,40}"}`); resp.StatusCode != 200 {
		t.Fatalf("update on 1: %d (body: %s)", resp.StatusCode, body)
	}

	second := listFieldsOf(t, app, "/api/functions/2/parameters")
	if len(second) != 1 || second[0].Type != "string" || second[0].Unit != "MHz" || second[0].AllowedValues != "" {
		t.Fatalf("function 2 field changed: %+v", second)
	}
	if got := listFieldsOf(t, app, "/api/functions/1/parameters"); len(got) != 1 || got[0].AllowedValues != "{30,40}" {
		t.Fatalf("function 1 field: %+v", got)
	}
}

func TestFunctionParameterValidation(t *testing.T) {
	app, _ := newLinksTestApp(t)
	seedTwoFunctions(t, app)

	cases := []struct {
		name  string
		body  string
		field string
	}{
		{"empty name", `{"name":"   ","type":"int"}`, "name"},
		{"bad pattern", `{"name":"P","type":"string","value_pattern":"<unclosed"}`, "value_pattern"},
		{"bad position", `{"name":"P","type":"int","position":0}`, "position"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp, body := postJSON(t, app, "/api/functions/1/parameters", tc.body)
			if resp.StatusCode != 422 {
				t.Fatalf("status %d (body: %s)", resp.StatusCode, body)
			}
			var out struct {
				Fields map[string]string `json:"fields"`
			}
			if err := json.Unmarshal([]byte(body), &out); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if out.Fields[tc.field] == "" {
				t.Fatalf("missing fields.%s (body: %s)", tc.field, body)
			}
		})
	}
}

// TestFunctionDeleteCascadesOwnedRows: deleting a Function removes its
// parameters, criteria and examples.
func TestFunctionDeleteCascadesOwnedRows(t *testing.T) {
	app, d := newLinksTestApp(t)
	seedTwoFunctions(t, app)
	for _, seed := range []struct{ target, body string }{
		{"/api/functions/1/parameters", `{"name":"ANT","type":"int"}`},
		{"/api/functions/1/criteria", `{"name":"POWER","type":"string"}`},
		{"/api/functions/1/examples", `{"script":"DLLWIFI_TEST|OWN_A|ANT=1","meaning":"m"}`},
		{"/api/functions/2/parameters", `{"name":"ANT","type":"int"}`},
	} {
		if resp, body := postJSON(t, app, seed.target, seed.body); resp.StatusCode != 201 {
			t.Fatalf("seed %s: %d (body: %s)", seed.target, resp.StatusCode, body)
		}
	}

	if resp, body := doRequest(t, app, "DELETE", "/api/functions/1"); resp.StatusCode != 204 {
		t.Fatalf("delete function: %d (body: %s)", resp.StatusCode, body)
	}
	for _, table := range []string{"function_parameters", "function_criteria", "function_examples"} {
		var n int
		if err := d.QueryRow("SELECT COUNT(*) FROM " + table + " WHERE function_id = 1").Scan(&n); err != nil {
			t.Fatalf("count %s: %v", table, err)
		}
		if n != 0 {
			t.Fatalf("%s still has %d rows for the deleted function", table, n)
		}
	}
	if got := listFieldsOf(t, app, "/api/functions/2/parameters"); len(got) != 1 {
		t.Fatalf("other function's parameters affected: %+v", got)
	}
}
