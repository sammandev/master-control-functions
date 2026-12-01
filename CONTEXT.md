# Web Program Functions Database

A CRUD web application over the script-definition knowledge workbook (`.dev-reference/Master_Control_V2_Script_Definition_Knowledge.xlsx`). It manages the definitions of test-script functions, their parameters and criteria, and usage examples, with the workbook as a repeatable upsert source.

## Language

### Core entities

**Function**:
A single test-script command, uniquely identified by `(source, interface, name)`. Its `interface` is the Device that owns it. New Functions require a named Device; blank interfaces may remain only as legacy Global Functions awaiting review.
_Avoid_: command, method, API call

**Source**:
Where a Function is implemented. One of `BUILT-IN` or `DLL`.

**Interface**:
An alias for Device ownership. Function records retain the field name `interface` for API and workbook compatibility; it does not identify a separate catalog.

**Device**:
A named execution context, such as TELNET, GPIB or WIFI_TEST. Device, Device Name and Interface refer to the same concept. A Device can be **registered** before it has content, or **derived** from Function interfaces and Troubleshooting guide scopes. Blank means Global. Names are trimmed and uppercased when saved. A rename preserves structured references; saved script text is unchanged.
_Avoid_: scope (as a user-facing term)

**Device scope**:
The Device a Sequence step or Troubleshooting guide applies to. It uses the same Device names as a Function's `interface`. Blank means Global/shared.

**Parameter**:
A Function-owned input definition: name, position, required flag, type, unit, default, allowed values, cardinality, pattern and description. The same name on two Functions is independent; editing one never changes the other.

**Criterion**:
A Function-owned verification threshold definition, with the same ownership and editing rules as a Parameter.

**Example**:
A Function-owned usage record: one pipe-delimited script string plus a human "meaning". Examples demonstrating Criteria remain usages of their owning Function.

### Data-quality terms

**Review item**:
A legacy parameter, criterion or example row that cannot be placed on exactly one Function during migration or import. Review items are explicitly assigned to a Function or discarded; they are never dropped silently. Legacy Global Functions also appear in review until moved to a named Device.

**Normalization**:
Import-time fixes applied deterministically to source data (e.g. `GoldenKV` → `GOLDENKV`, `text_execution` → `test_execution`), recorded in a change log.

### App-specific terms

**Composer**:
The form-driven tool on a Function page that emits that Function's script string from parameter/criteria values; its output can be saved as an Example. Emission is server-owned.
_Avoid_: script builder

**Export**:
Regenerating the complete six-sheet workbook from the application database in the extended lossless layout, including each row's owning `function_interface`; legacy-layout workbooks remain importable.
_Avoid_: dump

**Troubleshooting category**:
A managed classification for the testing or operating stage where a troubleshooting guide applies. Guides reference a stable key; labels may be renamed.

**Troubleshooting project**:
A managed project label that can be assigned to any number of troubleshooting guides. A guide can belong to multiple projects.

**Troubleshooting group**:
The guides sharing the same Device, Function name and troubleshooting category, including Global Devices and unassigned Function names.

**Taxonomy reassignment**:
An atomic operation that moves all guides from one custom troubleshooting category to a replacement category, then deletes the source category. Deleting a project removes its assignments without deleting guides.

### Sequences

**Sequence**:
A named, ordered set of Sequence steps stored in the app. Web-native: it never enters the workbook's six sheets. Identified by a unique name.
_Avoid_: program, macro, script (a script is a single Function's string)

**Sequence step**:
One ordered row of a Sequence: a Function reference (by source, interface, name) plus parameter/criteria values, per-step timeout/flow/on-fail, device scope, and an optional note. Steps are the source of truth; the sequence's emitted text is always generated from them, never parsed back.
_Avoid_: line, command
