package iniimport

import (
	"strings"
)

// CatalogDevice is the device-catalog state the importer needs. Registered
// distinguishes rows in the devices registry from names derived only through
// existing Function interfaces. HasSource distinguishes a NULL registry
// source from the empty string.
type CatalogDevice struct {
	Name       string
	Source     string
	HasSource  bool
	Registered bool
}

// CatalogFunction is the natural-key membership information needed to keep
// the import additive. Name comparisons are case-insensitive because INI
// scripts use mixed casing for cataloged control functions and the snippet
// validator compares names case-insensitively; the importer still preserves
// the first-seen spelling for rows it creates.
type CatalogFunction struct {
	Source    string
	Interface string
	Name      string
}

// Catalog is a point-in-time view of catalog state relevant to planning.
type Catalog struct {
	Devices   []CatalogDevice
	Functions []CatalogFunction
}

// DeviceResolution describes how one raw DEVICE token resolves. DeviceName
// is the canonical catalog spelling (or the canonical spelling chosen for a
// new device), while Source is the effective source functions created for
// that device must carry: existing catalog metadata when present, otherwise
// the source implied by the token's DLL prefix form.
type DeviceResolution struct {
	DeviceName       string
	Source           string
	Existing         bool
	Registered       bool
	CatalogHasSource bool
	DLLPrefix        bool
	TestProgram      bool
}

// DeviceInsert is one planned registry insert.
type DeviceInsert struct {
	Name       string
	Source     string
	Token      string
	File       string
	Line       int
	References int
}

// SourceBackfill is the only update this importer permits: filling a device
// source that is currently NULL. Existing non-NULL metadata is never changed.
type SourceBackfill struct {
	Name       string
	Source     string
	Token      string
	File       string
	Line       int
	References int
}

// FunctionInsert is one planned bare Function row. Interface is the resolved
// Device name; Source matches the effective device source. MacroDefinition
// distinguishes rows derived from macro_list.ini section headers from rows
// referenced by executable DEVICE columns.
type FunctionInsert struct {
	Source          string
	Interface       string
	Name            string
	Token           string
	File            string
	Line            int
	References      int
	MacroDefinition bool
}

// Plan is the complete additive write plan. Its order is deterministic:
// executable-row reference order, followed by macro definitions in file order.
type Plan struct {
	ExecutableRows   int
	CatalogRows      int
	MacroDefinitions int
	Devices          []DeviceInsert
	SourceBackfills  []SourceBackfill
	Functions        []FunctionInsert
	Skipped          []SkippedRow
}

// ResolveDeviceToken applies the INI device-token rules in order:
//
//  1. Test Program spelling variants normalize to TEST PROGRAM.
//  2. An exact case-insensitive catalog match wins, even if that catalog
//     device itself starts with DLL.
//  3. A case-insensitive match after stripping a leading DLL wins.
//  4. Otherwise the token (or its DLL-stripped remainder) is a new-device
//     candidate, canonicalized to upper-case per the Device naming rule.
//
// Source inference is separate from device matching: a token written in the
// concatenated DLL form implies DLL; any other new or NULL-source device is
// BUILT-IN. A non-NULL catalog source always wins for functions.
func ResolveDeviceToken(token string, devices []CatalogDevice) DeviceResolution {
	normalized := strings.TrimSpace(token)
	testProgram := isTestProgramToken(normalized)
	if testProgram {
		normalized = "TEST PROGRAM"
	}
	stripped, dllPrefix := splitDLLPrefix(normalized)
	inferred := "BUILT-IN"
	if dllPrefix {
		inferred = "DLL"
	}

	if device, ok := lookupDevice(devices, normalized); ok {
		return resolutionFor(device, inferred, dllPrefix, testProgram)
	}
	if dllPrefix {
		if device, ok := lookupDevice(devices, stripped); ok {
			return resolutionFor(device, inferred, dllPrefix, testProgram)
		}
		normalized = stripped
	}

	return DeviceResolution{
		DeviceName:  strings.ToUpper(strings.TrimSpace(normalized)),
		Source:      inferred,
		DLLPrefix:   dllPrefix,
		TestProgram: testProgram,
	}
}

func resolutionFor(device CatalogDevice, inferred string, dllPrefix, testProgram bool) DeviceResolution {
	source := inferred
	if device.HasSource {
		source = device.Source
	}
	return DeviceResolution{
		DeviceName:       device.Name,
		Source:           source,
		Existing:         true,
		Registered:       device.Registered,
		CatalogHasSource: device.HasSource,
		DLLPrefix:        dllPrefix,
		TestProgram:      testProgram,
	}
}

func isTestProgramToken(token string) bool {
	return strings.EqualFold(strings.Join(strings.Fields(token), ""), "testprogram")
}

func splitDLLPrefix(token string) (stripped string, ok bool) {
	if len(token) > len("DLL") && strings.EqualFold(token[:len("DLL")], "DLL") {
		return token[len("DLL"):], true
	}
	return token, false
}

func lookupDevice(devices []CatalogDevice, name string) (CatalogDevice, bool) {
	index := lookupDeviceIndex(devices, name)
	if index < 0 {
		return CatalogDevice{}, false
	}
	return devices[index], true
}

func lookupDeviceIndex(devices []CatalogDevice, name string) int {
	key := deviceKey(name)
	fallback := -1
	for i, device := range devices {
		if deviceKey(device.Name) != key {
			continue
		}
		if device.Name == strings.TrimSpace(name) {
			return i
		}
		// Case-only duplicates should not exist because Device names are
		// canonical upper-case. If legacy data nevertheless has them, prefer
		// a registered row deterministically, then the input order.
		if fallback < 0 || (!devices[fallback].Registered && device.Registered) {
			fallback = i
		}
	}
	return fallback
}

