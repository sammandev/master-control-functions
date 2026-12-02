package api

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"webprogfndb/internal/store"
)

// MCP readiness (ADR-0012). The web app owns the audited script grammar the
// script-audit-mcp server composes with, and reports per Function whether the
// MCP can compose it, using the MCP's own field-selection and support rules.

func registerMCPRoutes(app *fiber.App, q *store.Queries, d *sql.DB) {
	app.Get("/api/mcp-readiness", mcpReadinessSummary(q))
	app.Post("/api/mcp-readiness/script-keys/preview", previewBulkScriptKeys(q))
	app.Post("/api/mcp-readiness/script-keys/bulk", bulkAuditScriptKeys(q, d))
	app.Get("/api/functions/:id/mcp-readiness", functionMCPReadiness(q))
	app.Get("/api/functions/:id/grammar", getGrammar(q))
	app.Put("/api/functions/:id/grammar", putGrammar(q))
	app.Delete("/api/functions/:id/grammar", deleteGrammar(q))
	app.Put("/api/functions/:id/script-keys", putScriptKey(q))
	app.Delete("/api/functions/:id/script-keys/:kind/:name", deleteScriptKey(q))
}

type naturalKey struct{ source, iface, name string }

// mcpCatalog is everything readiness needs, loaded once per request like the
// MCP's own per-request snapshot. Fields and examples are keyed by the
// owning Function's id; criteria use the structurally identical parameter
// row type.
type mcpCatalog struct {
	functions []store.Function
	grammars  map[naturalKey]store.FunctionGrammar
	audits    map[naturalKey][]store.ScriptKeyAudit
	params    map[int64][]store.FunctionParameter
	criteria  map[int64][]store.FunctionParameter
	examples  map[int64][]store.FunctionExample
}

func newMCPCatalog() *mcpCatalog {
	return &mcpCatalog{
		grammars: map[naturalKey]store.FunctionGrammar{},
		audits:   map[naturalKey][]store.ScriptKeyAudit{},
		params:   map[int64][]store.FunctionParameter{},
		criteria: map[int64][]store.FunctionParameter{},
		examples: map[int64][]store.FunctionExample{},
	}
}

func loadMCPCatalog(ctx context.Context, q *store.Queries) (*mcpCatalog, error) {
	c := newMCPCatalog()
	var err error
	if c.functions, err = q.ListAllFunctionsForReadiness(ctx); err != nil {
		return nil, err
	}
	grammars, err := q.ListAllFunctionGrammars(ctx)
	if err != nil {
		return nil, err
	}
	for _, g := range grammars {
		c.grammars[naturalKey{g.FunctionSource, g.FunctionInterface, g.FunctionName}] = g
	}
	audits, err := q.ListAllScriptKeyAudits(ctx)
	if err != nil {
		return nil, err
	}
	for _, a := range audits {
		k := naturalKey{a.FunctionSource, a.FunctionInterface, a.FunctionName}
		c.audits[k] = append(c.audits[k], a)
	}
	params, err := q.ListAllFunctionParameters(ctx)
	if err != nil {
		return nil, err
	}
	for _, r := range params {
		c.params[r.FunctionID] = append(c.params[r.FunctionID], store.FunctionParameter{
			ID: r.ID, FunctionID: r.FunctionID, Name: r.Name, Position: r.Position, Required: r.Required,
			Description: r.Description, Type: r.Type, Unit: r.Unit, DefaultValue: r.DefaultValue,
			AllowedValues: r.AllowedValues, Cardinality: r.Cardinality, ValuePattern: r.ValuePattern,
			SourceFile: r.SourceFile, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		})
	}
	criteria, err := q.ListAllFunctionCriteria(ctx)
	if err != nil {
		return nil, err
	}
	for _, r := range criteria {
		c.criteria[r.FunctionID] = append(c.criteria[r.FunctionID], store.FunctionParameter{
			ID: r.ID, FunctionID: r.FunctionID, Name: r.Name, Position: r.Position, Required: r.Required,
			Description: r.Description, Type: r.Type, Unit: r.Unit, DefaultValue: r.DefaultValue,
			AllowedValues: r.AllowedValues, Cardinality: r.Cardinality, ValuePattern: r.ValuePattern,
			SourceFile: r.SourceFile, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		})
	}
	examples, err := q.ListAllFunctionExamples(ctx)
	if err != nil {
		return nil, err
	}
	for _, e := range examples {
		c.examples[e.FunctionID] = append(c.examples[e.FunctionID], store.FunctionExample{
			ID: e.ID, FunctionID: e.FunctionID, Script: e.Script, Meaning: e.Meaning,
			CreatedAt: e.CreatedAt, UpdatedAt: e.UpdatedAt,
		})
	}
	return c, nil
}

