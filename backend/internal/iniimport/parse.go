// Package iniimport parses executable rows from INI test-script bundles and
// additively enriches the device/function catalog from them.
package iniimport

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Row is one executable INI value in the seven- or eight-column form
// DEVICE|FUNCTION|PARAM|CRITERIA|WAIT|PASS|FAIL[|ERRCODE]. Only the first
// two columns feed the catalog; the remaining columns stay in Columns for
// diagnostics and future validation.
type Row struct {
	File         string
	Line         int
	Key          string
	Value        string
	Columns      []string
	DeviceToken  string
	FunctionName string
}

// MacroDefinition is a macro section header in macro_list.ini. The section
// name becomes a bare Function on the MACRO device; the executable rows in
// the section continue to be imported according to their own DEVICE tokens.
type MacroDefinition struct {
	File string
	Line int
	Name string
}

// SkippedRow records input that looked like a pipe row or executable row but
// cannot contribute to the catalog. Skips are data-quality facts, not fatal
// errors, matching the workbook importer's convention.
type SkippedRow struct {
	File   string
	Line   int
	Key    string
	Reason string
}

// ParseResult is the deterministic scan of one directory. Rows are in file
// name order, then line order.
type ParseResult struct {
	Files            int
	Rows             []Row
	MacroDefinitions []MacroDefinition
	Skipped          []SkippedRow
}

// ParseFile parses one INI file's contents. fileName is used only for
// diagnostics, so tests can pass a stable logical name.
func ParseFile(fileName, contents string) (rows []Row, skipped []SkippedRow) {
	contents = strings.TrimPrefix(contents, "\ufeff")
	lines := strings.Split(contents, "\n")
	for i, rawLine := range lines {
		lineNumber := i + 1
		line := strings.TrimSuffix(rawLine, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, ";") || strings.HasPrefix(trimmed, "//") {
			continue
		}
		value, key, ok := quotedAssignment(line)
		if !ok {
			if skipKey, reason, malformed := malformedPipeRow(line); malformed {
				skipped = append(skipped, SkippedRow{
					File:   fileName,
					Line:   lineNumber,
					Key:    skipKey,
					Reason: reason,
				})
			}
			continue
		}
		if !strings.Contains(value, "|") {
			continue
		}
		columns := splitColumns(value)
		if len(columns) < 2 {
			continue
		}
		if len(columns) != 7 && len(columns) != 8 {
			skipped = append(skipped, SkippedRow{
				File:   fileName,
				Line:   lineNumber,
				Key:    key,
				Reason: fmt.Sprintf("pipe row has %d columns (want 7 or 8)", len(columns)),
			})
			continue
		}
		rows = append(rows, Row{
			File:         fileName,
			Line:         lineNumber,
			Key:          key,
			Value:        value,
			Columns:      columns,
			DeviceToken:  columns[0],
			FunctionName: columns[1],
		})
	}
	return rows, skipped
}

// ParseDir scans the *.ini files immediately inside dir. The scan is
// deliberately non-recursive: a bundle's files live in one directory, and
// archived or generated subdirectories must not be picked up accidentally.
func ParseDir(dir string) (ParseResult, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ParseResult{}, fmt.Errorf("read INI directory: %w", err)
	}
	var out ParseResult
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".ini") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return out, fmt.Errorf("stat %s: %w", entry.Name(), err)
		}
		if !info.Mode().IsRegular() {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		contents, err := os.ReadFile(path)
		if err != nil {
			return out, fmt.Errorf("read %s: %w", entry.Name(), err)
		}
		out.Files++
		text := string(contents)
		rows, skipped := ParseFile(entry.Name(), text)
		out.Rows = append(out.Rows, rows...)
		out.MacroDefinitions = append(out.MacroDefinitions, ParseMacroDefinitions(entry.Name(), text)...)
		out.Skipped = append(out.Skipped, skipped...)
	}
	return out, nil
}

