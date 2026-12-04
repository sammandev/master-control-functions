package iniimport_test

import (
	"strings"
	"testing"

	"webprogfndb/internal/iniimport"
)

func TestResolveDeviceToken(t *testing.T) {
	devices := []iniimport.CatalogDevice{
		{Name: "WIFI_TEST", Source: "DLL", HasSource: true, Registered: true},
		{Name: "GOLDENKV", Source: "DLL", HasSource: true, Registered: true},
		{Name: "TELNET", Source: "BUILT-IN", HasSource: true, Registered: true},
		{Name: "TEST PROGRAM", Source: "BUILT-IN", HasSource: true, Registered: true},
		{Name: "DLLDEVICE", Source: "BUILT-IN", HasSource: true, Registered: true},
	}

	for _, tc := range []struct {
		name       string
		token      string
		wantDevice string
		wantSource string
		existing   bool
	}{
		{name: "exact case insensitive", token: "telnet", wantDevice: "TELNET", wantSource: "BUILT-IN", existing: true},
		{name: "DLL stripped", token: "DLLWIFI_TEST", wantDevice: "WIFI_TEST", wantSource: "DLL", existing: true},
		{name: "DLL stripped mixed case", token: "dllgoldenkv", wantDevice: "GOLDENKV", wantSource: "DLL", existing: true},
		{name: "exact DLL-named device wins", token: "DLLDEVICE", wantDevice: "DLLDEVICE", wantSource: "BUILT-IN", existing: true},
		{name: "test program lower compact", token: "testprogram", wantDevice: "TEST PROGRAM", wantSource: "BUILT-IN", existing: true},
		{name: "test program mixed spaced", token: "Test  Program", wantDevice: "TEST PROGRAM", wantSource: "BUILT-IN", existing: true},
		{name: "new DLL device", token: "dlliot", wantDevice: "IOT", wantSource: "DLL"},
		{name: "new bare device", token: "ftp", wantDevice: "FTP", wantSource: "BUILT-IN"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := iniimport.ResolveDeviceToken(tc.token, devices)
			if got.DeviceName != tc.wantDevice || got.Source != tc.wantSource || got.Existing != tc.existing {
				t.Fatalf("resolution = %+v, want device/source/existing %s/%s/%v", got, tc.wantDevice, tc.wantSource, tc.existing)
			}
		})
	}
}

func executableRows(t *testing.T, lines ...string) []iniimport.Row {
	t.Helper()
	rows, skipped := iniimport.ParseFile("rows.ini", strings.Join(lines, "\n"))
	if len(skipped) != 0 {
		t.Fatalf("unexpected parse skips: %+v", skipped)
	}
	return rows
}