func loadFunctionMCPCatalog(ctx context.Context, q *store.Queries, f store.Function) (*mcpCatalog, error) {
	key := naturalKey{f.Source, f.Interface, f.Name}
	c := newMCPCatalog()
	grammar, err := q.GetFunctionGrammar(ctx, store.GetFunctionGrammarParams{
		FunctionSource: f.Source, FunctionInterface: f.Interface, FunctionName: f.Name,
	})
	if err == nil {
		c.grammars[key] = grammar
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	audits, err := q.ListScriptKeyAudits(ctx, store.ListScriptKeyAuditsParams{
		FunctionSource: f.Source, FunctionInterface: f.Interface, FunctionName: f.Name,
	})
	if err != nil {
		return nil, err
	}
	c.audits[key] = audits
	if c.params[f.ID], err = q.ListFunctionParameters(ctx, f.ID); err != nil {
		return nil, err
	}
	criteria, err := q.ListFunctionCriteria(ctx, f.ID)
	if err != nil {
		return nil, err
	}
	for _, r := range criteria {
		c.criteria[f.ID] = append(c.criteria[f.ID], store.FunctionParameter(r))
	}
	if c.examples[f.ID], err = q.ListFunctionExamples(ctx, store.ListFunctionExamplesParams{
		FunctionID: f.ID, PageSize: math.MaxInt64, PageOffset: 0,
	}); err != nil {
		return nil, err
	}
	return c, nil
}

// readinessField keeps the response shape the readiness panel reads. Owned
// fields always carry their definition values and belong to the Function's
// Device, so has_definition is always true and device_name is the
// Function's interface.
type readinessField struct {
	Name       string `json:"name"`
	DeviceName string `json:"device_name"`
	Required   bool   `json:"required"`
	Definition bool   `json:"has_definition"`
	ScriptKey  string `json:"script_key_scope"`
	owned      store.FunctionParameter
}

type readinessMode struct {
	Ready  bool          `json:"ready"`
	Issues []scriptIssue `json:"issues"`
}

type grammarView struct {
	Encoding  string `json:"encoding"`
	Scope     string `json:"scope"`
	AuditedBy string `json:"audited_by"`
	AuditedAt string `json:"audited_at"`
	Note      string `json:"note"`
}

type readinessReport struct {
	FunctionID int64            `json:"function_id"`
	Source     string           `json:"source"`
	Interface  string           `json:"interface"`
	Name       string           `json:"name"`
	Device     string           `json:"device"`
	Status     string           `json:"status"`
	Grammar    *grammarView     `json:"grammar"`
	Line       readinessMode    `json:"line"`
	Bundle     readinessMode    `json:"bundle"`
	Parameters []readinessField `json:"parameters"`
	Criteria   []readinessField `json:"criteria"`
	Warnings   []scriptIssue    `json:"warnings"`
}

// Readiness statuses: "ready" composes as a single script line, "bundle_ready"
// only inside INI bundles, "not_ready" neither.
func (c *mcpCatalog) readiness(f store.Function) readinessReport {
	key := naturalKey{f.Source, f.Interface, f.Name}
	report := readinessReport{
		FunctionID: f.ID, Source: f.Source, Interface: f.Interface, Name: f.Name,
		Device: f.Interface, Warnings: []scriptIssue{},
	}
	var grammar *store.FunctionGrammar
	if g, ok := c.grammars[key]; ok {
		grammar = &g
		report.Grammar = &grammarView{g.Encoding, g.Scope, g.AuditedBy, g.AuditedAt, g.Note}
	}
	audits := map[string]string{}
	for _, a := range c.audits[key] {
		audits[a.Kind+"\x00"+a.Name] = a.Scope
	}

	params := ownedFields(c.params[f.ID], f)
	criteria := ownedFields(c.criteria[f.ID], f)
	for i := range params {
		params[i].ScriptKey = audits["parameter\x00"+params[i].Name]
	}
	for i := range criteria {
		criteria[i].ScriptKey = audits["criterion\x00"+criteria[i].Name]
	}
	report.Parameters, report.Criteria = params, criteria

	for _, bundle := range []bool{false, true} {
		issues := supportIssues(f, grammar, params, criteria, bundle)
		if issues == nil {
			issues = []scriptIssue{}
		}
		mode := readinessMode{Ready: len(issues) == 0, Issues: issues}
		if bundle {
			report.Bundle = mode
		} else {
			report.Line = mode
		}
	}
	switch {
	case report.Line.Ready:
		report.Status = "ready"
	case report.Bundle.Ready:
		report.Status = "bundle_ready"
	default:
		report.Status = "not_ready"
	}

	convention := nullableConvention(f.Convention)
	for _, e := range c.examples[f.ID] {
		for _, issue := range checkExampleAgainst(e.Script, exampleTarget{f.Source, f.Interface, f.Name, convention}) {
			issue.Field = "examples." + strconv.FormatInt(e.ID, 10)
			report.Warnings = append(report.Warnings, issue)
		}
	}
	return report
}

func nullableConvention(v sql.NullInt64) *int64 {
	if !v.Valid {
		return nil
	}
	return &v.Int64
}

// ownedFields lists a Function's own fields in composer order: position
// (NULL positions last), then name. Names are unique within a Function, so
// the MCP's duplicate-link and ambiguous-definition checks cannot fire.
func ownedFields(rows []store.FunctionParameter, f store.Function) []readinessField {
	fields := make([]readinessField, 0, len(rows))
	for _, r := range rows {
		fields = append(fields, readinessField{
			Name: r.Name, DeviceName: f.Interface, Required: r.Required != 0, Definition: true, owned: r,
		})
	}
	sort.SliceStable(fields, func(i, j int) bool {
		a, b := fields[i].owned.Position, fields[j].owned.Position
		if a.Valid != b.Valid {
			return a.Valid
		}
		if a.Int64 != b.Int64 {
			return a.Int64 < b.Int64
		}
		return fields[i].Name < fields[j].Name
	})
	return fields
}

// unauditedKeyCount reports factual key-audit gaps. Line composition covers a
// key only by a line audit; bundle composition covers it by either line or
// bundle because line-valid keys remain valid inside INI bundles.
func unauditedKeyCount(report readinessReport, scope string) int {
	count := 0
	for _, fields := range [][]readinessField{report.Parameters, report.Criteria} {
		for _, field := range fields {
			covered := field.ScriptKey == "line" || (scope == "bundle" && field.ScriptKey == "bundle")
			if !covered {
				count++
			}
		}
	}
	return count
}

// supportIssues mirrors script-audit-mcp grammar.rs
// support_issues_with_bundle_keys with the grammar read from the database.
func supportIssues(f store.Function, grammar *store.FunctionGrammar, params, criteria []readinessField, bundle bool) []scriptIssue {
	unsupported := func(field, message string) scriptIssue {
		return scriptIssue{Field: field, Code: "unsupported_grammar", Message: message}
	}
	if grammar == nil {
		return []scriptIssue{unsupported("function", "no audited grammar profile for this function")}
	}
	if !bundle && grammar.Scope != "line" {
		return []scriptIssue{unsupported("function", "grammar is audited for INI bundles only")}
	}
	wantConvention := map[string]int64{"raw": 1, "named": 2}[grammar.Encoding]
	if !f.Convention.Valid || f.Convention.Int64 != wantConvention {
		return []scriptIssue{unsupported("function",
			grammar.Encoding+" grammar requires convention "+strconv.FormatInt(wantConvention, 10))}
	}
	var issues []scriptIssue
	raw := grammar.Encoding == "raw"
	if raw && len(params) != 1 {
		issues = append(issues, unsupported("params", "audited SSH operations require one payload definition"))
	}
	for _, group := range []struct {
		prefix, kind string
		fields       []readinessField
	}{{"params", "parameter", params}, {"criteria", "criterion", criteria}} {
		if raw && len(group.fields) > 1 {
			issues = append(issues, unsupported(group.prefix, "raw profile requires at most one linked definition"))
		}
		for _, field := range group.fields {
			key := group.prefix + "." + field.Name
			if !raw && !(field.ScriptKey == "line" || (bundle && field.ScriptKey == "bundle")) {
				issues = append(issues, unsupported(key, "dictionary-to-script key mapping has not been audited"))
			}
			d := field.owned
			if !validTypes[d.Type] {
				issues = append(issues, scriptIssue{key, "unsupported_type", "unsupported type: " + d.Type})
			}
			if !validCardinalities[d.Cardinality] {
				issues = append(issues, scriptIssue{key, "unsupported_cardinality", "cardinality must be SINGLE or MULTIPLE"})
			}
			if _, err := compileValuePattern(d.ValuePattern, d.Type, d.Cardinality); err != nil {
				issues = append(issues, scriptIssue{key, "unsupported_pattern", err.Error()})
			}
			if _, err := parseAllowed(d.AllowedValues); err != nil {
				issues = append(issues, scriptIssue{key, "unsupported_constraint", err.Error()})
			}
		}
	}
	return issues
}

func functionFromParam(c fiber.Ctx, q *store.Queries) (store.Function, error) {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return store.Function{}, c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid function id"})
	}
	f, err := q.GetFunction(c.Context(), id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return store.Function{}, c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "function not found"})
		}
		return store.Function{}, serverError(c, "read function", err)
	}
	return f, nil
}