// ParseMacroDefinitions extracts macro section headers from contents, but
// only when fileName is exactly macro_list.ini (case-insensitive). Sections
// in MAIN_FLOW.ini are test items and must never be interpreted as macros.
func ParseMacroDefinitions(fileName, contents string) []MacroDefinition {
	if !strings.EqualFold(filepath.Base(fileName), "macro_list.ini") {
		return nil
	}
	contents = strings.TrimPrefix(contents, "\ufeff")
	var definitions []MacroDefinition
	for i, rawLine := range strings.Split(contents, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(rawLine, "\r"))
		if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "//") {
			continue
		}
		name, ok := macroSectionName(line)
		if !ok {
			continue
		}
		definitions = append(definitions, MacroDefinition{File: fileName, Line: i + 1, Name: name})
	}
	return definitions
}

// macroSectionName accepts a trimmed line only when it is a complete
// [NAME] section header. NAME may contain any text except ']'; surrounding
// whitespace inside the brackets is not part of the macro name.
func macroSectionName(line string) (string, bool) {
	if !strings.HasPrefix(line, "[") {
		return "", false
	}
	end := strings.Index(line, "]")
	if end <= 0 || strings.TrimSpace(line[end+1:]) != "" {
		return "", false
	}
	name := strings.TrimSpace(line[1:end])
	return name, name != ""
}

// quotedAssignment extracts the key and quoted value from a KEY = "value"
// line. Most rows end at the first closing quote. A few production rows carry
// literal quotes inside the PARAM column (for example SFIS WRITE_DATA_TO_SFIS
// rows); when non-comment text follows the first closing quote, the assignment
// instead continues through the outermost closing quote. Taking the first
// closing quote unconditionally would truncate those rows and misclassify
// them as malformed three-column values.
func quotedAssignment(line string) (value, key string, ok bool) {
	equals := strings.Index(line, "=")
	if equals < 0 {
		return "", "", false
	}
	key = cleanKey(line[:equals])
	afterEquals := line[equals+1:]
	firstQuoteOffset := strings.Index(afterEquals, `"`)
	if firstQuoteOffset < 0 {
		return "", key, false
	}
	firstQuote := equals + 1 + firstQuoteOffset
	afterFirstQuote := line[firstQuote+1:]
	firstCloseOffset := strings.Index(afterFirstQuote, `"`)
	if firstCloseOffset < 0 {
		return "", key, false
	}
	firstClose := firstQuote + 1 + firstCloseOffset
	endQuote := strings.LastIndex(line, `"`)
	// Normally the first closing quote terminates the value. If non-comment
	// text follows it, that quote is literal PARAM content instead (the SFIS
	// WRITE_DATA_TO_SFIS form), so the outermost closing quote terminates the
	// assignment. This also keeps a quote inside a trailing comment out of the
	// value. The distinction is unavoidably heuristic because the script
	// format does not escape embedded quotes; these files only need the two
	// forms above.
	if rest := strings.TrimSpace(line[firstClose+1:]); rest == "" || strings.HasPrefix(rest, ";") || strings.HasPrefix(rest, "//") {
		endQuote = firstClose
	}
	if endQuote <= firstQuote {
		return "", key, false
	}
	return line[firstQuote+1 : endQuote], key, true
}

// malformedPipeRow detects assignments that look like executable rows but
// failed quotedAssignment: an unterminated quoted value or a pipe row with
// no surrounding quotes. Row shape requires at least six pipes (seven
// columns); anything smaller is ordinary data and stays silent.
func malformedPipeRow(line string) (key, reason string, ok bool) {
	equals := strings.Index(line, "=")
	if equals < 0 {
		return "", "", false
	}
	rest := strings.TrimSpace(line[equals+1:])
	if strings.Count(rest, "|") < 6 {
		return "", "", false
	}
	key = cleanKey(line[:equals])
	if strings.HasPrefix(rest, "\"") {
		return key, "unterminated quoted pipe row", true
	}
	return key, "pipe row missing surrounding quotes", true
}

func splitColumns(value string) []string {
	parts := strings.Split(value, "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

// cleanKey removes the execution metadata suffixes that may be attached to
// a row label. Catalog extraction uses the value, not the key, but clean keys
// keep skip and dry-run diagnostics readable.
func cleanKey(raw string) string {
	key := strings.TrimSpace(raw)
	hash := strings.Index(key, "#")
	if hash < 0 {
		return key
	}
	suffix := strings.ToLower(key[hash+1:])
	if strings.HasPrefix(suffix, "retry:") || strings.HasPrefix(suffix, "errcode:") {
		return strings.TrimSpace(key[:hash])
	}
	return key
}
