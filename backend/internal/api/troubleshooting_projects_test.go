package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"webprogfndb/internal/store"

	"github.com/xuri/excelize/v2"
)

func TestNormalizeTroubleshootingProjects(t *testing.T) {
	got := normalizeTroubleshootingProjects([]string{" beta ", "alpha", "beta", " alpha "})
	want := []string{"alpha", "beta"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("normalized projects = %v, want %v", got, want)
	}
	if got := normalizeTroubleshootingProjects(nil); got == nil || len(got) != 0 {
		t.Fatalf("nil projects normalized to %v, want empty array", got)
	}
}

func TestTroubleshootingTransferRetiresStructuredFields(t *testing.T) {
	raw := `{"guides":[{"title":"ERRCODE:104","category":"connection","severity":"high","error_code":"obsolete","symptom":"Preserve severity/error_code words and ERRCODE:104","steps":[{"title":"Check","instruction":"Keep this"}]}]}`
	doc, err := parseTroubleshootingTransfer(strings.NewReader(raw), "json")
	if err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"json", "xlsx"} {
		t.Run(format, func(t *testing.T) {
			data, err := writeTroubleshootingTransfer(doc, format, nil)
			if err != nil {
				t.Fatal(err)
			}
			switch format {
			case "json":
				var output struct{ Guides []map[string]json.RawMessage }
				if err := json.Unmarshal(data, &output); err != nil {
					t.Fatal(err)
				}
				if output.Guides[0]["severity"] != nil || output.Guides[0]["error_code"] != nil {
					t.Fatalf("obsolete fields emitted: %s", data)
				}
				if string(output.Guides[0]["project_keys"]) != "[]" {
					t.Fatalf("projects not []: %s", data)
				}
			case "xlsx":
				book, err := excelize.OpenReader(bytes.NewReader(data))
				if err != nil {
					t.Fatal(err)
				}
				defer book.Close()
				rows, err := book.GetRows("Guides")
				if err != nil {
					t.Fatal(err)
				}
				if strings.Contains(strings.Join(rows[0], ","), "severity") || strings.Contains(strings.Join(rows[0], ","), "error_code") {
					t.Fatalf("obsolete headers: %v", rows[0])
				}
			}
			got, err := parseTroubleshootingTransfer(bytes.NewReader(data), format)
			if err != nil || !reflect.DeepEqual(normalizeTransferDescriptionForTest(got), normalizeTransferDescriptionForTest(doc)) {
				t.Fatalf("authored text changed (%v): %#v", err, got)
			}
		})
	}
}

func TestTroubleshootingProjectCellsOptionalAndMalformed(t *testing.T) {
	for _, raw := range []string{"", `[]`, `["alpha","beta","alpha"]`, `alpha`, `["alpha",3]`, `null`} {
		t.Run(raw, func(t *testing.T) {
			cols := map[string]int{"guide_ref": 0, "project_keys": 1}
			doc := parseTroubleshootingRows([][]string{{"one", raw}}, cols, nil, nil)
			valid := raw == "" || raw == "[]" || raw == `["alpha","beta","alpha"]`
			if (len(doc.Guides[0].issues) == 0) != valid {
				t.Fatalf("project cell %q issues: %v", raw, doc.Guides[0].issues)
			}
			if valid && doc.Guides[0].ProjectKeys == nil {
				t.Fatal("missing projects must be []")
			}
		})
	}
	if _, err := troubleshootingTransferColumns([]string{"guide_ref", "id", "title", "category", "symptom", "root_cause", "device_name", "function_name", "severity", "error_code"}, transferGuideHeaders); err != nil {
		t.Fatalf("legacy workbook headers must be accepted: %v", err)
	}
	if _, err := parseTroubleshootingTransfer(strings.NewReader(`{"guides":[{"project_keys":"alpha"}]}`), "json"); err == nil {
		t.Fatal("accepted scalar project_keys")
	}
}

type failingProjectLookup struct{ transferTestLookups }

func (failingProjectLookup) GetTroubleshootingProject(context.Context, string) (store.TroubleshootingProject, error) {
	return store.TroubleshootingProject{}, errors.New("project lookup unavailable")
}
func TestTroubleshootingProjectPreviewPreservesLookupErrors(t *testing.T) {
	doc := troubleshootingTransfer{Guides: []troubleshootingTransferGuide{{troubleshootingBody: troubleshootingBody{ProjectKeys: []string{"alpha"}}}}}
	if _, err := previewTroubleshootingTransfer(context.Background(), failingProjectLookup{}, &doc); err == nil || err.Error() != "project lookup unavailable" {
		t.Fatalf("lookup failure hidden: %v", err)
	}
}