func functionMCPReadiness(q *store.Queries) fiber.Handler {
	return func(c fiber.Ctx) error {
		f, err := functionFromParam(c, q)
		if f.ID == 0 {
			return err
		}
		catalog, err := loadFunctionMCPCatalog(c.Context(), q, f)
		if err != nil {
			return serverError(c, "load catalog", err)
		}
		return c.JSON(catalog.readiness(f))
	}
}

func mcpReadinessSummary(q *store.Queries) fiber.Handler {
	return func(c fiber.Ctx) error {
		catalog, err := loadMCPCatalog(c.Context(), q)
		if err != nil {
			return serverError(c, "load catalog", err)
		}
		items := make([]fiber.Map, 0, len(catalog.functions))
		counts := map[string]int{"ready": 0, "bundle_ready": 0, "not_ready": 0}
		for _, f := range catalog.functions {
			r := catalog.readiness(f)
			counts[r.Status]++
			encoding, scope := "", ""
			if r.Grammar != nil {
				encoding, scope = r.Grammar.Encoding, r.Grammar.Scope
			}
			items = append(items, fiber.Map{
				"function_id": f.ID, "source": f.Source, "interface": f.Interface, "name": f.Name,
				"status": r.Status, "grammar_encoding": encoding, "grammar_scope": scope,
				"line_issue_count": len(r.Line.Issues), "bundle_issue_count": len(r.Bundle.Issues),
				"warning_count": len(r.Warnings), "parameter_count": len(r.Parameters), "criteria_count": len(r.Criteria),
				"unaudited_line_key_count":   unauditedKeyCount(r, "line"),
				"unaudited_bundle_key_count": unauditedKeyCount(r, "bundle"),
			})
		}
		return c.JSON(fiber.Map{"items": items, "counts": counts, "total": len(items)})
	}
}

