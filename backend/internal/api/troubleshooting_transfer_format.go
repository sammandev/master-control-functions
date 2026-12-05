package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/xuri/excelize/v2"
)

type troubleshootingTransferGuide struct {
	ID *int64 `json:"id,omitempty"`
	troubleshootingBody
	issues []string
}

type troubleshootingTransfer struct {
	Guides []troubleshootingTransferGuide `json:"guides"`
	issues []string
}

var transferGuideHeaders = []string{"guide_ref", "id", "title", "description", "category", "project_keys", "symptom", "root_cause", "final_solution", "device_name", "function_name", "test_log_normal", "test_log_debug", "notes", "scope_tags"}
var transferStepHeaders = []string{"guide_ref", "step_no", "title", "instruction", "script_snippet", "verification"}

var transferGuideFieldLabels = []string{"Guide Reference", "ID", "Title", "Description", "Category", "Stations", "Symptom", "Root Cause", "Final Solution", "Device", "Function", "Normal Test Log", "Debug Test Log", "Notes", "Scope Tags"}
var transferStepFieldLabels = []string{"Guide Reference", "Step Number", "Title", "Instruction", "Snippet", "Verification"}

var optionalTransferGuideHeaders = []string{"description", "project_keys", "final_solution", "test_log_normal", "test_log_debug", "notes", "scope_tags"}

func mergeLegacyTestLog(normal, legacy string) (string, string) {
	if legacy == "" || legacy == normal {
		return normal, ""
	}
	if normal == "" {
		return legacy, ""
	}
	return normal, "test_log_indication conflicts with test_log_normal; keep only test_log_normal"
}

type troubleshootingXLSXCellLimitError struct {
	guide string
	field string
}

func (e *troubleshootingXLSXCellLimitError) Error() string {
	return fmt.Sprintf("Guide %s: %s exceeds Excel's 32,767-character cell limit. Export as JSON instead.", e.guide, e.field)
}

func parseTroubleshootingTransfer(r io.Reader, format string) (troubleshootingTransfer, error) {
	switch format {
	case "json":
		d := json.NewDecoder(r)
		d.DisallowUnknownFields()
		var doc troubleshootingTransfer
		var input struct {
			Guides []struct {
				ID                json.RawMessage `json:"id"`
				ObsoleteSeverity  json.RawMessage `json:"severity"`
				ObsoleteErrorCode json.RawMessage `json:"error_code"`
				LegacyTestLog     string          `json:"test_log_indication"`
				troubleshootingBody
			} `json:"guides"`
		}
		if err := d.Decode(&input); err != nil {
			return doc, fmt.Errorf("invalid JSON: %w", err)
		}
		if d.Decode(new(any)) != io.EOF || input.Guides == nil {
			return doc, errors.New("expected one JSON object containing a guides array")
		}
		doc.Guides = make([]troubleshootingTransferGuide, 0, len(input.Guides))
		for _, item := range input.Guides {
			guide := troubleshootingTransferGuide{troubleshootingBody: item.troubleshootingBody}
			var conflict string
			guide.TestLogNormal, conflict = mergeLegacyTestLog(guide.TestLogNormal, item.LegacyTestLog)
			if conflict != "" {
				guide.issues = append(guide.issues, conflict)
			}
			guide.ProjectKeys = normalizeTroubleshootingProjects(guide.ProjectKeys)
			if item.ID != nil {
				var id int64
				if err := json.Unmarshal(item.ID, &id); err != nil || id <= 0 {
					guide.issues = append(guide.issues, "id must be a positive integer")
				} else {
					guide.ID = &id
				}
			}
			doc.Guides = append(doc.Guides, guide)
		}
		return doc, nil
	case "xlsx":
		return readTroubleshootingXLSX(r)
	default:
		return troubleshootingTransfer{}, errors.New("choose a .json or .xlsx file")
	}
}

func transferSheet(book *excelize.File, name string, expected []string) ([][]string, map[string]int, error) {
	i, err := book.GetSheetIndex(name)
	if err != nil || i < 0 {
		return nil, nil, fmt.Errorf("missing %s sheet", name)
	}
	rows, err := book.GetRows(name, excelize.Options{RawCellValue: true})
	if err != nil {
		return nil, nil, fmt.Errorf("%s sheet: %w", name, err)
	}
	if len(rows) == 0 {
		return nil, nil, fmt.Errorf("%s sheet is missing columns: %s", name, strings.Join(expected, ", "))
	}
	cols, err := troubleshootingTransferColumns(rows[0], expected)
	if err != nil {
		return nil, nil, fmt.Errorf("%s sheet: %w", name, err)
	}
	return rows[1:], cols, nil
}

