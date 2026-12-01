package api

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"webprogfndb/internal/store"
)

// Function-owned Parameters and Criteria: every field belongs to exactly
// one Function and is unique by name within it. The two field kinds share
// one shape, so the handlers are generic over a fieldStore adapter; the
// generated criterion types are structurally identical to the parameter
// types and are converted directly.

// validTypes is the Type vocabulary observed in the knowledge workbook:
// int, double, string, list[int].
var validTypes = map[string]bool{
	"int":       true,
	"double":    true,
	"string":    true,
	"list[int]": true,
}

// validCardinalities is the Cardinality vocabulary from CONTEXT.md.
var validCardinalities = map[string]bool{
	"SINGLE":   true,
	"MULTIPLE": true,
}

// definitionBody is the JSON shape of a field's definition values. The
// parameter and criterion shapes are identical (CONTEXT.md), so validation
// is shared.
type definitionBody struct {
	Name          string  `json:"name"`
	Description   *string `json:"description"`
	Type          string  `json:"type"`
	Unit          *string `json:"unit"`
	DefaultValue  *string `json:"default_value"`
	AllowedValues *string `json:"allowed_values"`
	Cardinality   *string `json:"cardinality"`
	ValuePattern  *string `json:"value_pattern"`
	Required      *bool   `json:"required"`
}

// validateDefinition enforces the definitions' own constraints:
// - name required
// - type one of the known vocabulary
// - cardinality SINGLE/MULTIPLE
// - allowed_values must be a `{v1,v2,...}` set whose members parse per type
// - default_value must parse per type and (when a set exists) be a member
func validateDefinition(b *definitionBody) map[string]string {
	fields := map[string]string{}
	b.Name = strings.TrimSpace(b.Name)
	b.Type = strings.TrimSpace(b.Type)

	if b.Name == "" {
		fields["name"] = "is required"
	}
	if b.Type == "" {
		b.Type = "string"
	}
	if !validTypes[b.Type] {
		fields["type"] = "must be int, double, string or list[int]"
	}

	cardinality := "SINGLE"
	if b.Cardinality != nil && strings.TrimSpace(*b.Cardinality) != "" {
		cardinality = strings.ToUpper(strings.TrimSpace(*b.Cardinality))
	}
	if !validCardinalities[cardinality] {
		fields["cardinality"] = "must be SINGLE or MULTIPLE"
	}
	b.Cardinality = &cardinality

	raw := ""
	if b.AllowedValues != nil {
		raw = strings.TrimSpace(*b.AllowedValues)
		b.AllowedValues = &raw
	}
	var rule allowedRule
	// "{}" predates the MCP grammar and still means "unconstrained" here;
	// MCP readiness reports it.
	if raw != "" && raw != "{}" {
		parsed, err := parseAllowed(raw)
		if err != nil {
			fields["allowed_values"] = err.Error()
		} else {
			rule = parsed
			for _, v := range rule.set {
				if !valueParsesAs(b.Type, v) {
					fields["allowed_values"] = "value '" + v + "' does not match type " + b.Type
					break
				}
			}
			if rule.kind == "range" && b.Type != "int" && b.Type != "double" && b.Type != "list[int]" {
				fields["allowed_values"] = "a numeric range requires type int, double or list[int]"
			}
		}
	}

	if b.DefaultValue != nil {
		dv := strings.TrimSpace(*b.DefaultValue)
		b.DefaultValue = &dv
		if dv != "" {
			if !valueParsesAs(b.Type, dv) {
				fields["default_value"] = "'" + dv + "' does not match type " + b.Type
			} else if !defaultAllowed(rule, b.Type, dv) {
				fields["default_value"] = "'" + dv + "' is not permitted by the allowed values"
			}
		}
	}

	if b.ValuePattern != nil {
		vp := strings.TrimSpace(*b.ValuePattern)
		b.ValuePattern = &vp
		if vp != "" && fields["type"] == "" && fields["cardinality"] == "" {
			if _, err := compileValuePattern(vp, b.Type, cardinality); err != nil {
				fields["value_pattern"] = err.Error()
			}
		}
	}
	return fields
}

// defaultAllowed checks every comma-separated member of a list default.
func defaultAllowed(rule allowedRule, defType, value string) bool {
	if defType != "list[int]" {
		return rule.accepts(value)
	}
	for _, part := range strings.Split(value, ",") {
		if !rule.accepts(strings.TrimSpace(part)) {
			return false
		}
	}
	return true
}

// valueParsesAs reports whether a single value literal parses as the given
// definition type.
func valueParsesAs(defType, v string) bool {
	switch defType {
	case "int":
		_, err := strconv.ParseInt(v, 10, 64)
		return err == nil
	case "double":
		_, err := strconv.ParseFloat(v, 64)
		return err == nil
	case "list[int]":
		for _, part := range strings.Split(v, ",") {
			if _, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64); err != nil {
				return false
			}
		}
		return true
	default:
		return true
	}
}

