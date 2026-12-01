// Package catalog holds the pure rules that place legacy catalog rows
// (dictionary definitions, links and examples) onto the Function that owns
// them, or turn them into review items. The rules in this file stay free of
// store/db dependencies so they can be tested without a database; write.go
// persists a Placement through store and must never import db.
package catalog

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"
)

type Function struct {
	ID                      int64
	Source, Interface, Name string
}

type Definition struct {
	Name, DeviceName, Description, Type, Unit, DefaultValue, AllowedValues, Cardinality, ValuePattern string
	HasDefault                                                                                        bool
}

type Link struct {
	ID                                                         int64
	Name, FunctionSource, FunctionName, DeviceName, SourceFile string
	Position                                                   *int64
	Required                                                   bool
	// Interface, when non-blank, names the owning Function exactly as
	// (FunctionSource, Interface, FunctionName); no Function there makes the
	// row a missing_function review item.
	Interface string
	// Inline, when non-nil, carries the definition values with the row and
	// the dictionary is not consulted.
	Inline *Definition
}

type ExampleIn struct {
	ID                                                        int64
	FunctionSource, FunctionName, DeviceName, Script, Meaning string
	// Interface has the same meaning as Link.Interface.
	Interface string
}

type Field struct {
	FunctionID int64
	Name       string
	Position   *int64
	Required   bool
	Def        Definition
	SourceFile string
}

type Example struct {
	FunctionID      int64
	Script, Meaning string
}

type ReviewItem struct {
	Key, Kind, Reason, FunctionSource, FunctionInterface, FunctionName, DeviceName, Name string
	Payload                                                                              map[string]any
}

type Input struct {
	Functions                     []Function
	Parameters, Criteria          []Definition
	ParameterLinks, CriteriaLinks []Link
	Examples                      []ExampleIn
}

type Placement struct {
	Parameters, Criteria []Field
	Examples             []Example
	Review               []ReviewItem
}

const (
	KindParameter = "parameter"
	KindCriterion = "criterion"
	KindExample   = "example"

	ReasonOrphan             = "orphan"
	ReasonCrossDevice        = "cross_device"
	ReasonAmbiguous          = "ambiguous"
	ReasonDuplicate          = "duplicate"
	ReasonUnlinkedDefinition = "unlinked_definition"
	ReasonMissingFunction    = "missing_function"
)

const sep = "\x1f"

// ItemKey returns the hex SHA-256 of parts joined by "\x1f".
func ItemKey(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, sep)))
	return hex.EncodeToString(sum[:])
}

// Place maps legacy rows to Function-owned rows or review items.
func Place(in Input) Placement {
	fns := map[string][]Function{}
	for _, f := range in.Functions {
		k := f.Source + sep + f.Name
		fns[k] = append(fns[k], f)
	}
	for _, c := range fns {
		sort.Slice(c, func(i, j int) bool { return c[i].ID < c[j].ID })
	}

	var out Placement
	rv := newReviewSet()

	out.Parameters = placeLinks(KindParameter, fns, in.Parameters, in.ParameterLinks, rv)
	out.Criteria = placeLinks(KindCriterion, fns, in.Criteria, in.CriteriaLinks, rv)
	out.Examples = placeExamples(fns, in.Examples, rv)

	out.Review = rv.sorted()
	return out
}

// owner applies the spec's placement rules. It returns the owning Function
// or the review reason. A non-blank iface is an exact placement.
func owner(candidates []Function, iface, device string) (Function, string) {
	if iface != "" {
		for _, f := range candidates {
			if f.Interface == iface {
				return f, ""
			}
		}
		return Function{}, ReasonMissingFunction
	}
	if len(candidates) == 0 {
		return Function{}, ReasonOrphan
	}
	for _, f := range candidates {
		if f.Interface == device {
			return f, ""
		}
	}
	if device == "" {
		if len(candidates) == 1 {
			return candidates[0], ""
		}
		return Function{}, ReasonAmbiguous
	}
	return Function{}, ReasonCrossDevice
}

