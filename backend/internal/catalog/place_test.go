package catalog

import "testing"

var (
	telnetOpen = Function{ID: 1, Source: "BUILT-IN", Interface: "TELNET", Name: "OPEN"}
	sshOpen    = Function{ID: 2, Source: "BUILT-IN", Interface: "SSH", Name: "OPEN"}
)

func link(id int64, name, device string) Link {
	return Link{ID: id, Name: name, FunctionSource: "BUILT-IN", FunctionName: "OPEN", DeviceName: device}
}

func onlyReview(t *testing.T, p Placement, reason string) ReviewItem {
	t.Helper()
	if len(p.Parameters) != 0 {
		t.Fatalf("expected no fields, got %+v", p.Parameters)
	}
	if len(p.Review) != 1 {
		t.Fatalf("expected one review item, got %+v", p.Review)
	}
	if p.Review[0].Reason != reason {
		t.Fatalf("reason = %q, want %q", p.Review[0].Reason, reason)
	}
	return p.Review[0]
}

func TestPlaceExactScope(t *testing.T) {
	p := Place(Input{
		Functions:      []Function{telnetOpen, sshOpen},
		ParameterLinks: []Link{link(1, "HOST", "TELNET")},
	})
	if len(p.Parameters) != 1 || p.Parameters[0].FunctionID != telnetOpen.ID {
		t.Fatalf("fields = %+v", p.Parameters)
	}
	if len(p.Review) != 0 {
		t.Fatalf("review = %+v", p.Review)
	}
}

func TestPlaceBlankScopeSingleFunction(t *testing.T) {
	p := Place(Input{
		Functions:      []Function{telnetOpen},
		ParameterLinks: []Link{link(1, "HOST", "")},
	})
	if len(p.Parameters) != 1 || p.Parameters[0].FunctionID != telnetOpen.ID {
		t.Fatalf("fields = %+v", p.Parameters)
	}
}

func TestPlaceBlankScopeAmbiguous(t *testing.T) {
	p := Place(Input{
		Functions:      []Function{telnetOpen, sshOpen},
		ParameterLinks: []Link{link(1, "HOST", "")},
	})
	item := onlyReview(t, p, "ambiguous")
	if item.Kind != "parameter" || item.Name != "HOST" || item.FunctionName != "OPEN" {
		t.Fatalf("item = %+v", item)
	}
}

func TestPlaceCrossDevice(t *testing.T) {
	p := Place(Input{
		Functions:      []Function{telnetOpen},
		ParameterLinks: []Link{link(1, "HOST", "GPIB")},
	})
	item := onlyReview(t, p, "cross_device")
	if item.DeviceName != "GPIB" {
		t.Fatalf("item = %+v", item)
	}
}

func TestPlaceOrphan(t *testing.T) {
	l := link(1, "HOST", "TELNET")
	l.FunctionName = "CLOSE"
	p := Place(Input{Functions: []Function{telnetOpen}, ParameterLinks: []Link{l}})
	onlyReview(t, p, "orphan")
}

func TestPlaceGlobalLinkOnGlobalFunction(t *testing.T) {
	global := Function{ID: 3, Source: "BUILT-IN", Interface: "", Name: "OPEN"}
	p := Place(Input{
		Functions:      []Function{global},
		ParameterLinks: []Link{link(1, "HOST", "")},
	})
	if len(p.Parameters) != 1 || p.Parameters[0].FunctionID != global.ID {
		t.Fatalf("fields = %+v", p.Parameters)
	}

	// Rule 2 applies before rule 4: a blank link matches the Global Function exactly.
	p = Place(Input{
		Functions:      []Function{telnetOpen, global},
		ParameterLinks: []Link{link(1, "HOST", "")},
	})
	if len(p.Parameters) != 1 || p.Parameters[0].FunctionID != global.ID {
		t.Fatalf("fields = %+v", p.Parameters)
	}
}

