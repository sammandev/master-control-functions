package importer

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strconv"

	"github.com/xuri/excelize/v2"

	"webprogfndb/internal/catalog"
	"webprogfndb/internal/store"
)

// Export regenerates the six-sheet knowledge workbook from the database
// (ADR-0004) in the extended, lossless format: Function-owned rows carry
// function_interface and their own definition values; pending review items
// are written back in their legacy form (unlinked definitions in *_main,
// unplaced links and examples with a blank function_interface) so export →
// reset import → export is lossless.

// sheetHeaders is the column layout per sheet; the parser reads these
// columns by lowercased header name.
//
// parameter_main / criteria_main carry device_name directly after name
// (ADR-0009).
var sheetHeaders = map[string][]string{
	"function_main": {"source", "interface", "name", "description", "convention",
		"category", "execution_role", "execution_phase"},
	"parameter_main": {"name", "device_name", "description", "type", "unit", "default_value",
		"allowed_values", "cardinality", "value_pattern", "required"},
	"criteria_main": {"name", "device_name", "description", "type", "unit", "default_value",
		"allowed_values", "cardinality", "value_pattern", "required"},
	"function_parameter": linkHeaders,
	"function_criteria":  linkHeaders,
	"example":            {"function_source", "device_name", "function_name", "script", "meaning", "function_interface"},
}

var linkHeaders = []string{"name", "function_source", "device_name", "function_name", "source_file", "position", "required",
	"function_interface", "description", "type", "unit", "default_value", "allowed_values", "cardinality", "value_pattern"}

// boolCell renders the workbook's required flag.
func boolCell(b bool) string {
	if b {
		return "TRUE"
	}
	return "FALSE"
}

// nullableIntCell renders a NULL-able integer as "" or decimal digits.
func nullableIntCell(v sql.NullInt64) string {
	if !v.Valid {
		return ""
	}
	return strconv.FormatInt(v.Int64, 10)
}

// nullableStringCell renders a NULL-able text as "" or its value.
func nullableStringCell(v sql.NullString) string {
	if !v.Valid {
		return ""
	}
	return v.String
}

type exportRow struct {
	id     int64
	name   string
	values []interface{}
}

type ExportCellLimitError struct {
	Sheet, Cell, Field, Name string
	ID                       int64
	Length                   int
}

func (e *ExportCellLimitError) Error() string {
	return fmt.Sprintf("Cannot export workbook: %s record #%d (%.80q), field %s (cell %s), contains %d UTF-16 code units. Excel allows at most %d; the stored value has not changed.",
		e.Sheet, e.ID, e.Name, e.Field, e.Cell, e.Length, excelize.TotalCellChars)
}

// Export reads the Functions, their owned rows and the pending review
// items and writes the six-sheet xlsx to w. Functions keep id order (the
// source file's row order); owned rows are ordered by Function, position
// and name, examples by Function and script, and review rows by item key,
// so the order survives a reset import.
func Export(ctx context.Context, db *sql.DB, w io.Writer) error {
	q := store.New(db)

	fns, err := q.ListFunctions(ctx, store.ListFunctionsParams{})
	if err != nil {
		return fmt.Errorf("list functions: %w", err)
	}
	params, err := q.ListAllFunctionParameters(ctx)
	if err != nil {
		return fmt.Errorf("list function parameters: %w", err)
	}
	criteria, err := q.ListAllFunctionCriteria(ctx)
	if err != nil {
		return fmt.Errorf("list function criteria: %w", err)
	}
	examples, err := q.ListAllFunctionExamples(ctx)
	if err != nil {
		return fmt.Errorf("list function examples: %w", err)
	}
	pending, err := q.ListPendingReviewItems(ctx)
	if err != nil {
		return fmt.Errorf("list pending review items: %w", err)
	}
	review, err := reviewRows(pending)
	if err != nil {
		return err
	}

	criteriaRows := make([]store.ListAllFunctionParametersRow, 0, len(criteria))
	for _, r := range criteria {
		criteriaRows = append(criteriaRows, store.ListAllFunctionParametersRow(r))
	}

	return writeWorkbook(w, map[string][]exportRow{
		"function_main":      functionCells(fns),
		"parameter_main":     review[catalog.KindParameter].definitions,
		"criteria_main":      review[catalog.KindCriterion].definitions,
		"function_parameter": append(fieldCells(params), review[catalog.KindParameter].links...),
		"function_criteria":  append(fieldCells(criteriaRows), review[catalog.KindCriterion].links...),
		"example":            append(exampleCells(examples), review[catalog.KindExample].links...),
	})
}

// writeWorkbook writes the rendered rows under the extended headers.
func writeWorkbook(w io.Writer, rows map[string][]exportRow) error {
	f := excelize.NewFile()
	defer f.Close()
	first := true
	for _, sheet := range sheetOrder {
		if first {
			// NewFile starts with a single sheet; rename it to the first
			// knowledge sheet instead of juggling an extra delete.
			if err := f.SetSheetName("Sheet1", sheet); err != nil {
				return fmt.Errorf("rename sheet %s: %w", sheet, err)
			}
			first = false
		} else if _, err := f.NewSheet(sheet); err != nil {
			return fmt.Errorf("create sheet %s: %w", sheet, err)
		}
		header := sheetHeaders[sheet]
		if err := f.SetSheetRow(sheet, "A1", &header); err != nil {
			return fmt.Errorf("header %s: %w", sheet, err)
		}
		for i, r := range rows[sheet] {
			cellName, err := excelize.CoordinatesToCellName(1, i+2)
			if err != nil {
				return fmt.Errorf("cell name for row %d of %s: %w", i+2, sheet, err)
			}
			for j, value := range r.values {
				text, ok := value.(string)
				if !ok {
					continue
				}
				if n := cellTextLength(text); n > excelize.TotalCellChars {
					cell, _ := excelize.CoordinatesToCellName(j+1, i+2)
					return &ExportCellLimitError{Sheet: sheet, Cell: cell, Field: header[j], Name: r.name, ID: r.id, Length: n}
				}
			}
			if err := f.SetSheetRow(sheet, cellName, &r.values); err != nil {
				return fmt.Errorf("row %d of %s: %w", i+2, sheet, err)
			}
		}
	}
	return f.Write(w)
}