// rank orders rows competing for the same (Function, name): an explicit
// interface beats an exact device scope, which beats any other scope.
func rank(iface, device string, f Function) int {
	switch {
	case iface != "":
		return 2
	case device == f.Interface:
		return 1
	}
	return 0
}

type placedLink struct {
	link  Link
	owner Function
	def   Definition
}

func placeLinks(kind string, fns map[string][]Function, defs []Definition, links []Link, rv *reviewSet) []Field {
	dict := map[string]Definition{}
	var dictOrder []string
	for _, d := range defs {
		k := d.Name + sep + d.DeviceName
		if _, ok := dict[k]; ok {
			continue
		}
		dict[k] = d
		dictOrder = append(dictOrder, k)
	}
	consumed := map[string]bool{}

	resolve := func(l Link) Definition {
		if l.Inline != nil {
			return *l.Inline
		}
		for _, k := range []string{l.Name + sep + l.DeviceName, l.Name + sep} {
			if d, ok := dict[k]; ok {
				consumed[k] = true
				return d
			}
		}
		return Definition{Name: l.Name, DeviceName: l.DeviceName, Type: "string", Cardinality: "SINGLE"}
	}

	sorted := append([]Link(nil), links...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].ID < sorted[j].ID })

	winners := map[groupKey]placedLink{}
	var groupOrder []groupKey
	var losers []placedLink
	for _, l := range sorted {
		def := resolve(l)
		f, reason := owner(fns[l.FunctionSource+sep+l.FunctionName], l.Interface, l.DeviceName)
		if reason != "" {
			rv.add(linkItem(kind, reason, l, l.Interface, def))
			continue
		}
		p := placedLink{link: l, owner: f, def: def}
		gk := groupKey{f.ID, l.Name}
		cur, ok := winners[gk]
		switch {
		case !ok:
			winners[gk] = p
			groupOrder = append(groupOrder, gk)
		case rank(l.Interface, l.DeviceName, f) > rank(cur.link.Interface, cur.link.DeviceName, cur.owner):
			// A better scope beats an earlier link.
			losers = append(losers, cur)
			winners[gk] = p
		default:
			losers = append(losers, p)
		}
	}
	for _, p := range losers {
		rv.add(linkItem(kind, ReasonDuplicate, p.link, p.owner.Interface, p.def))
	}

	for _, k := range dictOrder {
		if consumed[k] {
			continue
		}
		d := dict[k]
		payload := defPayload(d)
		payload["name"] = d.Name
		payload["device_name"] = d.DeviceName
		rv.add(ReviewItem{
			Key:        ItemKey(kind, ReasonUnlinkedDefinition, d.Name, d.DeviceName),
			Kind:       kind,
			Reason:     ReasonUnlinkedDefinition,
			DeviceName: d.DeviceName,
			Name:       d.Name,
			Payload:    payload,
		})
	}

	fields := make([]Field, 0, len(groupOrder))
	for _, gk := range groupOrder {
		p := winners[gk]
		fields = append(fields, Field{
			FunctionID: p.owner.ID,
			Name:       p.link.Name,
			Position:   p.link.Position,
			Required:   p.link.Required,
			Def:        p.def,
			SourceFile: p.link.SourceFile,
		})
	}
	sort.Slice(fields, func(i, j int) bool {
		if fields[i].FunctionID != fields[j].FunctionID {
			return fields[i].FunctionID < fields[j].FunctionID
		}
		return fields[i].Name < fields[j].Name
	})
	return fields
}

type placedExample struct {
	ex    ExampleIn
	owner Function
}

