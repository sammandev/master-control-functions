package api

import "testing"

func TestRankHit(t *testing.T) {
	cases := []struct {
		title, q string
		want     int
	}{
		{"TX_POWER", "tx_power", 0},
		{"TX_POWER", "  TX_POWER ", 0},
		{"TX_POWER", "tx", 1},
		{"RX_TX_POWER", "tx", 2},
		{"RX_POWER", "tx", 3}, // matched on another field only
	}
	for _, tc := range cases {
		if got := rankHit(tc.title, tc.q); got != tc.want {
			t.Errorf("rankHit(%q, %q) = %d, want %d", tc.title, tc.q, got, tc.want)
		}
	}
}

func TestRankHitsStableByTitle(t *testing.T) {
	hits := []searchHit{
		{Title: "B_TX"}, {Title: "tx"}, {Title: "A_TX"}, {Title: "TX_B"}, {Title: "TX_A"},
	}
	got := rankHits(hits, "tx", 4)
	want := []string{"tx", "TX_A", "TX_B", "A_TX"}
	if len(got) != len(want) {
		t.Fatalf("got %d hits, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].Title != want[i] {
			t.Fatalf("order = %v, want %v", got, want)
		}
	}
}

func TestSearchHref(t *testing.T) {
	fn := int64(7)
	cases := []struct {
		name string
		got  string
		want string
	}{
		{"device", deviceHrefFor("TEST PROGRAM"), "/devices/TEST%20PROGRAM"},
		{"global device", deviceHrefFor(""), "/devices/_global"},
		{"device escapes", deviceHrefFor("A&B/C?"), "/devices/A%26B%2FC%3F"},
		{"function", functionHref("WIFI_TEST", fn), "/devices/WIFI_TEST?function=7"},
		{"global function", functionHref("", fn), "/devices/_global?function=7"},
		{"parameter", fieldHref("WIFI_TEST", fn, "parameters", 3), "/devices/WIFI_TEST?function=7&tab=parameters&field=3"},
		{"criterion", fieldHref("WIFI_TEST", fn, "criteria", 4), "/devices/WIFI_TEST?function=7&tab=criteria&field=4"},
		{"example", exampleHref("WIFI_TEST", fn, 5), "/devices/WIFI_TEST?function=7&tab=examples&example=5"},
		{"sequence", sequenceHref(9), "/sequences/9"},
		{"troubleshooting", troubleshootingHref(11), "/troubleshooting?guide=11"},
		{"review", reviewHref(12), "/review?item=12"},
	}
	for _, tc := range cases {
		if tc.got != tc.want {
			t.Errorf("%s href = %q, want %q", tc.name, tc.got, tc.want)
		}
	}
}

func TestSearchLimit(t *testing.T) {
	cases := map[string]int{"": 8, "abc": 8, "0": 8, "-3": 8, "1": 1, "20": 20, "21": 20, "999": 20}
	for raw, want := range cases {
		if got := searchLimit(raw); got != want {
			t.Errorf("searchLimit(%q) = %d, want %d", raw, got, want)
		}
	}
}
