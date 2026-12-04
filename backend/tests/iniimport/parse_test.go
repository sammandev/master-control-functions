package iniimport_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"webprogfndb/internal/iniimport"
)

func TestParseFileExtractsExecutableRows(t *testing.T) {
	contents := strings.Join([]string{
		`// file comment`,
		`[TX]`,
		`Row#Retry:3 = "DLLWIFI_TEST|TX|ANT=1|CRITERIA|100|PASS|FAIL"`,
		`Row2#ErrCode:ABC = "TELNET|OPEN|NULL|NULL|1000|NEXT|FAIL|ERRCODE:OPEN_FAIL"`,
		`SCALAR = "WIFI_PRED_INITIALIZATION"`,
		`BAD = "SFIS|WRITE_DATA_TO_SFIS|"`,
		`; DISABLED = "TELNET|CLOSE|NULL|NULL|1|NEXT|FAIL"`,
		`// DISABLED2 = "TELNET|CLOSE|NULL|NULL|1|NEXT|FAIL"`,
		`EMBEDDED = "SFIS|WRITE_DATA_TO_SFIS|"TSP_CheckRoute",1,PASS|TRUE|NULL|QUIT|FAIL"`,
		`TRAILING = "TELNET|CLOSE|NULL|NULL|1|NEXT|FAIL" ; comment "with|pipes"`,
	}, "\n")

	rows, skipped := iniimport.ParseFile("sample.ini", contents)
	if len(rows) != 4 {
		t.Fatalf("rows = %d, want 4: %+v", len(rows), rows)
	}
	if rows[0].Key != "Row" || rows[0].DeviceToken != "DLLWIFI_TEST" || rows[0].FunctionName != "TX" {
		t.Fatalf("first row = %+v", rows[0])
	}
	if rows[1].Key != "Row2" || len(rows[1].Columns) != 8 || rows[1].Columns[7] != "ERRCODE:OPEN_FAIL" {
		t.Fatalf("eight-column row = %+v", rows[1])
	}
	if rows[2].FunctionName != "WRITE_DATA_TO_SFIS" || len(rows[2].Columns) != 7 {
		t.Fatalf("embedded-quote row = %+v", rows[2])
	}
	if rows[2].Columns[2] != `"TSP_CheckRoute",1,PASS` {
		t.Fatalf("embedded parameter changed: %q", rows[2].Columns[2])
	}
	if rows[3].FunctionName != "CLOSE" || len(rows[3].Columns) != 7 {
		t.Fatalf("trailing-comment row = %+v", rows[3])
	}

	if len(skipped) != 1 {
		t.Fatalf("skipped = %d, want 1: %+v", len(skipped), skipped)
	}
	if skipped[0].Key != "BAD" || !strings.Contains(skipped[0].Reason, "3 columns") {
		t.Fatalf("skip = %+v", skipped[0])
	}
}

func TestParseFileReportsMalformedPipeRows(t *testing.T) {
	contents := strings.Join([]string{
		`UNTERMINATED = "TELNET|SENDSTR_AND_WAITSTR|RX_GAIN@cd /tmp|#|5000|Set_Export|FAIL`,
		`UNQUOTED = TELNET|SENDSTR_AND_WAITSTR|RX_GAIN@cd /tmp|#|5000|Set_Export|FAIL`,
		`DATA_PIPE = WIFI_TEST|unchanged`,
		`SCALAR = "PLAIN_VALUE"`,
		`GOOD = "TELNET|CLOSE|NULL|NULL|1|NEXT|FAIL"`,
	}, "\n")

	rows, skipped := iniimport.ParseFile("sample.ini", contents)
	if len(rows) != 1 || rows[0].Key != "GOOD" {
		t.Fatalf("rows = %+v, want only GOOD", rows)
	}
	if len(skipped) != 2 {
		t.Fatalf("skipped = %+v, want 2", skipped)
	}
	if skipped[0].Key != "UNTERMINATED" || !strings.Contains(skipped[0].Reason, "unterminated") {
		t.Fatalf("skip[0] = %+v", skipped[0])
	}
	if skipped[1].Key != "UNQUOTED" || !strings.Contains(skipped[1].Reason, "missing surrounding quotes") {
		t.Fatalf("skip[1] = %+v", skipped[1])
	}
}

