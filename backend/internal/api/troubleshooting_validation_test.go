package api

import (
	"strings"
	"testing"
)

func TestTroubleshootingScopeValidation(t *testing.T) {
	guide := troubleshootingBody{
		Title: "Guide", Symptom: "Timeout", Category: "measurement",
		Steps: []troubleshootingStepBody{{Title: "Retry", Instruction: "Reconnect"}},
	}
	if errors := guide.validate(); len(errors) != 0 {
		t.Fatalf("legacy input rejected: %v", errors)
	}
	guide.ScopeTags = &troubleshootingScopeTags{}
	if errors := guide.validate(); errors["device_name"] == "" || errors["function_name"] == "" {
		t.Fatalf("missing selections not reported: %v", errors)
	}
	guide.ScopeTags = &troubleshootingScopeTags{
		DeviceNames:   []string{" wifi_test ", "WIFI_TEST", "bt_test"},
		FunctionNames: []string{" CHECK_RX ", "CHECK_RX", "CHECK_RSSI"},
		CategoryKeys:  []string{" Measurement ", " CONNECTION "},
	}
	if errors := guide.validate(); len(errors) != 0 {
		t.Fatalf("explicit selections rejected: %v", errors)
	}
	if guide.DeviceName != "WIFI_TEST" || guide.FunctionName != "CHECK_RX" || guide.Category != "measurement" {
		t.Fatalf("primary grouping fields do not match first selections: %+v", guide)
	}
	if len(guide.ScopeTags.DeviceNames) != 2 || len(guide.ScopeTags.FunctionNames) != 2 {
		t.Fatalf("duplicate selections were not removed: %+v", guide.ScopeTags)
	}
	guide.ScopeTags.DeviceNames = []string{"", "WIFI_TEST"}
	if errors := guide.validate(); errors["device_name"] == "" {
		t.Fatal("Global and a specific device must not be combined")
	}
	guide.ScopeTags.DeviceNames = []string{""}
	if errors := guide.validate(); len(errors) != 0 || guide.DeviceName != "" {
		t.Fatalf("explicit Global scope rejected: %v", errors)
	}
}