// nullStrPtr converts an optional JSON string into a sql.NullString for
// the generated nullable-column parameter.
func nullStrPtr(p *string) sql.NullString {
	if p == nil || strings.TrimSpace(*p) == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: strings.TrimSpace(*p), Valid: true}
}

func boolToInt64(b *bool) int64 {
	if b == nil || !*b {
		return 0
	}
	return 1
}

// fieldBody is the create/update payload of a Function-owned field. PUT is
// a full replace, except that an omitted source_file keeps the stored one.
type fieldBody struct {
	definitionBody
	Position   *int64  `json:"position"`
	SourceFile *string `json:"source_file"`
}

func (b *fieldBody) validate() map[string]string {
	fields := validateDefinition(&b.definitionBody)
	if b.Position != nil && *b.Position < 1 {
		fields["position"] = "must be a positive integer"
	}
	return fields
}

func (b *fieldBody) nullPosition() sql.NullInt64 {
	if b.Position == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: *b.Position, Valid: true}
}

// fieldStore adapts one field table's generated queries. Rows and params
// use the parameter types; the criterion adapter converts.
type fieldStore struct {
	noun   string
	list   func(ctx context.Context, functionID int64) ([]store.FunctionParameter, error)
	get    func(ctx context.Context, p store.GetFunctionParameterParams) (store.FunctionParameter, error)
	insert func(ctx context.Context, p store.InsertFunctionParameterParams) (store.FunctionParameter, error)
	update func(ctx context.Context, p store.UpdateFunctionParameterParams) (store.FunctionParameter, error)
	remove func(ctx context.Context, p store.DeleteFunctionParameterParams) (int64, error)
}

func parameterFieldStore(q *store.Queries) fieldStore {
	return fieldStore{
		noun:   "parameter",
		list:   q.ListFunctionParameters,
		get:    q.GetFunctionParameter,
		insert: q.InsertFunctionParameter,
		update: q.UpdateFunctionParameter,
		remove: q.DeleteFunctionParameter,
	}
}

func criterionFieldStore(q *store.Queries) fieldStore {
	return fieldStore{
		noun: "criterion",
		list: func(ctx context.Context, functionID int64) ([]store.FunctionParameter, error) {
			rows, err := q.ListFunctionCriteria(ctx, functionID)
			if err != nil {
				return nil, err
			}
			out := make([]store.FunctionParameter, 0, len(rows))
			for _, r := range rows {
				out = append(out, store.FunctionParameter(r))
			}
			return out, nil
		},
		get: func(ctx context.Context, p store.GetFunctionParameterParams) (store.FunctionParameter, error) {
			r, err := q.GetFunctionCriterion(ctx, store.GetFunctionCriterionParams(p))
			return store.FunctionParameter(r), err
		},
		insert: func(ctx context.Context, p store.InsertFunctionParameterParams) (store.FunctionParameter, error) {
			r, err := q.InsertFunctionCriterion(ctx, store.InsertFunctionCriterionParams(p))
			return store.FunctionParameter(r), err
		},
		update: func(ctx context.Context, p store.UpdateFunctionParameterParams) (store.FunctionParameter, error) {
			r, err := q.UpdateFunctionCriterion(ctx, store.UpdateFunctionCriterionParams(p))
			return store.FunctionParameter(r), err
		},
		remove: func(ctx context.Context, p store.DeleteFunctionParameterParams) (int64, error) {
			return q.DeleteFunctionCriterion(ctx, store.DeleteFunctionCriterionParams(p))
		},
	}
}

// registerFunctionFieldRoutes wires /api/functions/:id/parameters and
// /api/functions/:id/criteria.
func registerFunctionFieldRoutes(app *fiber.App, q *store.Queries) {
	for segment, s := range map[string]fieldStore{
		"parameters": parameterFieldStore(q),
		"criteria":   criterionFieldStore(q),
	} {
		base := "/api/functions/:id/" + segment
		app.Get(base, listFields(q, s))
		app.Post(base, createField(q, s))
		app.Put(base+"/:fieldId", updateField(q, s))
		app.Delete(base+"/:fieldId", deleteField(q, s))
	}
}

// loadFunction resolves the :id parameter. It writes the 404/500 response
// itself and returns ok=false when the handler must stop.
func loadFunction(c fiber.Ctx, q *store.Queries) (store.Function, bool, error) {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return store.Function{}, false, c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "function not found"})
	}
	f, err := q.GetFunction(c.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		return store.Function{}, false, c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "function not found"})
	}
	if err != nil {
		return store.Function{}, false, serverError(c, "read function", err)
	}
	return f, true, nil
}

func fieldResponse(f store.FunctionParameter) fiber.Map {
	var position *int64
	if f.Position.Valid {
		p := f.Position.Int64
		position = &p
	}
	var defaultValue *string
	if f.DefaultValue.Valid {
		v := f.DefaultValue.String
		defaultValue = &v
	}
	return fiber.Map{
		"id":             f.ID,
		"function_id":    f.FunctionID,
		"name":           f.Name,
		"position":       position,
		"required":       f.Required != 0,
		"description":    f.Description,
		"type":           f.Type,
		"unit":           f.Unit,
		"default_value":  defaultValue,
		"allowed_values": f.AllowedValues,
		"cardinality":    f.Cardinality,
		"value_pattern":  f.ValuePattern,
		"source_file":    f.SourceFile,
		"created_at":     f.CreatedAt,
		"updated_at":     f.UpdatedAt,
	}
}

