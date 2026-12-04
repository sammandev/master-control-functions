package iniimport_test

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	workbookimporter "webprogfndb/internal/importer"
	"webprogfndb/internal/iniimport"
	"webprogfndb/tests/support/workbook"
)

// TestProgramScriptsFillMeasuredCatalogGaps is the repository-fixture
// acceptance test for the one-off enrichment: the current catalog fixture
// already covers every executable INI reference except the ten IOT functions
// and FTP's COPY_TEST_RESULTS_ALLCSV. It also covers MACRO/RUN but none of
// the sixteen macro definitions in MACRO_LIST.ini. IOT is a registry-only
// stub in the real catalog, so the workbook-derived fake catalog adds it
// explicitly.
func TestProgramScriptsFillMeasuredCatalogGaps(t *testing.T) {
	scriptsDir := filepath.Join("..", "..", "..", ".dev-reference", "Program_Scripts")
	if _, err := os.Stat(scriptsDir); err != nil {
		t.Skip("repository INI reference bundle is not present")
	}
	parsed, err := iniimport.ParseDir(scriptsDir)
	if err != nil {
		t.Fatalf("parse INI bundle: %v", err)
	}
	// The reference bundle carries two known unterminated Change_PATH rows;
	// they are recorded as skips instead of vanishing silently.
	if len(parsed.Skipped) != 2 {
		t.Fatalf("skipped rows in fixture bundle = %+v, want the two unterminated Change_PATH rows", parsed.Skipped)
	}
	for _, skip := range parsed.Skipped {
		if skip.Key != "Change_PATH" || !strings.Contains(skip.Reason, "unterminated") {
			t.Fatalf("unexpected skip = %+v", skip)
		}
	}
	wantMacroNames := []string{
		"TX_MULTI_VERIFICATION",
		"TX_MULTI_VERIFICATION_COMPOSITE",
		"FIXTURE_VERIFICATION",
		"FIXTURE_VERIFICATION_Composite",
		"FREQ_VERIFICATION",
		"RX_VERIFY_PER",
		"RX_11BE_VERIFY_PER",
		"RX_11BE_VERIFY_RSSI_CAL",
		"RX_11BE_VERIFY_PER_Collect_RSSI",
		"CHECK_WIFI_FW_INFO",
		"CHECK_WIFI_NVRAM",
		"DEFAULT_WIFI_NVRAM",
		"TSP_CheckRoute",
		"DUT_BOOT_UP_Ping",
		"OPEN_TEST_PC_CMD",
		"Default_6G_RXGAINERR",
	}
	if len(parsed.MacroDefinitions) != len(wantMacroNames) {
		t.Fatalf("macro definitions = %+v, want %d reference-bundle sections", parsed.MacroDefinitions, len(wantMacroNames))
	}
	for i, want := range wantMacroNames {
		if parsed.MacroDefinitions[i].Name != want {
			t.Fatalf("macro definition %d = %+v, want %q", i, parsed.MacroDefinitions[i], want)
		}
	}

	workbookFile, err := os.Open(filepath.Join("..", "testdata", workbook.FixtureFile))
	if err != nil {
		t.Fatalf("open catalog workbook fixture: %v", err)
	}
	defer workbookFile.Close()
	parsedWorkbook, err := workbookimporter.ParseWorkbook(workbookFile)
	if err != nil {
		t.Fatalf("parse catalog workbook fixture: %v", err)
	}

	catalog := iniimport.Catalog{}
	registered := map[string]bool{}
	for _, fn := range parsedWorkbook.Functions {
		catalog.Functions = append(catalog.Functions, iniimport.CatalogFunction{
			Source:    fn.Source,
			Interface: fn.Interface,
			Name:      fn.Name,
		})
		if !registered[fn.Interface] {
			registered[fn.Interface] = true
			catalog.Devices = append(catalog.Devices, iniimport.CatalogDevice{
				Name:       fn.Interface,
				Source:     fn.Source,
				HasSource:  true,
				Registered: true,
			})
		}
	}
	catalog.Devices = append(catalog.Devices, iniimport.CatalogDevice{Name: "IOT", Registered: true})

	plan := iniimport.BuildPlan(parsed, catalog)
	if len(plan.Devices) != 0 {
		t.Fatalf("fixture plan creates devices: %+v", plan.Devices)
	}
	if len(plan.SourceBackfills) != 1 || plan.SourceBackfills[0].Name != "IOT" || plan.SourceBackfills[0].Source != "DLL" {
		t.Fatalf("fixture backfills = %+v, want only IOT NULL->DLL", plan.SourceBackfills)
	}

	got := make([]string, 0, len(plan.Functions))
	for _, fn := range plan.Functions {
		got = append(got, fn.Source+"/"+fn.Interface+"/"+fn.Name)
	}
	sort.Strings(got)
	want := []string{
		"BUILT-IN/FTP/COPY_TEST_RESULTS_ALLCSV",
		"BUILT-IN/MACRO/CHECK_WIFI_FW_INFO",
		"BUILT-IN/MACRO/CHECK_WIFI_NVRAM",
		"BUILT-IN/MACRO/DEFAULT_WIFI_NVRAM",
		"BUILT-IN/MACRO/DUT_BOOT_UP_Ping",
		"BUILT-IN/MACRO/Default_6G_RXGAINERR",
		"BUILT-IN/MACRO/FIXTURE_VERIFICATION",
		"BUILT-IN/MACRO/FIXTURE_VERIFICATION_Composite",
		"BUILT-IN/MACRO/FREQ_VERIFICATION",
		"BUILT-IN/MACRO/OPEN_TEST_PC_CMD",
		"BUILT-IN/MACRO/RX_11BE_VERIFY_PER",
		"BUILT-IN/MACRO/RX_11BE_VERIFY_PER_Collect_RSSI",
		"BUILT-IN/MACRO/RX_11BE_VERIFY_RSSI_CAL",
		"BUILT-IN/MACRO/RX_VERIFY_PER",
		"BUILT-IN/MACRO/TSP_CheckRoute",
		"BUILT-IN/MACRO/TX_MULTI_VERIFICATION",
		"BUILT-IN/MACRO/TX_MULTI_VERIFICATION_COMPOSITE",
		"DLL/IOT/DUT_INITIAL",
		"DLL/IOT/DUT_INSERT",
		"DLL/IOT/DUT_REMOVE",
		"DLL/IOT/GLOBAL_SETTING",
		"DLL/IOT/LOAD_PATH_LOSS",
		"DLL/IOT/RX_VERIFY_PER",
		"DLL/IOT/TESTER_CONNECTION",
		"DLL/IOT/TESTER_DISCONNECTION",
		"DLL/IOT/TESTER_REGISTER",
		"DLL/IOT/TX_MULTI_VERIFY",
	}
	sort.Strings(want)
	if len(got) != len(want) {
		t.Fatalf("planned functions = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("planned functions = %v, want %v", got, want)
		}
	}
}