func TestTroubleshootingBodyValidation(t *testing.T) {
	valid := troubleshootingBody{
		Title:         "  TX Power Low Due to Cable Loss  ",
		Description:   troubleshootingDescription("  Concise guide summary for operators.  "),
		Category:      "MEASUREMENT",
		ProjectKeys:   []string{" beta ", "alpha", "beta"},
		DeviceName:    " wifi_test ",
		FunctionName:  " TX_MULTI_VERIFICATION ",
		Symptom:       "  Measured TX power is 4 dB low across all channels. ",
		RootCause:     "  Path loss table not calibrated. ",
		FinalSolution: "  Calibrated the station path loss table. ",
		Steps: []troubleshootingStepBody{
			{
				Title:         " Check golden unit ",
				Instruction:   " Run TX_MULTI_VERIFICATION with golden unit. ",
				ScriptSnippet: "DLL:WIFI_TEST,TX_MULTI_VERIFICATION,...",
				Verification:  " Within 0.5 dB ",
			},
		},
	}
	if fields := valid.validate(); len(fields) != 0 {
		t.Fatalf("unexpected validation errors: %v", fields)
	}
	if valid.Title != "TX Power Low Due to Cable Loss" {
		t.Fatalf("title = %q", valid.Title)
	}
	if got := troubleshootingDescriptionValue(valid.Description); got != "Concise guide summary for operators." {
		t.Fatalf("description = %q", got)
	}
	if valid.Category != "measurement" {
		t.Fatalf("category = %q, want measurement", valid.Category)
	}
	if strings.Join(valid.ProjectKeys, ",") != "alpha,beta" {
		t.Fatalf("project_keys = %v, want [alpha beta]", valid.ProjectKeys)
	}
	if valid.DeviceName != "WIFI_TEST" {
		t.Fatalf("device_name = %q, want WIFI_TEST", valid.DeviceName)
	}
	if valid.FinalSolution != "Calibrated the station path loss table." {
		t.Fatalf("final_solution = %q", valid.FinalSolution)
	}

	registryManaged := troubleshootingBody{
		Title:       "Registry Managed",
		Category:    "custom-category",
		ProjectKeys: []string{"custom-project"},
		DeviceName:  "WIFI_TEST",
		Symptom:     "Custom registry keys are checked against storage later.",
		Steps: []troubleshootingStepBody{
			{Title: "Check", Instruction: "Check it"},
		},
	}
	if fields := registryManaged.validate(); len(fields) != 0 {
		t.Fatalf("shape validation rejected registry-managed keys: %v", fields)
	}

	empty := troubleshootingBody{}
	fields := empty.validate()
	for _, key := range []string{"title", "category", "symptom", "steps"} {
		if fields[key] == "" {
			t.Fatalf("expected error on %q, got %v", key, fields)
		}
	}
	if fields["final_solution"] != "" {
		t.Fatalf("final_solution must be optional, got %v", fields)
	}

	badStep := troubleshootingBody{
		Title:      "Test Guide",
		Category:   "connection",
		DeviceName: "GLOBAL", // reserved word
		Symptom:    "Timeout on SSH login",
		Steps: []troubleshootingStepBody{
			{Title: "Valid step", Instruction: "Valid instruction"},
			{Title: "", Instruction: ""},
		},
	}
	stepFields := badStep.validate()
	for _, key := range []string{"device_name", "steps.1.title", "steps.1.instruction"} {
		if stepFields[key] == "" {
			t.Fatalf("expected error on %q, got %v", key, stepFields)
		}
	}
	for _, key := range []string{"steps.0.title", "steps.0.instruction"} {
		if stepFields[key] != "" {
			t.Fatalf("unexpected error on valid step at %q: %v", key, stepFields)
		}
	}
}

func TestTroubleshootingBodyPreservesScriptSnippet(t *testing.T) {
	const snippet = "    first line\n\tsecond line"
	body := troubleshootingBody{
		Title: "Guide", Category: "connection", Symptom: "Signal lost",
		Steps: []troubleshootingStepBody{{Title: "Reset", Instruction: "Restart", ScriptSnippet: snippet}},
	}
	if fields := body.validate(); len(fields) != 0 {
		t.Fatalf("unexpected validation errors: %v", fields)
	}
	if got := body.Steps[0].ScriptSnippet; got != snippet {
		t.Fatalf("script_snippet = %q, want %q", got, snippet)
	}
}

func TestValidateTroubleshootingScriptSnippet(t *testing.T) {
	for _, valid := range []string{
		"",
		"DLLIOT|RX_VERIFY_PER||criteria|100000|PASS|FAIL",
		"BUILT-IN:SSH,OPEN,*V:DUT-IP#,*V:DUT-PORT#,,5000,NEXT,FAIL",
		"[SSH]\nPROMPT=root@OpenWrt:~#",
		"[TX_5G_HE20]\nPOWER=-1.5~1.5\nEVM=-99~-35",
		"[DUT]\n; Operator note\nIP=192.168.1.1",
		"[DUT]\n// Legacy INI comment\nIP=192.168.1.1",
		"[ -f config.ini ] && echo found",
	} {
		if got := validateTroubleshootingScriptSnippet(valid); got != "" {
			t.Errorf("valid snippet %q rejected: %s", valid, got)
		}
	}
	for input, want := range map[string]string{
		"[SSH]":                   "line 1",
		"[SSH":                    "line 1",
		"[SSH] garbage":           "line 1",
		"[SSH]\nPROMPT":           "line 2",
		"[SSH]\n\n; only comment": "line 1",
	} {
		if got := validateTroubleshootingScriptSnippet(input); !strings.Contains(got, want) {
			t.Errorf("invalid snippet %q error = %q, want substring %q", input, got, want)
		}
	}
}
