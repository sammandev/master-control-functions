package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"webprogfndb/internal/store"
)

// Counts reports how many rows Apply wrote (or attempted, for review items
// that may already exist) per kind.
type Counts struct{ Parameters, Criteria, Examples, Review int }

// Apply persists a Placement. Fields and examples are upserted by their
// natural key within the Function and review items are inserted only when
// their key is new, so re-running Apply is idempotent and never reopens a
// resolved review item.
func Apply(ctx context.Context, q *store.Queries, p Placement, now string) (Counts, error) {
	var c Counts
	for _, f := range p.Parameters {
		if _, err := q.UpsertFunctionParameter(ctx, store.UpsertFunctionParameterParams(fieldParams(f, now))); err != nil {
			return c, fmt.Errorf("upsert parameter %s on function %d: %w", f.Name, f.FunctionID, err)
		}
		c.Parameters++
	}
	for _, f := range p.Criteria {
		if _, err := q.UpsertFunctionCriterion(ctx, store.UpsertFunctionCriterionParams(fieldParams(f, now))); err != nil {
			return c, fmt.Errorf("upsert criterion %s on function %d: %w", f.Name, f.FunctionID, err)
		}
		c.Criteria++
	}
	for _, e := range p.Examples {
		if _, err := q.UpsertFunctionExample(ctx, store.UpsertFunctionExampleParams{
			FunctionID: e.FunctionID,
			Script:     e.Script,
			Meaning:    e.Meaning,
			CreatedAt:  now,
			UpdatedAt:  now,
		}); err != nil {
			return c, fmt.Errorf("upsert example on function %d: %w", e.FunctionID, err)
		}
		c.Examples++
	}
	for _, r := range p.Review {
		payload, err := json.Marshal(r.Payload)
		if err != nil {
			return c, fmt.Errorf("encode review item %s payload: %w", r.Key, err)
		}
		if err := q.InsertReviewItem(ctx, store.InsertReviewItemParams{
			ItemKey:           r.Key,
			Kind:              r.Kind,
			Reason:            r.Reason,
			FunctionSource:    r.FunctionSource,
			FunctionInterface: r.FunctionInterface,
			FunctionName:      r.FunctionName,
			DeviceName:        r.DeviceName,
			Name:              r.Name,
			Payload:           payload,
			CreatedAt:         now,
			UpdatedAt:         now,
		}); err != nil {
			return c, fmt.Errorf("insert review item %s: %w", r.Key, err)
		}
		c.Review++
	}
	return c, nil
}

func fieldParams(f Field, now string) store.UpsertFunctionParameterParams {
	var required int64
	if f.Required {
		required = 1
	}
	var position sql.NullInt64
	if f.Position != nil {
		position = sql.NullInt64{Int64: *f.Position, Valid: true}
	}
	return store.UpsertFunctionParameterParams{
		FunctionID:    f.FunctionID,
		Name:          f.Name,
		Position:      position,
		Required:      required,
		Description:   f.Def.Description,
		Type:          f.Def.Type,
		Unit:          f.Def.Unit,
		DefaultValue:  sql.NullString{String: f.Def.DefaultValue, Valid: f.Def.HasDefault},
		AllowedValues: f.Def.AllowedValues,
		Cardinality:   f.Def.Cardinality,
		ValuePattern:  f.Def.ValuePattern,
		SourceFile:    f.SourceFile,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
}

// normalizeDeviceName mirrors the API rule: device names are trimmed and
// uppercased.
func normalizeDeviceName(raw string) string {
	return strings.ToUpper(strings.TrimSpace(raw))
}

// Backfill places every legacy dictionary row, link and example onto its
// owning Function inside the migration transaction. It is registered as the
// Go step for migration 15.
func Backfill(ctx context.Context, tx *sql.Tx) error {
	q := store.New(tx)
	in, err := readLegacy(ctx, q)
	if err != nil {
		return err
	}
	_, err = Apply(ctx, q, Place(in), time.Now().UTC().Format(time.RFC3339))
	return err
}

func readLegacy(ctx context.Context, q *store.Queries) (Input, error) {
	var in Input

	fns, err := q.ListCatalogFunctions(ctx)
	if err != nil {
		return in, fmt.Errorf("read functions: %w", err)
	}
	for _, f := range fns {
		in.Functions = append(in.Functions, Function{
			ID: f.ID, Source: f.Source, Interface: normalizeDeviceName(f.Interface), Name: f.Name,
		})
	}

	params, err := q.ListLegacyParameterDefinitions(ctx)
	if err != nil {
		return in, fmt.Errorf("read parameter definitions: %w", err)
	}
	for _, d := range params {
		in.Parameters = append(in.Parameters, legacyDefinition(
			d.Name, d.DeviceName, d.Description, d.Type, d.Unit, d.DefaultValue,
			d.AllowedValues, d.Cardinality, d.ValuePattern))
	}

	criteria, err := q.ListLegacyCriteriaDefinitions(ctx)
	if err != nil {
		return in, fmt.Errorf("read criteria definitions: %w", err)
	}
	for _, d := range criteria {
		in.Criteria = append(in.Criteria, legacyDefinition(
			d.Name, d.DeviceName, d.Description, d.Type, d.Unit, d.DefaultValue,
			d.AllowedValues, d.Cardinality, d.ValuePattern))
	}

	paramLinks, err := q.ListLegacyParameterLinks(ctx)
	if err != nil {
		return in, fmt.Errorf("read parameter links: %w", err)
	}
	for _, l := range paramLinks {
		in.ParameterLinks = append(in.ParameterLinks, legacyLink(
			l.ID, l.Name, l.FunctionSource, l.FunctionName, l.DeviceName, l.SourceFile, l.Position, l.Required))
	}

	criteriaLinks, err := q.ListLegacyCriteriaLinks(ctx)
	if err != nil {
		return in, fmt.Errorf("read criteria links: %w", err)
	}
	for _, l := range criteriaLinks {
		in.CriteriaLinks = append(in.CriteriaLinks, legacyLink(
			l.ID, l.Name, l.FunctionSource, l.FunctionName, l.DeviceName, l.SourceFile, l.Position, l.Required))
	}

	examples, err := q.ListLegacyExamples(ctx)
	if err != nil {
		return in, fmt.Errorf("read examples: %w", err)
	}
	for _, e := range examples {
		in.Examples = append(in.Examples, ExampleIn{
			ID:             e.ID,
			FunctionSource: e.FunctionSource,
			FunctionName:   e.FunctionName,
			DeviceName:     normalizeDeviceName(e.DeviceName),
			Script:         e.Script,
			Meaning:        e.Meaning,
		})
	}
	return in, nil
}

func legacyDefinition(name, device, description, typ, unit string, def sql.NullString, allowed, cardinality, pattern string) Definition {
	return Definition{
		Name:          name,
		DeviceName:    normalizeDeviceName(device),
		Description:   description,
		Type:          typ,
		Unit:          unit,
		DefaultValue:  def.String,
		HasDefault:    def.Valid,
		AllowedValues: allowed,
		Cardinality:   cardinality,
		ValuePattern:  pattern,
	}
}

func legacyLink(id int64, name, source, fn, device, sourceFile string, position sql.NullInt64, required int64) Link {
	l := Link{
		ID:             id,
		Name:           name,
		FunctionSource: source,
		FunctionName:   fn,
		DeviceName:     normalizeDeviceName(device),
		SourceFile:     sourceFile,
		Required:       required != 0,
	}
	if position.Valid {
		p := position.Int64
		l.Position = &p
	}
	return l
}