func troubleshootingTransferColumns(headers, expected []string) (map[string]int, error) {
	cols := make(map[string]int)
	var problems []string
	for i, header := range headers {
		header = strings.TrimSpace(header)
		if header == "" {
			continue
		}
		if _, exists := cols[header]; exists {
			problems = append(problems, fmt.Sprintf("repeats column %q", header))
		} else if !slices.Contains(expected, header) && header != "severity" && header != "error_code" && header != "test_log_indication" {
			problems = append(problems, fmt.Sprintf("unknown column %q", header))
		}
		cols[header] = i
	}
	for _, header := range expected {
		if _, exists := cols[header]; !exists && !slices.Contains(optionalTransferGuideHeaders, header) {
			problems = append(problems, fmt.Sprintf("missing column %q", header))
		}
	}
	if len(problems) > 0 {
		return nil, errors.New(strings.Join(problems, "; "))
	}
	return cols, nil
}

func transferCell(row []string, cols map[string]int, name string) string {
	if i, exists := cols[name]; exists && i < len(row) {
		return row[i]
	}
	return ""
}

func optionalTransferCell(row []string, cols map[string]int, name string) *string {
	if _, exists := cols[name]; !exists {
		return nil
	}
	value := transferCell(row, cols, name)
	return &value
}

func emptyTransferRow(row []string) bool {
	for _, cell := range row {
		if strings.TrimSpace(cell) != "" {
			return false
		}
	}
	return true
}

func readTroubleshootingXLSX(r io.Reader) (troubleshootingTransfer, error) {
	doc := troubleshootingTransfer{Guides: []troubleshootingTransferGuide{}}
	book, err := excelize.OpenReader(r, excelize.Options{UnzipSizeLimit: 32 << 20})
	if err != nil {
		return doc, fmt.Errorf("invalid XLSX: %w", err)
	}
	defer book.Close()
	guideRows, cols, guideErr := transferSheet(book, "Guides", transferGuideHeaders)
	stepRows, stepCols, stepErr := transferSheet(book, "Steps", transferStepHeaders)
	if guideErr != nil || stepErr != nil {
		return doc, errors.Join(guideErr, stepErr)
	}
	return parseTroubleshootingRows(guideRows, cols, stepRows, stepCols), nil
}

func parseTroubleshootingRows(guideRows [][]string, cols map[string]int, stepRows [][]string, stepCols map[string]int) troubleshootingTransfer {
	doc := troubleshootingTransfer{Guides: []troubleshootingTransferGuide{}}
	refs := make(map[string]int)
	for i, row := range guideRows {
		if emptyTransferRow(row) {
			continue
		}
		cell := func(name string) string { return transferCell(row, cols, name) }
		guide := troubleshootingTransferGuide{troubleshootingBody: troubleshootingBody{
			Title: cell("title"), Description: optionalTransferCell(row, cols, "description"), Category: cell("category"), Symptom: cell("symptom"),
			RootCause: cell("root_cause"), FinalSolution: cell("final_solution"), DeviceName: cell("device_name"), FunctionName: cell("function_name"),
			TestLogNormal: cell("test_log_normal"), TestLogDebug: cell("test_log_debug"), Notes: cell("notes"),
		}}
		var conflict string
		guide.TestLogNormal, conflict = mergeLegacyTestLog(guide.TestLogNormal, cell("test_log_indication"))
		if conflict != "" {
			guide.issues = append(guide.issues, fmt.Sprintf("Guides row %d: %s", i+2, conflict))
		}
		guide.ProjectKeys = []string{}
		if raw := strings.TrimSpace(cell("project_keys")); raw != "" {
			if !strings.HasPrefix(raw, "[") || json.Unmarshal([]byte(raw), &guide.ProjectKeys) != nil {
				guide.issues = append(guide.issues, fmt.Sprintf("Guides row %d: project_keys must be a JSON array of stable project keys", i+2))
			}
		}
		guide.ProjectKeys = normalizeTroubleshootingProjects(guide.ProjectKeys)
		if raw := strings.TrimSpace(cell("scope_tags")); raw != "" {
			if err := json.Unmarshal([]byte(raw), &guide.ScopeTags); err != nil || guide.ScopeTags == nil {
				guide.issues = append(guide.issues, fmt.Sprintf("Guides row %d: scope_tags must be a JSON object of guide selections", i+2))
			}
		}
		if raw := strings.TrimSpace(cell("id")); raw != "" {
			if id, err := strconv.ParseInt(raw, 10, 64); err == nil && id > 0 {
				guide.ID = &id
			} else {
				guide.issues = append(guide.issues, fmt.Sprintf("Guides row %d: id must be a positive integer", i+2))
			}
		}
		ref := strings.TrimSpace(cell("guide_ref"))
		switch previous, exists := refs[ref]; {
		case ref == "":
			guide.issues = append(guide.issues, fmt.Sprintf("Guides row %d: missing guide_ref", i+2))
		case exists:
			issue := fmt.Sprintf("Guides row %d: duplicate guide_ref %q", i+2, ref)
			doc.Guides[previous].issues = append(doc.Guides[previous].issues, issue)
			guide.issues = append(guide.issues, issue)
		default:
			refs[ref] = len(doc.Guides)
		}
		doc.Guides = append(doc.Guides, guide)
	}
	steps := make(map[int]map[int]troubleshootingStepBody)
	for i, row := range stepRows {
		if emptyTransferRow(row) {
			continue
		}
		cell := func(name string) string { return transferCell(row, stepCols, name) }
		ref := strings.TrimSpace(cell("guide_ref"))
		index, exists := refs[ref]
		if !exists {
			doc.issues = append(doc.issues, fmt.Sprintf("Steps row %d: orphan guide_ref %q", i+2, ref))
			continue
		}
		guide := &doc.Guides[index]
		number, err := strconv.Atoi(strings.TrimSpace(cell("step_no")))
		if err != nil || number < 1 {
			guide.issues = append(guide.issues, fmt.Sprintf("Steps row %d: step_no must be a positive integer", i+2))
			continue
		}
		if steps[index] == nil {
			steps[index] = make(map[int]troubleshootingStepBody)
		}
		if _, duplicate := steps[index][number]; duplicate {
			guide.issues = append(guide.issues, fmt.Sprintf("Steps row %d: duplicate step_no %d", i+2, number))
			continue
		}
		steps[index][number] = troubleshootingStepBody{
			Title: cell("title"), Instruction: cell("instruction"), ScriptSnippet: cell("script_snippet"), Verification: cell("verification"),
		}
	}
	for i, numbered := range steps {
		order := make([]int, 0, len(numbered))
		for n := range numbered {
			order = append(order, n)
		}
		slices.Sort(order)
		for _, n := range order {
			doc.Guides[i].Steps = append(doc.Guides[i].Steps, numbered[n])
		}
	}
	return doc
}