func functionCells(rows []store.Function) []exportRow {
	out := make([]exportRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, exportRow{r.ID, r.Name, []interface{}{
			r.Source, r.Interface, r.Name, r.Description,
			nullableIntCell(r.Convention), r.Category, r.ExecutionRole, r.ExecutionPhase,
		}})
	}
	return out
}

// fieldCells renders Function-owned parameters or criteria; device_name
// and function_interface carry the owning Function's interface in its
// normalized form, so a re-import logs no normalizations.
func fieldCells(rows []store.ListAllFunctionParametersRow) []exportRow {
	sorted := append([]store.ListAllFunctionParametersRow(nil), rows...)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := sorted[i], sorted[j]
		if a.FunctionID != b.FunctionID {
			return a.FunctionID < b.FunctionID
		}
		if a.Position.Valid != b.Position.Valid {
			return a.Position.Valid
		}
		if a.Position.Int64 != b.Position.Int64 {
			return a.Position.Int64 < b.Position.Int64
		}
		return a.Name < b.Name
	})
	out := make([]exportRow, 0, len(sorted))
	for _, r := range sorted {
		iface := normalizeDeviceName(r.FunctionInterface)
		out = append(out, exportRow{r.ID, r.Name, []interface{}{
			r.Name, r.FunctionSource, iface, r.FunctionName, r.SourceFile,
			nullableIntCell(r.Position), boolCell(r.Required != 0), iface,
			r.Description, r.Type, r.Unit, nullableStringCell(r.DefaultValue),
			r.AllowedValues, r.Cardinality, r.ValuePattern,
		}})
	}
	return out
}

func exampleCells(rows []store.ListAllFunctionExamplesRow) []exportRow {
	sorted := append([]store.ListAllFunctionExamplesRow(nil), rows...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].FunctionID != sorted[j].FunctionID {
			return sorted[i].FunctionID < sorted[j].FunctionID
		}
		return sorted[i].Script < sorted[j].Script
	})
	out := make([]exportRow, 0, len(sorted))
	for _, r := range sorted {
		iface := normalizeDeviceName(r.FunctionInterface)
		out = append(out, exportRow{r.ID, r.FunctionName, []interface{}{
			r.FunctionSource, iface, r.FunctionName, r.Script, r.Meaning, iface,
		}})
	}
	return out
}

// reviewPayload is the JSON catalog.Place writes for a review item.
type reviewPayload struct {
	Position      *int64  `json:"position"`
	Required      bool    `json:"required"`
	SourceFile    string  `json:"source_file"`
	Description   string  `json:"description"`
	Type          string  `json:"type"`
	Unit          string  `json:"unit"`
	DefaultValue  *string `json:"default_value"`
	AllowedValues string  `json:"allowed_values"`
	Cardinality   string  `json:"cardinality"`
	ValuePattern  string  `json:"value_pattern"`
	Script        string  `json:"script"`
	Meaning       string  `json:"meaning"`
}

type reviewSheetRows struct{ definitions, links []exportRow }

// reviewRows renders pending review items in their legacy form, per kind.
// A missing_function row keeps its function_interface: without it a
// re-import would apply the legacy rules and could place it elsewhere.
func reviewRows(items []store.CatalogReviewItem) (map[string]reviewSheetRows, error) {
	sorted := append([]store.CatalogReviewItem(nil), items...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].ItemKey < sorted[j].ItemKey })
	out := map[string]reviewSheetRows{}
	for _, it := range sorted {
		var p reviewPayload
		if len(it.Payload) > 0 {
			if err := json.Unmarshal(it.Payload, &p); err != nil {
				return nil, fmt.Errorf("decode review item %d payload: %w", it.ID, err)
			}
		}
		iface := ""
		if it.Reason == catalog.ReasonMissingFunction {
			iface = it.FunctionInterface
		}
		def := ""
		if p.DefaultValue != nil {
			def = *p.DefaultValue
		}
		rows := out[it.Kind]
		switch {
		case it.Kind == catalog.KindExample:
			script := p.Script
			if script == "" {
				script = it.Name
			}
			rows.links = append(rows.links, exportRow{it.ID, it.FunctionName, []interface{}{
				it.FunctionSource, it.DeviceName, it.FunctionName, script, p.Meaning, iface,
			}})
		case it.Reason == catalog.ReasonUnlinkedDefinition:
			rows.definitions = append(rows.definitions, exportRow{it.ID, it.Name, []interface{}{
				it.Name, it.DeviceName, p.Description, p.Type, p.Unit, def,
				p.AllowedValues, p.Cardinality, p.ValuePattern, boolCell(false),
			}})
		default:
			position := sql.NullInt64{}
			if p.Position != nil {
				position = sql.NullInt64{Int64: *p.Position, Valid: true}
			}
			rows.links = append(rows.links, exportRow{it.ID, it.Name, []interface{}{
				it.Name, it.FunctionSource, it.DeviceName, it.FunctionName, p.SourceFile,
				nullableIntCell(position), boolCell(p.Required), iface,
				p.Description, p.Type, p.Unit, def, p.AllowedValues, p.Cardinality, p.ValuePattern,
			}})
		}
		out[it.Kind] = rows
	}
	return out, nil
}