func TestParseDirScansOnlyTopLevelINIFiles(t *testing.T) {
	dir := t.TempDir()
	row := `STEP = "TELNET|OPEN|NULL|NULL|1000|NEXT|FAIL"` + "\n"
	for _, name := range []string{"a.ini", "B.INI"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(row), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "ignored.txt"), []byte(row), 0o600); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(dir, "nested")
	if err := os.Mkdir(nested, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "nested.ini"), []byte(row), 0o600); err != nil {
		t.Fatal(err)
	}

	parsed, err := iniimport.ParseDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Files != 2 {
		t.Fatalf("files = %d, want 2", parsed.Files)
	}
	if len(parsed.Rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(parsed.Rows))
	}
	for _, row := range parsed.Rows {
		if row.File == "nested.ini" || row.File == "ignored.txt" {
			t.Fatalf("unexpected file scanned: %+v", row)
		}
	}
}

func TestParseMacroDefinitionsOnlyFromMacroListINI(t *testing.T) {
	contents := strings.Join([]string{
		`//== MACRO Test Flow ==//`,
		`; [COMMENTED_OUT]`,
		`[ TX_MULTI_VERIFICATION ]`,
		`STEP = "TELNET|OPEN|NULL|NULL|1|NEXT|FAIL"`,
		`[FIXTURE_VERIFICATION_Composite]`,
		`[NAME WITH SPACES]`,
		`[NOT_A_MACRO] trailing text`,
		`[]`,
	}, "\n")

	definitions := iniimport.ParseMacroDefinitions("MACRO_LIST.INI", contents)
	if len(definitions) != 3 {
		t.Fatalf("macro definitions = %+v, want 3", definitions)
	}
	wantNames := []string{"TX_MULTI_VERIFICATION", "FIXTURE_VERIFICATION_Composite", "NAME WITH SPACES"}
	for i, want := range wantNames {
		if definitions[i].Name != want {
			t.Fatalf("definition %d = %+v, want name %q", i, definitions[i], want)
		}
	}
	if definitions[0].Line != 3 || definitions[1].Line != 5 || definitions[2].Line != 6 {
		t.Fatalf("definition lines wrong: %+v", definitions)
	}

	for _, fileName := range []string{"MAIN_FLOW.ini", "macro_list.ini.bak", "other.ini"} {
		if got := iniimport.ParseMacroDefinitions(fileName, contents); len(got) != 0 {
			t.Fatalf("%s produced macro definitions %+v; sections outside macro_list.ini are not macros", fileName, got)
		}
	}
}

func TestParseDirCollectsMacroDefinitions(t *testing.T) {
	dir := t.TempDir()
	macroList := "// banner\n[REUSABLE_MACRO]\nSTEP = \"TELNET|OPEN|NULL|NULL|1|NEXT|FAIL\"\n"
	mainFlow := "[TEST_ITEM]\nSTEP = \"TELNET|CLOSE|NULL|NULL|1|NEXT|FAIL\"\n"
	if err := os.WriteFile(filepath.Join(dir, "macro_list.ini"), []byte(macroList), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "MAIN_FLOW.ini"), []byte(mainFlow), 0o600); err != nil {
		t.Fatal(err)
	}

	parsed, err := iniimport.ParseDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.MacroDefinitions) != 1 || parsed.MacroDefinitions[0].Name != "REUSABLE_MACRO" {
		t.Fatalf("macro definitions = %+v, want only REUSABLE_MACRO", parsed.MacroDefinitions)
	}
	if parsed.MacroDefinitions[0].File != "macro_list.ini" || parsed.MacroDefinitions[0].Line != 2 {
		t.Fatalf("macro provenance = %+v", parsed.MacroDefinitions[0])
	}
	if len(parsed.Rows) != 2 {
		t.Fatalf("rows = %+v, want executable rows from both files", parsed.Rows)
	}
}