func TestBuildPlanIsAdditiveAndResolvesDevices(t *testing.T) {
	catalog := iniimport.Catalog{
		Devices: []iniimport.CatalogDevice{
			{Name: "TEST PROGRAM", Source: "BUILT-IN", HasSource: true, Registered: true},
			{Name: "WIFI_TEST", Source: "DLL", HasSource: true, Registered: true},
			{Name: "IOT", Registered: true},
			{Name: "GOLDENKV", Source: "DLL", HasSource: true, Registered: true},
			{Name: "SFIS", Source: "BUILT-IN", HasSource: true, Registered: true},
			{Name: "DERIVED", Registered: false},
		},
		Functions: []iniimport.CatalogFunction{
			{Source: "BUILT-IN", Interface: "TEST PROGRAM", Name: "DELAY"},
			{Source: "BUILT-IN", Interface: "TEST PROGRAM", Name: "LOOP"},
			{Source: "BUILT-IN", Interface: "TEST PROGRAM", Name: "CONFIRM_DIALOG"},
			{Source: "DLL", Interface: "WIFI_TEST", Name: "TX_MULTI_VERIFICATION"},
			{Source: "DLL", Interface: "GOLDENKV", Name: "COMPARE_GOLDEN_CAL_DATE"},
		},
	}
	rows := executableRows(t,
		executableLine("Test Program", "Delay"),
		executableLine("TESTPROGRAM", "LOOP"),
		executableLine("Test Program", "Confirm_DIALOG"),
		executableLine("DLLWIFI_TEST", "TX_MULTI_VERIFICATION"),
		executableLine("DLLIOT", "DUT_INSERT"),
		executableLine("DLLIOT", "DUT_INSERT"),
		executableLine("DLLIOT", "RX_VERIFY_PER"),
		executableLine("DLLGoldenKV", "COMPARE_GOLDEN_CAL_DATE"),
		executableLine("DLLGoldenKV", "COMPARE_GOLDEN_VEL_DATE"),
		executableLine("MACRO", "TX_MULTI_VERIFICATION"),
		executableLine("FTP", "COPY_TEST_RESULTS_ALLCSV"),
		executableLine("DERIVED", "DO"),
		executableLine("SFIS", "TSP_REPAIR"),
		executableLine("WIFI_TEST", "NEW_BARE_REFERENCE"),
		executableLine("", "EMPTY_DEVICE"),
	)

	plan := iniimport.BuildPlan(iniimport.ParseResult{Rows: rows}, catalog)
	if plan.ExecutableRows != len(rows) {
		t.Fatalf("executable rows = %d, want %d", plan.ExecutableRows, len(rows))
	}
	if plan.CatalogRows != len(rows)-2 {
		t.Fatalf("catalog rows = %d, want %d", plan.CatalogRows, len(rows)-2)
	}
	if len(plan.Skipped) != 2 {
		t.Fatalf("skipped = %+v, want macro and empty-device skips", plan.Skipped)
	}

	if len(plan.SourceBackfills) != 1 {
		t.Fatalf("backfills = %+v, want only IOT", plan.SourceBackfills)
	}
	backfill := plan.SourceBackfills[0]
	if backfill.Name != "IOT" || backfill.Source != "DLL" || backfill.References != 3 {
		t.Fatalf("backfill = %+v, want IOT NULL->DLL with 3 references", backfill)
	}

	if len(plan.Devices) != 2 {
		t.Fatalf("device inserts = %+v, want FTP and DERIVED", plan.Devices)
	}
	if plan.Devices[0].Name != "FTP" || plan.Devices[0].Source != "BUILT-IN" {
		t.Fatalf("FTP insert = %+v", plan.Devices[0])
	}
	if plan.Devices[1].Name != "DERIVED" || plan.Devices[1].Source != "BUILT-IN" {
		t.Fatalf("DERIVED insert = %+v", plan.Devices[1])
	}

	if len(plan.Functions) != 7 {
		t.Fatalf("function inserts = %+v, want 7", plan.Functions)
	}
	byName := map[string]iniimport.FunctionInsert{}
	for _, fn := range plan.Functions {
		byName[fn.Interface+"/"+fn.Name] = fn
	}
	for key, wantSource := range map[string]string{
		"IOT/DUT_INSERT":                   "DLL",
		"IOT/RX_VERIFY_PER":                "DLL",
		"GOLDENKV/COMPARE_GOLDEN_VEL_DATE": "DLL",
		"FTP/COPY_TEST_RESULTS_ALLCSV":     "BUILT-IN",
		"DERIVED/DO":                       "BUILT-IN",
		"SFIS/TSP_REPAIR":                  "BUILT-IN",
		"WIFI_TEST/NEW_BARE_REFERENCE":     "DLL",
	} {
		fn, ok := byName[key]
		if !ok {
			t.Fatalf("missing planned function %s in %+v", key, plan.Functions)
		}
		if fn.Source != wantSource {
			t.Fatalf("%s source = %s, want %s", key, fn.Source, wantSource)
		}
	}
	if got := byName["IOT/DUT_INSERT"].References; got != 2 {
		t.Fatalf("DUT_INSERT references = %d, want 2", got)
	}

	for _, fn := range plan.Functions {
		switch fn.Interface + "/" + fn.Name {
		case "TEST PROGRAM/Delay", "TEST PROGRAM/LOOP", "TEST PROGRAM/Confirm_DIALOG",
			"WIFI_TEST/TX_MULTI_VERIFICATION", "GOLDENKV/COMPARE_GOLDEN_CAL_DATE":
			t.Fatalf("existing function was planned for insert: %+v", fn)
		}
	}
}

