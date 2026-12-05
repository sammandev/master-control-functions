package api

import (
	"strings"
	"testing"
)

func TestTroubleshootingGuideMarkdown(t *testing.T) {
	guide := troubleshootingGuideResponse{
		ID:             7,
		Title:          "RX timeout",
		Description:    "Diagnose receive verification timeouts.",
		Category:       "connection",
		ProjectKeys:    []string{"alpha", "critical"},
		DeviceName:     "WIFI_TEST",
		FunctionName:   "RX_VERIFY_PER",
		FunctionSource: "DLL",
		ScopeTags: &troubleshootingScopeTags{
			DeviceNames: []string{"WIFI_TEST", "BT_TEST"}, FunctionNames: []string{"RX_VERIFY_PER", "CHECK_RSSI"}, CategoryKeys: []string{"connection", "measurement"},
		},
		Symptom:       "**Power loss** causes retries\n\n- Check cable",
		RootCause:     "Prompt mismatch.",
		FinalSolution: "Aligned the prompt setting with the firmware shell prompt.",
		TestLogNormal: "normal line",
		Notes:         "Use the fixture.",
		Steps: []troubleshootingStepResponse{{
			Position:      1,
			Title:         "Inspect",
			Instruction:   "Inspect the prompt.\nKeep indentation.",
			ScriptSnippet: "LINE 1\n  INDENTED",
			Verification:  "Prompt **returns**",
		}},
		UpdatedAt: "2026-11-24T09:30:00Z",
	}
	alternatives := []troubleshootingListItem{{Title: "Alternate network cause"}}
	got := troubleshootingGuideMarkdown(guide, alternatives)
	for _, want := range []string{
		"# RX timeout",
		"Diagnose receive verification timeouts.",
		"- **Category:** connection",
		"- **Device/Function:** DLLWIFI_TEST|RX_VERIFY_PER",
		"- **Stations:** alpha, critical",
		"- **Device / Interface Scope:** WIFI_TEST, BT_TEST",
		"- **Related Function Names:** RX_VERIFY_PER, CHECK_RSSI",
		"- **Testing Stages / Categories:** connection, measurement",
		"## Observed Symptom",
		"**Power loss** causes retries\n\n- Check cable",
		"## Possible Causes / Hypothesis",
		"## Test Log Indication",
		"normal line",
		"## Notes",
		"## Step-by-Step Resolution",
		"### Step 1: Inspect",
		"Inspect the prompt.\nKeep indentation.",
		"```text\nLINE 1\n  INDENTED\n```",
		"**Expected verification:**\n\nPrompt **returns**",
		"## Alternative Solutions",
		"- Alternate network cause",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("markdown missing %q:\n%s", want, got)
		}
	}
	observed := strings.Index(got, "## Observed Symptom")
	rootCause := strings.Index(got, "## Possible Causes / Hypothesis")
	if strings.Contains(got, "## Final Solution") || strings.Contains(got, guide.FinalSolution) {
		t.Fatalf("markdown includes legacy final solution:\n%s", got)
	}
	testLog := strings.Index(got, "## Test Log Indication")
	resolution := strings.Index(got, "## Step-by-Step Resolution")
	if !(observed < rootCause && rootCause < testLog && testLog < resolution) {
		t.Fatalf("sections out of order:\n%s", got)
	}
}

func TestTroubleshootingGuideMarkdownBuiltinDeviceHasNoPrefix(t *testing.T) {
	got := troubleshootingGuideMarkdown(troubleshootingGuideResponse{
		Title:          "SSH drop",
		Category:       "connection",
		DeviceName:     "SSH",
		FunctionName:   "SENDSTR_AND_WAITSTR",
		FunctionSource: "BUILT-IN",
		Symptom:        "Drops",
		Steps:          []troubleshootingStepResponse{{Position: 1, Title: "Retry", Instruction: "Retry it"}},
	}, nil)
	if !strings.Contains(got, "- **Device/Function:** SSH|SENDSTR_AND_WAITSTR") {
		t.Fatalf("built-in device must not carry a prefix:\n%s", got)
	}
}

func TestTroubleshootingGuideMarkdownFallbacksAndOptionalSections(t *testing.T) {
	got := troubleshootingGuideMarkdown(troubleshootingGuideResponse{
		Title:    "Minimal",
		Category: "execution",
		Symptom:  "Failure",
		Steps:    []troubleshootingStepResponse{{Position: 2, Title: "Retry", Instruction: "Retry it"}},
	}, nil)
	for _, unwanted := range []string{"## Test Log Indication", "## Notes", "## Alternative Solutions", "```text"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("unexpected optional section %q:\n%s", unwanted, got)
		}
	}
	if !strings.Contains(got, "No root cause recorded yet.") {
		t.Fatalf("missing root-cause fallback:\n%s", got)
	}
}

func TestTroubleshootingGuideMarkdownEscapesEmbeddedFence(t *testing.T) {
	got := troubleshootingGuideMarkdown(troubleshootingGuideResponse{
		Title:   "Fence fixture",
		Symptom: "Failure",
		Steps: []troubleshootingStepResponse{{
			Position: 1, Title: "Inspect", Instruction: "After the block", ScriptSnippet: "before\n```\nafter",
		}},
	}, nil)
	if !strings.Contains(got, "````text\nbefore\n```\nafter\n````") {
		t.Fatalf("embedded fence terminated script block:\n%s", got)
	}
	closing := strings.Index(got, "after\n````")
	if closing < 0 || closing < strings.Index(got, "After the block") {
		t.Fatalf("script fence does not close after embedded content:\n%s", got)
	}
}
