package api

import (
	"strings"
	"testing"

	"webprogfndb/internal/store"
)

func TestComposeDataRateNamedIntegerValidation(t *testing.T) {
	fn := store.Function{Source: "DLL", Interface: "WIFI_TEST", Name: "BRCM_PA_PREDICTION"}
	dataRate := composeField{
		Name:          "DATA_RATE",
		Type:          "int",
		AllowedValues: "[0..99]",
		Required:      true,
	}
	plainText := composeField{Name: "COMMENT", Type: "string", Required: true}
	tests := []struct {
		name      string
		field     composeField
		value     string
		script    string
		errorText string
	}{
		{name: "MCS rate", field: dataRate, value: "MCS0", script: "DLLWIFI_TEST|BRCM_PA_PREDICTION|DATA_RATE=MCS0|NULL|10000|NEXT|FAIL"},
		{name: "OFDM rate", field: dataRate, value: "OFDM6", script: "DLLWIFI_TEST|BRCM_PA_PREDICTION|DATA_RATE=OFDM6|NULL|10000|NEXT|FAIL"},
		{name: "CCK rate", field: dataRate, value: "CCK11", script: "DLLWIFI_TEST|BRCM_PA_PREDICTION|DATA_RATE=CCK11|NULL|10000|NEXT|FAIL"},
		{name: "plain integer", field: dataRate, value: "0", script: "DLLWIFI_TEST|BRCM_PA_PREDICTION|DATA_RATE=0|NULL|10000|NEXT|FAIL"},
		{name: "range still enforced", field: dataRate, value: "MCS100", errorText: "must be between 0 and 99"},
		{name: "unrelated prefix rejected", field: dataRate, value: "BAD7", errorText: "must be an integer"},
		{name: "named rates cannot span lines", field: dataRate, value: "MCS0\nOFDM6", errorText: "line break"},
		{name: "plain string cannot span lines", field: plainText, value: "abc\ndef", errorText: "line break"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := composeRequest{
				Parameters: map[string]string{tc.field.Name: tc.value},
				Criteria:   map[string]string{},
				TimeoutMs:  "10000",
				Flow:       "NEXT",
				OnFail:     "FAIL",
			}
			script, fieldErrors := validateAndEmit(fn, []composeField{tc.field}, nil, req)
			if tc.script != "" {
				if len(fieldErrors) != 0 {
					t.Fatalf("unexpected field errors: %#v", fieldErrors)
				}
				if script != tc.script {
					t.Fatalf("script mismatch\nwant: %s\n got: %s", tc.script, script)
				}
				return
			}
			if script != "" {
				t.Fatalf("unexpected emitted script: %s", script)
			}
			if got := fieldErrors[tc.field.Name]; !strings.Contains(got, tc.errorText) {
				t.Fatalf("error for %s = %q, want substring %q", tc.field.Name, got, tc.errorText)
			}
		})
	}
}