func TestPlaceDefinitionResolution(t *testing.T) {
	pos := int64(2)
	l := link(1, "HOST", "TELNET")
	l.Position = &pos
	l.Required = true
	l.SourceFile = "a.ini"
	p := Place(Input{
		Functions: []Function{telnetOpen},
		Parameters: []Definition{
			{Name: "HOST", DeviceName: "", Type: "string", Description: "global"},
			{Name: "HOST", DeviceName: "TELNET", Type: "ip", Description: "exact", DefaultValue: "1.2.3.4", HasDefault: true, Cardinality: "SINGLE"},
			{Name: "PORT", DeviceName: "", Type: "int", Description: "global port", Cardinality: "SINGLE"},
		},
		ParameterLinks: []Link{l, link(2, "PORT", "TELNET"), link(3, "USER", "TELNET")},
	})
	if len(p.Parameters) != 3 {
		t.Fatalf("fields = %+v", p.Parameters)
	}
	byName := map[string]Field{}
	for _, f := range p.Parameters {
		byName[f.Name] = f
	}
	host := byName["HOST"]
	if host.Def.Description != "exact" || host.Def.Type != "ip" || !host.Def.HasDefault || host.Def.DefaultValue != "1.2.3.4" {
		t.Fatalf("HOST def = %+v", host.Def)
	}
	if !host.Required || host.Position == nil || *host.Position != 2 || host.SourceFile != "a.ini" {
		t.Fatalf("HOST field = %+v", host)
	}
	if byName["PORT"].Def.Description != "global port" {
		t.Fatalf("PORT def = %+v", byName["PORT"].Def)
	}
	user := byName["USER"].Def
	if user.Type != "string" || user.Cardinality != "SINGLE" || user.HasDefault || user.Description != "" {
		t.Fatalf("USER def = %+v", user)
	}
	// The global HOST definition was not resolved by any link.
	if len(p.Review) != 1 || p.Review[0].Reason != "unlinked_definition" || p.Review[0].DeviceName != "" || p.Review[0].Name != "HOST" {
		t.Fatalf("review = %+v", p.Review)
	}
}

func TestPlaceInlineDefinition(t *testing.T) {
	l := link(1, "HOST", "TELNET")
	l.Inline = &Definition{Type: "ip", Cardinality: "MULTI", Description: "inline"}
	p := Place(Input{
		Functions:      []Function{telnetOpen},
		Parameters:     []Definition{{Name: "HOST", DeviceName: "TELNET", Type: "string"}},
		ParameterLinks: []Link{l},
	})
	if len(p.Parameters) != 1 || p.Parameters[0].Def.Description != "inline" || p.Parameters[0].Def.Type != "ip" {
		t.Fatalf("fields = %+v", p.Parameters)
	}
	if len(p.Review) != 1 || p.Review[0].Reason != "unlinked_definition" {
		t.Fatalf("review = %+v", p.Review)
	}
}

func TestPlaceDuplicatePrefersExactScope(t *testing.T) {
	p := Place(Input{
		Functions:      []Function{telnetOpen},
		ParameterLinks: []Link{link(1, "FREQ", ""), link(2, "FREQ", "TELNET")},
	})
	if len(p.Parameters) != 1 || p.Parameters[0].FunctionID != telnetOpen.ID {
		t.Fatalf("fields = %+v", p.Parameters)
	}
	if len(p.Review) != 1 {
		t.Fatalf("review = %+v", p.Review)
	}
	dup := p.Review[0]
	if dup.Reason != "duplicate" || dup.DeviceName != "" || dup.FunctionInterface != "TELNET" {
		t.Fatalf("duplicate = %+v", dup)
	}
}

func TestPlaceDuplicateLowerIDWins(t *testing.T) {
	a := link(5, "FREQ", "")
	a.SourceFile = "five"
	b := link(4, "FREQ", "")
	b.SourceFile = "four"
	p := Place(Input{Functions: []Function{telnetOpen}, ParameterLinks: []Link{a, b}})
	if len(p.Parameters) != 1 || p.Parameters[0].SourceFile != "four" {
		t.Fatalf("fields = %+v", p.Parameters)
	}
}

func TestPlaceCriteria(t *testing.T) {
	p := Place(Input{
		Functions:     []Function{telnetOpen},
		Parameters:    []Definition{{Name: "LIMIT", Type: "param"}},
		Criteria:      []Definition{{Name: "LIMIT", Type: "crit"}},
		CriteriaLinks: []Link{link(1, "LIMIT", "TELNET"), link(2, "LIMIT", "GPIB")},
	})
	if len(p.Criteria) != 1 || p.Criteria[0].Def.Type != "crit" {
		t.Fatalf("criteria = %+v", p.Criteria)
	}
	kinds := map[string]string{}
	for _, r := range p.Review {
		kinds[r.Reason] = r.Kind
	}
	if len(p.Review) != 2 || kinds["cross_device"] != "criterion" || kinds["unlinked_definition"] != "parameter" {
		t.Fatalf("review = %+v", p.Review)
	}
}

