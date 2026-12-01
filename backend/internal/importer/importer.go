package importer

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"webprogfndb/internal/catalog"
	"webprogfndb/internal/store"
)

// RunResult summarizes one import run.
type RunResult struct {
	RunID          int64           `json:"run_id"`
	FileName       string          `json:"file_name"`
	Reset          bool            `json:"reset"`
	Counts         map[string]int  `json:"counts"`
	Skipped        []SkippedRow    `json:"skipped"`
	Normalizations []Normalization `json:"normalizations"`
}

// Import upserts the workbook into the database in a single transaction
// (ADR-0004). Functions are upserted by natural key; parameters, criteria
// and examples are placed on their owning Function by catalog.Place and
// written as Function-owned rows, or as review items when they cannot be
// placed. Rows with a function_interface are placed exactly; the others
// follow the legacy placement rules against every Function in the
// database. Review items are keyed, so a re-import never reopens an item
// already assigned or discarded. With reset=true the review queue and all
// Functions (cascading to their owned rows) are deleted first, in the same
// transaction. Rows missing natural-key fields are skipped and reported,
// never fatal (ADR-0003). Every distinct non-blank Function interface is
// auto-registered in the devices registry (ADR-0013); the registry is never
// deleted by an import. Legacy catalog tables are not written.
func Import(ctx context.Context, db *sql.DB, wb *Workbook, fileName string, reset bool) (*RunResult, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	q := store.New(tx)
	res := &RunResult{
		FileName:       fileName,
		Reset:          reset,
		Counts:         map[string]int{},
		Skipped:        wb.Skipped,
		Normalizations: wb.Normalizations,
	}

	if reset {
		if err := q.DeleteAllReviewItems(ctx); err != nil {
			return nil, err
		}
		if err := q.DeleteAllFunctionsCascade(ctx); err != nil {
			return nil, err
		}
	}

	res.Counts["functions"] = 0
	for _, r := range wb.Functions {
		if r.Source == "" {
			res.Skipped = append(res.Skipped, SkippedRow{Table: "functions", RowKey: r.Name, Reason: "missing source"})
			continue
		}
		if _, err := q.UpsertFunctionNatural(ctx, store.UpsertFunctionNaturalParams{
			Source:         r.Source,
			Interface:      r.Interface,
			Name:           r.Name,
			Description:    r.Description,
			Convention:     nullInt64(r.Convention),
			Category:       r.Category,
			ExecutionRole:  r.ExecutionRole,
			ExecutionPhase: r.ExecutionPhase,
			CreatedAt:      now,
			UpdatedAt:      now,
		}); err != nil {
			return nil, fmt.Errorf("function %s: %w", r.Name, err)
		}
		res.Counts["functions"]++
	}

	fns, err := q.ListCatalogFunctions(ctx)
	if err != nil {
		return nil, fmt.Errorf("read functions: %w", err)
	}
	in := placementInput(wb, fns, res)
	c, err := catalog.Apply(ctx, q, catalog.Place(in), now)
	if err != nil {
		return nil, err
	}
	res.Counts["function_parameters"] = c.Parameters
	res.Counts["function_criteria"] = c.Criteria
	res.Counts["function_examples"] = c.Examples
	res.Counts["review_items"] = c.Review

	// Auto-populate the device registry from the imported content (ADR-0013):
	// every distinct non-blank device scope across the five scope tables
	// becomes a registered device. Idempotent; never deletes, so manual
	// registrations and prior runs survive both plain imports and resets
	// (TestResetLeavesDevicesRegistered).
	if n, err := q.RegisterImportedDeviceScopes(ctx, now); err != nil {
		return nil, fmt.Errorf("register device scopes: %w", err)
	} else if n > 0 {
		res.Counts["devices"] = int(n)
	}

	// Run + normalizations are recorded inside the same transaction: an
	// import that fails leaves no change-log trace.
	countsJSON, err := json.Marshal(res.Counts)
	if err != nil {
		return nil, err
	}
	skippedJSON, err := json.Marshal(res.Skipped)
	if err != nil {
		return nil, err
	}
	run, err := q.InsertImportRun(ctx, store.InsertImportRunParams{
		FileName:   fileName,
		Reset:      boolInt(reset),
		StartedAt:  now,
		FinishedAt: time.Now().UTC().Format(time.RFC3339),
		Counts:     string(countsJSON),
		Skipped:    string(skippedJSON),
	})
	if err != nil {
		return nil, err
	}
	res.RunID = run.ID
	for _, n := range wb.Normalizations {
		if err := q.InsertImportNormalization(ctx, store.InsertImportNormalizationParams{
			RunID:           run.ID,
			TableName:       n.Table,
			RowKey:          n.RowKey,
			ColumnName:      n.Column,
			SourceValue:     n.Source,
			NormalizedValue: n.Normalized,
			Rule:            n.Rule,
		}); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return res, nil
}

// placementInput maps the workbook onto catalog.Input. Device names are
// already normalized by the parser; Function interfaces are normalized
// here. Repeated rows with the same natural key collapse to the last one
// (the old upsert semantics), because Place keeps only the first review
// item per key.
func placementInput(wb *Workbook, fns []store.ListCatalogFunctionsRow, res *RunResult) catalog.Input {
	var in catalog.Input
	for _, f := range fns {
		in.Functions = append(in.Functions, catalog.Function{
			ID: f.ID, Source: f.Source, Interface: normalizeDeviceName(f.Interface), Name: f.Name,
		})
	}
	defKey := func(r DefinitionRow) string { return r.Name + sep + r.DeviceName }
	for _, r := range lastByKey(wb.Parameters, defKey) {
		in.Parameters = append(in.Parameters, definition(r))
	}
	for _, r := range lastByKey(wb.Criteria, defKey) {
		in.Criteria = append(in.Criteria, definition(r))
	}
	in.ParameterLinks = links(wb.ParameterLinks, "parameter_links", res)
	in.CriteriaLinks = links(wb.CriteriaLinks, "criteria_links", res)

	var examples []ExampleRow
	for _, r := range wb.Examples {
		if r.Script == "" {
			res.Skipped = append(res.Skipped, SkippedRow{Table: "examples", RowKey: r.FunctionName, Reason: "empty script"})
			continue
		}
		examples = append(examples, r)
	}
	examples = lastByKey(examples, func(r ExampleRow) string {
		return rowKey(r.FunctionSource, r.FunctionInterface, r.FunctionName, r.DeviceName, r.Script)
	})
	for i, r := range examples {
		in.Examples = append(in.Examples, catalog.ExampleIn{
			ID:             int64(i + 1),
			FunctionSource: r.FunctionSource,
			FunctionName:   r.FunctionName,
			DeviceName:     r.DeviceName,
			Interface:      r.FunctionInterface,
			Script:         r.Script,
			Meaning:        r.Meaning,
		})
	}
	return in
}

func links(rows []LinkRow, table string, res *RunResult) []catalog.Link {
	var kept []LinkRow
	for _, r := range rows {
		if r.FunctionSource == "" {
			res.Skipped = append(res.Skipped, SkippedRow{Table: table, RowKey: r.FunctionName + "/" + r.Name, Reason: "missing function_source"})
			continue
		}
		kept = append(kept, r)
	}
	kept = lastByKey(kept, func(r LinkRow) string {
		return rowKey(r.FunctionSource, r.FunctionInterface, r.FunctionName, r.DeviceName, r.Name)
	})
	out := make([]catalog.Link, 0, len(kept))
	for i, r := range kept {
		l := catalog.Link{
			ID:             int64(i + 1),
			Name:           r.Name,
			FunctionSource: r.FunctionSource,
			FunctionName:   r.FunctionName,
			DeviceName:     r.DeviceName,
			SourceFile:     r.SourceFile,
			Position:       r.Position,
			Required:       r.Required,
			Interface:      r.FunctionInterface,
		}
		if r.Inline != nil {
			d := definition(*r.Inline)
			l.Inline = &d
		}
		out = append(out, l)
	}
	return out
}

const sep = "\x1f"

// rowKey is a row's natural key: (source, interface, function, name) for an
// exactly placed row, (source, function, device, name) otherwise.
func rowKey(source, iface, function, device, name string) string {
	if iface != "" {
		device = ""
	}
	return source + sep + iface + sep + function + sep + device + sep + name
}

// lastByKey keeps one row per key: the first row's position with the last
// row's values.
func lastByKey[T any](rows []T, key func(T) string) []T {
	index := map[string]int{}
	out := make([]T, 0, len(rows))
	for _, r := range rows {
		k := key(r)
		if i, ok := index[k]; ok {
			out[i] = r
			continue
		}
		index[k] = len(out)
		out = append(out, r)
	}
	return out
}

func definition(r DefinitionRow) catalog.Definition {
	return catalog.Definition{
		Name:          r.Name,
		DeviceName:    r.DeviceName,
		Description:   r.Description,
		Type:          r.Type,
		Unit:          r.Unit,
		DefaultValue:  r.DefaultValue,
		HasDefault:    r.DefaultValue != "",
		AllowedValues: r.AllowedValues,
		Cardinality:   r.Cardinality,
		ValuePattern:  r.ValuePattern,
	}
}

// normalizeDeviceName mirrors the API rule: device names are trimmed and
// uppercased.
func normalizeDeviceName(raw string) string {
	return strings.ToUpper(strings.TrimSpace(raw))
}

func nullInt64(p *int64) sql.NullInt64 {
	if p == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: *p, Valid: true}
}

func boolInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}