func TestBuildPlanFunctionNaturalKeyIncludesSource(t *testing.T) {
	catalog := iniimport.Catalog{
		Devices: []iniimport.CatalogDevice{
			{Name: "IOT", Source: "DLL", HasSource: true, Registered: true},
		},
		Functions: []iniimport.CatalogFunction{
			{Source: "BUILT-IN", Interface: "IOT", Name: "DUT_INSERT"},
		},
	}
	rows := executableRows(t, executableLine("DLLIOT", "dut_insert"))
	plan := iniimport.BuildPlan(iniimport.ParseResult{Rows: rows}, catalog)
	if len(plan.Functions) != 1 {
		t.Fatalf("functions = %+v, want one DLL implementation", plan.Functions)
	}
	fn := plan.Functions[0]
	if fn.Source != "DLL" || fn.Interface != "IOT" || fn.Name != "dut_insert" {
		t.Fatalf("function = %+v, want DLL/IOT/dut_insert", fn)
	}
}

func TestBuildPlanImportsMacroDefinitionsOnMacroDevice(t *testing.T) {
	catalog := iniimport.Catalog{
		Devices: []iniimport.CatalogDevice{
			{Name: "WIFI_TEST", Source: "DLL", HasSource: true, Registered: true},
		},
		Functions: []iniimport.CatalogFunction{
			// Same name on another interface must not suppress the MACRO row:
			// function identity remains (source, interface, name).
			{Source: "DLL", Interface: "WIFI_TEST", Name: "TX_MULTI_VERIFICATION"},
		},
	}
	parsed := iniimport.ParseResult{
		MacroDefinitions: []iniimport.MacroDefinition{
			{File: "MACRO_LIST.ini", Line: 3, Name: "TX_MULTI_VERIFICATION"},
			{File: "MACRO_LIST.ini", Line: 29, Name: "FIXTURE_VERIFICATION"},
			{File: "MACRO_LIST.ini", Line: 99, Name: "tx_multi_verification"},
		},
	}

	plan := iniimport.BuildPlan(parsed, catalog)
	if plan.MacroDefinitions != 3 {
		t.Fatalf("macro definition count = %d, want 3", plan.MacroDefinitions)
	}
	if len(plan.Devices) != 1 || plan.Devices[0].Name != "MACRO" || plan.Devices[0].Source != "BUILT-IN" {
		t.Fatalf("device inserts = %+v, want BUILT-IN MACRO", plan.Devices)
	}
	if len(plan.Functions) != 2 {
		t.Fatalf("function inserts = %+v, want two deduplicated MACRO functions", plan.Functions)
	}
	for _, fn := range plan.Functions {
		if !fn.MacroDefinition || fn.Interface != "MACRO" || fn.Source != "BUILT-IN" {
			t.Fatalf("macro function insert has wrong shape: %+v", fn)
		}
	}
	if plan.Functions[0].Name != "TX_MULTI_VERIFICATION" || plan.Functions[0].References != 2 {
		t.Fatalf("TX_MULTI_VERIFICATION insert = %+v, want first spelling and 2 references", plan.Functions[0])
	}
	if plan.Functions[1].Name != "FIXTURE_VERIFICATION" || plan.Functions[1].References != 1 {
		t.Fatalf("FIXTURE_VERIFICATION insert = %+v", plan.Functions[1])
	}
}

func TestBuildPlanDoesNotReinsertExistingMacroDefinition(t *testing.T) {
	catalog := iniimport.Catalog{
		Devices: []iniimport.CatalogDevice{
			{Name: "MACRO", Source: "BUILT-IN", HasSource: true, Registered: true},
		},
		Functions: []iniimport.CatalogFunction{
			{Source: "BUILT-IN", Interface: "MACRO", Name: "RUN"},
			{Source: "BUILT-IN", Interface: "MACRO", Name: "FIXTURE_VERIFICATION"},
		},
	}
	rows := executableRows(t, executableLine("MACRO", "FIXTURE_VERIFICATION"))
	parsed := iniimport.ParseResult{
		Rows: rows,
		MacroDefinitions: []iniimport.MacroDefinition{
			{File: "MACRO_LIST.ini", Line: 29, Name: "fixture_verification"},
		},
	}

	plan := iniimport.BuildPlan(parsed, catalog)
	if len(plan.Skipped) != 1 || plan.Skipped[0].Reason != "macro row" {
		t.Fatalf("MACRO call row was not skipped as before: %+v", plan.Skipped)
	}
	if len(plan.Functions) != 0 || len(plan.Devices) != 0 || len(plan.SourceBackfills) != 0 {
		t.Fatalf("existing macro definition should be idempotent, got plan %+v", plan)
	}
}