func deviceKey(name string) string {
	return strings.ToUpper(strings.TrimSpace(name))
}

func functionKey(source, device, name string) string {
	// The device spelling stays exact: interface is the ownership value the
	// API filter matches. Function names are case-insensitive in INI usage.
	return strings.ToUpper(strings.TrimSpace(source)) + "\x00" +
		device + "\x00" + strings.ToUpper(strings.TrimSpace(name))
}

// BuildPlan resolves every executable row against catalog and returns only
// additive operations. It maintains a working copy of the device list while
// planning, so a device created for an early row is the resolution target for
// later rows in the same run. No existing Function or non-NULL device metadata
// is ever modified.
func BuildPlan(parsed ParseResult, catalog Catalog) Plan {
	plan := Plan{
		ExecutableRows: len(parsed.Rows),
		Skipped:        append([]SkippedRow(nil), parsed.Skipped...),
	}
	workingDevices := append([]CatalogDevice(nil), catalog.Devices...)
	existingFunctions := map[string]bool{}
	for _, fn := range catalog.Functions {
		existingFunctions[functionKey(fn.Source, fn.Interface, fn.Name)] = true
	}
	plannedDevices := map[string]int{}
	plannedBackfills := map[string]int{}
	plannedFunctions := map[string]int{}

	// addReference resolves one device/function reference and plans only the
	// missing rows. Macro definitions deliberately use the same path as
	// executable references: they own device MACRO, infer or retain its source
	// through the normal rules, and deduplicate by (source, interface, name).
	addReference := func(row Row, token, functionName string, macroDefinition bool) {
		resolution := ResolveDeviceToken(token, workingDevices)
		deviceIndex := lookupDeviceIndex(workingDevices, resolution.DeviceName)
		deviceKey := deviceKey(resolution.DeviceName)
		if index, ok := plannedDevices[deviceKey]; ok {
			plan.Devices[index].References++
		}
		if index, ok := plannedBackfills[deviceKey]; ok {
			plan.SourceBackfills[index].References++
		}
		if !resolution.Registered {
			if _, ok := plannedDevices[deviceKey]; !ok {
				plannedDevices[deviceKey] = len(plan.Devices)
				plan.Devices = append(plan.Devices, DeviceInsert{
					Name:       resolution.DeviceName,
					Source:     resolution.Source,
					Token:      token,
					File:       row.File,
					Line:       row.Line,
					References: 1,
				})
			}
			if deviceIndex >= 0 {
				workingDevices[deviceIndex].Registered = true
				workingDevices[deviceIndex].Source = resolution.Source
				workingDevices[deviceIndex].HasSource = true
			} else {
				workingDevices = append(workingDevices, CatalogDevice{
					Name:       resolution.DeviceName,
					Source:     resolution.Source,
					HasSource:  true,
					Registered: true,
				})
			}
		} else if !resolution.CatalogHasSource {
			if _, ok := plannedBackfills[deviceKey]; !ok {
				plannedBackfills[deviceKey] = len(plan.SourceBackfills)
				plan.SourceBackfills = append(plan.SourceBackfills, SourceBackfill{
					Name:       resolution.DeviceName,
					Source:     resolution.Source,
					Token:      token,
					File:       row.File,
					Line:       row.Line,
					References: 1,
				})
			}
			if deviceIndex >= 0 {
				workingDevices[deviceIndex].Source = resolution.Source
				workingDevices[deviceIndex].HasSource = true
			}
		} else if resolution.Registered && resolution.CatalogHasSource {
			// Existing metadata wins. No operation is needed for the device.
		}

		key := functionKey(resolution.Source, resolution.DeviceName, functionName)
		if existingFunctions[key] {
			return
		}
		if index, ok := plannedFunctions[key]; ok {
			plan.Functions[index].References++
			return
		}
		plannedFunctions[key] = len(plan.Functions)
		plan.Functions = append(plan.Functions, FunctionInsert{
			Source:          resolution.Source,
			Interface:       resolution.DeviceName,
			Name:            functionName,
			Token:           token,
			File:            row.File,
			Line:            row.Line,
			References:      1,
			MacroDefinition: macroDefinition,
		})
	}

	for _, row := range parsed.Rows {
		token := strings.TrimSpace(row.DeviceToken)
		if strings.EqualFold(token, "macro") {
			plan.Skipped = append(plan.Skipped, skipRow(row, "macro row"))
			continue
		}
		if token == "" {
			plan.Skipped = append(plan.Skipped, skipRow(row, "empty device"))
			continue
		}
		functionName := strings.TrimSpace(row.FunctionName)
		if functionName == "" {
			plan.Skipped = append(plan.Skipped, skipRow(row, "empty function"))
			continue
		}
		plan.CatalogRows++
		addReference(row, token, functionName, false)
	}

	plan.MacroDefinitions = len(parsed.MacroDefinitions)
	for _, macro := range parsed.MacroDefinitions {
		// A section header is not an executable row, but it is represented as
		// a row-shaped provenance record so inserts report the exact file/line.
		row := Row{
			File:         macro.File,
			Line:         macro.Line,
			Key:          "[" + macro.Name + "]",
			DeviceToken:  "MACRO",
			FunctionName: macro.Name,
		}
		addReference(row, "MACRO", macro.Name, true)
	}
	return plan
}

func skipRow(row Row, reason string) SkippedRow {
	return SkippedRow{File: row.File, Line: row.Line, Key: row.Key, Reason: reason}
}