type grammarBody struct {
	Encoding  string `json:"encoding"`
	Scope     string `json:"scope"`
	AuditedBy string `json:"audited_by"`
	Note      string `json:"note"`
}

type scriptKeyBody struct {
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	Scope     string `json:"scope"`
	AuditedBy string `json:"audited_by"`
	Note      string `json:"note"`
}

var grammarScopes = map[string]bool{"line": true, "bundle": true}

func getGrammar(q *store.Queries) fiber.Handler {
	return func(c fiber.Ctx) error {
		f, err := functionFromParam(c, q)
		if f.ID == 0 {
			return err
		}
		var view *grammarView
		g, err := q.GetFunctionGrammar(c.Context(), store.GetFunctionGrammarParams{
			FunctionSource: f.Source, FunctionInterface: f.Interface, FunctionName: f.Name,
		})
		switch {
		case err == nil:
			view = &grammarView{g.Encoding, g.Scope, g.AuditedBy, g.AuditedAt, g.Note}
		case !errors.Is(err, sql.ErrNoRows):
			return serverError(c, "read grammar", err)
		}
		keys, err := q.ListScriptKeyAudits(c.Context(), store.ListScriptKeyAuditsParams{
			FunctionSource: f.Source, FunctionInterface: f.Interface, FunctionName: f.Name,
		})
		if err != nil {
			return serverError(c, "list script keys", err)
		}
		items := make([]fiber.Map, 0, len(keys))
		for _, k := range keys {
			items = append(items, fiber.Map{
				"kind": k.Kind, "name": k.Name, "scope": k.Scope,
				"audited_by": k.AuditedBy, "audited_at": k.AuditedAt, "note": k.Note,
			})
		}
		return c.JSON(fiber.Map{"grammar": view, "script_keys": items})
	}
}