func writeTroubleshootingTransfer(doc troubleshootingTransfer, format string, instructions [][]string) ([]byte, error) {
	if format == "json" {
		return json.MarshalIndent(doc, "", "  ")
	}
	if format != "xlsx" {
		return nil, errors.New("unknown export format")
	}
	book := excelize.NewFile()
	defer book.Close()
	if err := book.SetSheetName("Sheet1", "Guides"); err != nil {
		return nil, err
	}
	if _, err := book.NewSheet("Steps"); err != nil {
		return nil, err
	}
	writeRow := func(sheet string, row int, values []string, guide *troubleshootingTransferGuide, step int) error {
		for col, value := range values {
			if len(utf16.Encode([]rune(value))) <= excelize.TotalCellChars {
				continue
			}
			if guide == nil {
				return fmt.Errorf("%s row %d column %d exceeds the Excel cell character limit", sheet, row, col+1)
			}
			var field string
			if step > 0 {
				field = fmt.Sprintf("Step %d / %s", step, transferStepFieldLabels[col])
			} else {
				field = transferGuideFieldLabels[col]
			}
			title := []rune(guide.Title)
			name := guide.Title
			if len(title) > 80 {
				name = string(title[:80]) + "…"
			}
			name = fmt.Sprintf("%q", name)
			if guide.ID != nil {
				name += fmt.Sprintf(" (ID %d)", *guide.ID)
			}
			return &troubleshootingXLSXCellLimitError{guide: name, field: field}
		}
		cell, err := excelize.CoordinatesToCellName(1, row)
		if err != nil {
			return err
		}
		return book.SetSheetRow(sheet, cell, &values)
	}
	if err := writeRow("Guides", 1, transferGuideHeaders, nil, 0); err != nil {
		return nil, err
	}
	if err := writeRow("Steps", 1, transferStepHeaders, nil, 0); err != nil {
		return nil, err
	}
	stepRow := 2
	for i, g := range doc.Guides {
		ref, id := strconv.Itoa(i+1), ""
		if g.ID != nil {
			id = strconv.FormatInt(*g.ID, 10)
		}
		projects, err := json.Marshal(normalizeTroubleshootingProjects(g.ProjectKeys))
		if err != nil {
			return nil, err
		}
		scope := ""
		if g.ScopeTags != nil {
			tags, err := json.Marshal(g.ScopeTags)
			if err != nil {
				return nil, err
			}
			scope = string(tags)
		}
		if err := writeRow("Guides", i+2, []string{ref, id, g.Title, troubleshootingDescriptionValue(g.Description), g.Category, string(projects), g.Symptom, g.RootCause, g.FinalSolution, g.DeviceName, g.FunctionName, g.TestLogNormal, g.TestLogDebug, g.Notes, scope}, &g, 0); err != nil {
			return nil, err
		}
		for n, s := range g.Steps {
			if err := writeRow("Steps", stepRow, []string{ref, strconv.Itoa(n + 1), s.Title, s.Instruction, s.ScriptSnippet, s.Verification}, &g, n+1); err != nil {
				return nil, err
			}
			stepRow++
		}
	}
	if instructions != nil {
		if _, err := book.NewSheet("Instructions"); err != nil {
			return nil, err
		}
		for i, row := range instructions {
			if err := writeRow("Instructions", i+1, row, nil, 0); err != nil {
				return nil, err
			}
		}
	}
	data, err := book.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return data.Bytes(), nil
}