func parseFieldBody(c fiber.Ctx) (*fieldBody, error) {
	var b fieldBody
	if err := c.Bind().Body(&b); err != nil {
		return nil, c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid JSON body"})
	}
	if fields := b.validate(); len(fields) > 0 {
		return nil, validationError(c, fields)
	}
	return &b, nil
}

func fieldConflict(c fiber.Ctx, name string) error {
	return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": name + " already exists on this function"})
}

func listFields(q *store.Queries, s fieldStore) fiber.Handler {
	return func(c fiber.Ctx) error {
		f, ok, err := loadFunction(c, q)
		if !ok {
			return err
		}
		rows, err := s.list(c.Context(), f.ID)
		if err != nil {
			return serverError(c, "list "+s.noun+"s", err)
		}
		items := make([]fiber.Map, 0, len(rows))
		for _, r := range rows {
			items = append(items, fieldResponse(r))
		}
		return c.JSON(fiber.Map{"items": items})
	}
}

func createField(q *store.Queries, s fieldStore) fiber.Handler {
	return func(c fiber.Ctx) error {
		f, ok, err := loadFunction(c, q)
		if !ok {
			return err
		}
		b, err := parseFieldBody(c)
		if b == nil {
			return err
		}
		now := time.Now().UTC().Format(time.RFC3339)
		row, err := s.insert(c.Context(), store.InsertFunctionParameterParams{
			FunctionID:    f.ID,
			Name:          b.Name,
			Position:      b.nullPosition(),
			Required:      boolToInt64(b.Required),
			Description:   deref(b.Description),
			Type:          b.Type,
			Unit:          deref(b.Unit),
			DefaultValue:  nullStrPtr(b.DefaultValue),
			AllowedValues: deref(b.AllowedValues),
			Cardinality:   deref(b.Cardinality),
			ValuePattern:  deref(b.ValuePattern),
			SourceFile:    strings.TrimSpace(deref(b.SourceFile)),
			CreatedAt:     now,
			UpdatedAt:     now,
		})
		if err != nil {
			if store.IsUniqueViolation(err) {
				return fieldConflict(c, b.Name)
			}
			return serverError(c, "create "+s.noun, err)
		}
		return c.Status(fiber.StatusCreated).JSON(fieldResponse(row))
	}
}

func parseFieldID(c fiber.Ctx) (int64, error) {
	return strconv.ParseInt(c.Params("fieldId"), 10, 64)
}

func updateField(q *store.Queries, s fieldStore) fiber.Handler {
	return func(c fiber.Ctx) error {
		f, ok, err := loadFunction(c, q)
		if !ok {
			return err
		}
		id, err := parseFieldID(c)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid field id"})
		}
		b, err := parseFieldBody(c)
		if b == nil {
			return err
		}
		current, err := s.get(c.Context(), store.GetFunctionParameterParams{ID: id, FunctionID: f.ID})
		if errors.Is(err, sql.ErrNoRows) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": s.noun + " not found"})
		}
		if err != nil {
			return serverError(c, "read "+s.noun, err)
		}
		sourceFile := current.SourceFile
		if b.SourceFile != nil {
			sourceFile = strings.TrimSpace(*b.SourceFile)
		}
		row, err := s.update(c.Context(), store.UpdateFunctionParameterParams{
			Name:          b.Name,
			Position:      b.nullPosition(),
			Required:      boolToInt64(b.Required),
			Description:   deref(b.Description),
			Type:          b.Type,
			Unit:          deref(b.Unit),
			DefaultValue:  nullStrPtr(b.DefaultValue),
			AllowedValues: deref(b.AllowedValues),
			Cardinality:   deref(b.Cardinality),
			ValuePattern:  deref(b.ValuePattern),
			SourceFile:    sourceFile,
			UpdatedAt:     time.Now().UTC().Format(time.RFC3339),
			ID:            id,
			FunctionID:    f.ID,
		})
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": s.noun + " not found"})
			}
			if store.IsUniqueViolation(err) {
				return fieldConflict(c, b.Name)
			}
			return serverError(c, "update "+s.noun, err)
		}
		return c.JSON(fieldResponse(row))
	}
}

func deleteField(q *store.Queries, s fieldStore) fiber.Handler {
	return func(c fiber.Ctx) error {
		f, ok, err := loadFunction(c, q)
		if !ok {
			return err
		}
		id, err := parseFieldID(c)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid field id"})
		}
		affected, err := s.remove(c.Context(), store.DeleteFunctionParameterParams{ID: id, FunctionID: f.ID})
		if err != nil {
			return serverError(c, "delete "+s.noun, err)
		}
		if affected == 0 {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": s.noun + " not found"})
		}
		return c.SendStatus(fiber.StatusNoContent)
	}
}