func TestPlaceUnlinkedDefinition(t *testing.T) {
	p := Place(Input{
		Functions:  []Function{telnetOpen},
		Parameters: []Definition{{Name: "SPARE", DeviceName: "TELNET", Type: "int", Cardinality: "SINGLE"}},
	})
	if len(p.Parameters) != 0 || len(p.Review) != 1 {
		t.Fatalf("placement = %+v", p)
	}
	item := p.Review[0]
	if item.Reason != "unlinked_definition" || item.Kind != "parameter" || item.Name != "SPARE" || item.DeviceName != "TELNET" {
		t.Fatalf("item = %+v", item)
	}
	if item.Payload["type"] != "int" {
		t.Fatalf("payload = %+v", item.Payload)
	}
	if item.Key != ItemKey("parameter", "unlinked_definition", "SPARE", "TELNET") {
		t.Fatalf("key = %s", item.Key)
	}
}

func TestPlaceReviewPayload(t *testing.T) {
	pos := int64(7)
	l := link(1, "HOST", "GPIB")
	l.Position = &pos
	l.Required = true
	l.SourceFile = "x.ini"
	p := Place(Input{
		Functions:      []Function{telnetOpen},
		Parameters:     []Definition{{Name: "HOST", DeviceName: "GPIB", Type: "ip", Unit: "u", AllowedValues: "a|b", Cardinality: "SINGLE", ValuePattern: ".*", Description: "d"}},
		ParameterLinks: []Link{l},
	})
	item := onlyReview(t, p, "cross_device")
	want := map[string]any{
		"function_source": "BUILT-IN", "function_name": "OPEN", "device_name": "GPIB", "name": "HOST",
		"position": int64(7), "required": true, "source_file": "x.ini", "description": "d", "type": "ip",
		"unit": "u", "allowed_values": "a|b", "cardinality": "SINGLE", "value_pattern": ".*",
	}
	for k, v := range want {
		if item.Payload[k] != v {
			t.Fatalf("payload[%s] = %#v, want %#v", k, item.Payload[k], v)
		}
	}
	if v, ok := item.Payload["default_value"]; !ok || v != nil {
		t.Fatalf("default_value must be present and nil, got %#v", v)
	}
	if item.Key != ItemKey("parameter", "cross_device", "BUILT-IN", "OPEN", "GPIB", "HOST") {
		t.Fatalf("key = %s", item.Key)
	}
}

func TestPlaceExamples(t *testing.T) {
	ex := func(id int64, device, script string) ExampleIn {
		return ExampleIn{ID: id, FunctionSource: "BUILT-IN", FunctionName: "OPEN", DeviceName: device, Script: script, Meaning: "m"}
	}
	p := Place(Input{
		Functions: []Function{telnetOpen, sshOpen},
		Examples: []ExampleIn{
			ex(1, "", "OPEN A"),
			ex(2, "", "OPEN B"),
			ex(3, "GPIB", "OPEN C"),
			ex(4, "SSH", "OPEN D"),
			ex(5, "TELNET", "OPEN A"),
			ex(6, "TELNET", "OPEN E"),
		},
	})
	// OPEN A at blank scope is ambiguous (two candidates), so the TELNET one is owned.
	if len(p.Examples) != 3 {
		t.Fatalf("examples = %+v", p.Examples)
	}
	if p.Examples[0].FunctionID != telnetOpen.ID || p.Examples[0].Script != "OPEN A" || p.Examples[1].Script != "OPEN E" || p.Examples[2].FunctionID != sshOpen.ID {
		t.Fatalf("examples = %+v", p.Examples)
	}
	reasons := map[string]int{}
	for _, r := range p.Review {
		if r.Kind != "example" {
			t.Fatalf("kind = %q", r.Kind)
		}
		reasons[r.Reason]++
	}
	if len(p.Review) != 3 || reasons["ambiguous"] != 2 || reasons["cross_device"] != 1 {
		t.Fatalf("review = %+v", p.Review)
	}
	for _, r := range p.Review {
		if r.Name == "OPEN C" && (r.Payload["script"] != "OPEN C" || r.Payload["meaning"] != "m") {
			t.Fatalf("payload = %+v", r.Payload)
		}
	}
}