func placeExamples(fns map[string][]Function, examples []ExampleIn, rv *reviewSet) []Example {
	sorted := append([]ExampleIn(nil), examples...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].ID < sorted[j].ID })

	winners := map[groupKey]placedExample{}
	var groupOrder []groupKey
	var losers []placedExample
	for _, e := range sorted {
		f, reason := owner(fns[e.FunctionSource+sep+e.FunctionName], e.Interface, e.DeviceName)
		if reason != "" {
			rv.add(exampleItem(reason, e, e.Interface))
			continue
		}
		p := placedExample{ex: e, owner: f}
		gk := groupKey{f.ID, e.Script}
		cur, ok := winners[gk]
		switch {
		case !ok:
			winners[gk] = p
			groupOrder = append(groupOrder, gk)
		case rank(e.Interface, e.DeviceName, f) > rank(cur.ex.Interface, cur.ex.DeviceName, cur.owner):
			losers = append(losers, cur)
			winners[gk] = p
		default:
			losers = append(losers, p)
		}
	}
	for _, p := range losers {
		rv.add(exampleItem(ReasonDuplicate, p.ex, p.owner.Interface))
	}

	out := make([]Example, 0, len(groupOrder))
	for _, gk := range groupOrder {
		p := winners[gk]
		out = append(out, Example{FunctionID: p.owner.ID, Script: p.ex.Script, Meaning: p.ex.Meaning})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].FunctionID != out[j].FunctionID {
			return out[i].FunctionID < out[j].FunctionID
		}
		return out[i].Script < out[j].Script
	})
	return out
}

type groupKey struct {
	functionID int64
	name       string
}

func defPayload(d Definition) map[string]any {
	var def any
	if d.HasDefault {
		def = d.DefaultValue
	}
	return map[string]any{
		"description":    d.Description,
		"type":           d.Type,
		"unit":           d.Unit,
		"default_value":  def,
		"allowed_values": d.AllowedValues,
		"cardinality":    d.Cardinality,
		"value_pattern":  d.ValuePattern,
	}
}

func linkItem(kind, reason string, l Link, iface string, def Definition) ReviewItem {
	payload := defPayload(def)
	payload["function_source"] = l.FunctionSource
	payload["function_name"] = l.FunctionName
	payload["device_name"] = l.DeviceName
	payload["name"] = l.Name
	payload["required"] = l.Required
	payload["source_file"] = l.SourceFile
	if l.Position != nil {
		payload["position"] = *l.Position
	} else {
		payload["position"] = nil
	}
	return ReviewItem{
		Key:               itemKey(l.Interface, kind, reason, l.FunctionSource, l.FunctionName, l.DeviceName, l.Name),
		Kind:              kind,
		Reason:            reason,
		FunctionSource:    l.FunctionSource,
		FunctionInterface: iface,
		FunctionName:      l.FunctionName,
		DeviceName:        l.DeviceName,
		Name:              l.Name,
		Payload:           payload,
	}
}

func exampleItem(reason string, e ExampleIn, iface string) ReviewItem {
	return ReviewItem{
		Key:               itemKey(e.Interface, KindExample, reason, e.FunctionSource, e.FunctionName, e.DeviceName, e.Script),
		Kind:              KindExample,
		Reason:            reason,
		FunctionSource:    e.FunctionSource,
		FunctionInterface: iface,
		FunctionName:      e.FunctionName,
		DeviceName:        e.DeviceName,
		Name:              e.Script,
		Payload: map[string]any{
			"function_source": e.FunctionSource,
			"function_name":   e.FunctionName,
			"device_name":     e.DeviceName,
			"script":          e.Script,
			"meaning":         e.Meaning,
		},
	}
}

// itemKey appends a row's explicit interface to its coordinates, so rows
// without one keep the backfill's keys.
func itemKey(iface string, parts ...string) string {
	if iface != "" {
		parts = append(parts, iface)
	}
	return ItemKey(parts...)
}

// reviewSet keeps the first item per key, so legacy rows with identical
// coordinates collapse into one idempotent review item.
type reviewSet struct {
	byKey map[string]ReviewItem
}

func newReviewSet() *reviewSet { return &reviewSet{byKey: map[string]ReviewItem{}} }

func (s *reviewSet) add(item ReviewItem) {
	if _, ok := s.byKey[item.Key]; !ok {
		s.byKey[item.Key] = item
	}
}

func (s *reviewSet) sorted() []ReviewItem {
	out := make([]ReviewItem, 0, len(s.byKey))
	for _, it := range s.byKey {
		out = append(out, it)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}