func putGrammar(q *store.Queries) fiber.Handler {
	return func(c fiber.Ctx) error {
		f, err := functionFromParam(c, q)
		if f.ID == 0 {
			return err
		}
		var b grammarBody
		if err := c.Bind().Body(&b); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid JSON body"})
		}
		b.Encoding, b.Scope = strings.TrimSpace(b.Encoding), strings.TrimSpace(b.Scope)
		b.AuditedBy = strings.TrimSpace(b.AuditedBy)
		fields := map[string]string{}
		if b.Encoding != "raw" && b.Encoding != "named" {
			fields["encoding"] = "must be raw or named"
		}
		if !grammarScopes[b.Scope] {
			fields["scope"] = "must be line or bundle"
		}
		if b.AuditedBy == "" {
			fields["audited_by"] = "is required"
		}
		if len(fields) > 0 {
			return validationError(c, fields)
		}
		now := time.Now().UTC().Format(time.RFC3339)
		g, err := q.UpsertFunctionGrammar(c.Context(), store.UpsertFunctionGrammarParams{
			FunctionSource: f.Source, FunctionInterface: f.Interface, FunctionName: f.Name,
			Encoding: b.Encoding, Scope: b.Scope, AuditedBy: b.AuditedBy, AuditedAt: now,
			Note: strings.TrimSpace(b.Note), Now: now,
		})
		if err != nil {
			return serverError(c, "save grammar", err)
		}
		return c.JSON(grammarView{g.Encoding, g.Scope, g.AuditedBy, g.AuditedAt, g.Note})
	}
}

func deleteGrammar(q *store.Queries) fiber.Handler {
	return func(c fiber.Ctx) error {
		f, err := functionFromParam(c, q)
		if f.ID == 0 {
			return err
		}
		affected, err := q.DeleteFunctionGrammar(c.Context(), store.DeleteFunctionGrammarParams{
			FunctionSource: f.Source, FunctionInterface: f.Interface, FunctionName: f.Name,
		})
		if err != nil {
			return serverError(c, "delete grammar", err)
		}
		if affected == 0 {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "grammar not found"})
		}
		return c.SendStatus(fiber.StatusNoContent)
	}
}

func putScriptKey(q *store.Queries) fiber.Handler {
	return func(c fiber.Ctx) error {
		f, err := functionFromParam(c, q)
		if f.ID == 0 {
			return err
		}
		var b scriptKeyBody
		if err := c.Bind().Body(&b); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid JSON body"})
		}
		b.Kind, b.Name = strings.TrimSpace(b.Kind), strings.TrimSpace(b.Name)
		b.Scope, b.AuditedBy = strings.TrimSpace(b.Scope), strings.TrimSpace(b.AuditedBy)
		fields := map[string]string{}
		if b.Kind != "parameter" && b.Kind != "criterion" {
			fields["kind"] = "must be parameter or criterion"
		}
		if b.Name == "" {
			fields["name"] = "is required"
		}
		if !grammarScopes[b.Scope] {
			fields["scope"] = "must be line or bundle"
		}
		if b.AuditedBy == "" {
			fields["audited_by"] = "is required"
		}
		if len(fields) > 0 {
			return validationError(c, fields)
		}
		now := time.Now().UTC().Format(time.RFC3339)
		k, err := q.UpsertScriptKeyAudit(c.Context(), store.UpsertScriptKeyAuditParams{
			FunctionSource: f.Source, FunctionInterface: f.Interface, FunctionName: f.Name,
			Kind: b.Kind, Name: b.Name, Scope: b.Scope, AuditedBy: b.AuditedBy, AuditedAt: now,
			Note: strings.TrimSpace(b.Note), Now: now,
		})
		if err != nil {
			return serverError(c, "save script key", err)
		}
		return c.JSON(fiber.Map{
			"kind": k.Kind, "name": k.Name, "scope": k.Scope,
			"audited_by": k.AuditedBy, "audited_at": k.AuditedAt, "note": k.Note,
		})
	}
}

func deleteScriptKey(q *store.Queries) fiber.Handler {
	return func(c fiber.Ctx) error {
		f, err := functionFromParam(c, q)
		if f.ID == 0 {
			return err
		}
		affected, err := q.DeleteScriptKeyAudit(c.Context(), store.DeleteScriptKeyAuditParams{
			FunctionSource: f.Source, FunctionInterface: f.Interface, FunctionName: f.Name,
			Kind: c.Params("kind"), Name: c.Params("name"),
		})
		if err != nil {
			return serverError(c, "delete script key", err)
		}
		if affected == 0 {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "script key not found"})
		}
		return c.SendStatus(fiber.StatusNoContent)
	}
}