func TestPlaceExampleDuplicate(t *testing.T) {
	p := Place(Input{
		Functions: []Function{telnetOpen},
		Examples: []ExampleIn{
			{ID: 2, FunctionSource: "BUILT-IN", FunctionName: "OPEN", DeviceName: "TELNET", Script: "OPEN A", Meaning: "exact"},
			{ID: 1, FunctionSource: "BUILT-IN", FunctionName: "OPEN", DeviceName: "", Script: "OPEN A", Meaning: "blank"},
		},
	})
	if len(p.Examples) != 1 || p.Examples[0].Meaning != "exact" {
		t.Fatalf("examples = %+v", p.Examples)
	}
	if len(p.Review) != 1 || p.Review[0].Reason != "duplicate" || p.Review[0].Payload["meaning"] != "blank" {
		t.Fatalf("review = %+v", p.Review)
	}
}

func TestPlaceDeterministicOrder(t *testing.T) {
	p := Place(Input{
		Functions:      []Function{sshOpen, telnetOpen},
		ParameterLinks: []Link{link(3, "B", "SSH"), link(1, "Z", "TELNET"), link(2, "A", "TELNET"), link(4, "Q", "GPIB"), link(5, "R", "")},
	})
	got := []string{}
	for _, f := range p.Parameters {
		got = append(got, f.Name)
	}
	if len(got) != 3 || got[0] != "A" || got[1] != "Z" || got[2] != "B" {
		t.Fatalf("order = %v", got)
	}
	if len(p.Review) != 2 || p.Review[0].Key > p.Review[1].Key {
		t.Fatalf("review not sorted by key: %+v", p.Review)
	}
}

func TestItemKeyStable(t *testing.T) {
	a := ItemKey("parameter", "orphan", "BUILT-IN", "OPEN", "TELNET", "HOST")
	b := ItemKey("parameter", "orphan", "BUILT-IN", "OPEN", "TELNET", "HOST")
	c := ItemKey("parameter", "cross_device", "BUILT-IN", "OPEN", "TELNET", "HOST")
	if a != b {
		t.Fatalf("keys differ: %s %s", a, b)
	}
	if a == c {
		t.Fatal("different reasons gave the same key")
	}
	if len(a) != 64 {
		t.Fatalf("key length = %d", len(a))
	}
	if ItemKey("ab", "c") == ItemKey("a", "bc") {
		t.Fatal("separator not applied")
	}
}

func TestPlaceExplicitInterface(t *testing.T) {
	exact := link(2, "HOST", "")
	exact.Interface = "SSH"
	exact.Inline = &Definition{Name: "HOST", Type: "int"}
	p := Place(Input{
		Functions:      []Function{telnetOpen, sshOpen},
		ParameterLinks: []Link{link(1, "HOST", "SSH"), exact},
	})
	if len(p.Parameters) != 1 || p.Parameters[0].FunctionID != sshOpen.ID || p.Parameters[0].Def.Type != "int" {
		t.Fatalf("fields = %+v", p.Parameters)
	}
	if len(p.Review) != 1 || p.Review[0].Reason != "duplicate" || p.Review[0].DeviceName != "SSH" {
		t.Fatalf("review = %+v", p.Review)
	}
}

func TestPlaceMissingFunction(t *testing.T) {
	l := link(1, "HOST", "")
	l.Interface = "GPIB"
	usb := link(2, "HOST", "")
	usb.Interface = "USB"
	e := ExampleIn{ID: 1, FunctionSource: "BUILT-IN", FunctionName: "OPEN", Interface: "GPIB", Script: "OPEN|x"}
	p := Place(Input{Functions: []Function{telnetOpen}, ParameterLinks: []Link{l, usb}, Examples: []ExampleIn{e}})
	// Distinct interfaces must yield distinct item keys.
	if len(p.Parameters) != 0 || len(p.Examples) != 0 || len(p.Review) != 3 {
		t.Fatalf("placement = %+v", p)
	}
	for _, item := range p.Review {
		if item.Reason != ReasonMissingFunction || (item.FunctionInterface != "GPIB" && item.FunctionInterface != "USB") {
			t.Fatalf("item = %+v", item)
		}
	}
}
