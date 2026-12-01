package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"webprogfndb/internal/store"
)

// Catalog review queue: legacy rows the placement rules could not put on
// exactly one Function, plus the live Global Functions (blank interface)
// that still have to be moved to a Device with PUT /api/functions/:id.

var (
	reviewKinds    = map[string]bool{"parameter": true, "criterion": true, "example": true}
	reviewReasons  = map[string]bool{"orphan": true, "cross_device": true, "ambiguous": true, "duplicate": true, "unlinked_definition": true, "missing_function": true}
	reviewStatuses = map[string]bool{"pending": true, "assigned": true, "discarded": true}
)

func registerReviewRoutes(app *fiber.App, q *store.Queries, d *sql.DB) {
	app.Get("/api/review", listReview(q))
	app.Get("/api/review/summary", reviewSummary(q))
	app.Post("/api/review/discard", discardReviewItems(q, d))
	app.Post("/api/review/:id/assign", assignReviewItem(q, d))
}

func reviewItemResponse(r store.CatalogReviewItem) fiber.Map {
	var resolved *int64
	if r.ResolvedFunctionID.Valid {
		v := r.ResolvedFunctionID.Int64
		resolved = &v
	}
	payload := r.Payload
	if len(payload) == 0 {
		payload = json.RawMessage("{}")
	}
	return fiber.Map{
		"id":                   r.ID,
		"kind":                 r.Kind,
		"reason":               r.Reason,
		"status":               r.Status,
		"function_source":      r.FunctionSource,
		"function_interface":   r.FunctionInterface,
		"function_name":        r.FunctionName,
		"device_name":          r.DeviceName,
		"name":                 r.Name,
		"payload":              payload,
		"resolved_function_id": resolved,
		"created_at":           r.CreatedAt,
	}
}

func reviewCounts(ctx context.Context, q *store.Queries) (fiber.Map, error) {
	pending, err := q.CountPendingReviewItems(ctx)
	if err != nil {
		return nil, err
	}
	globals, err := q.CountGlobalFunctions(ctx)
	if err != nil {
		return nil, err
	}
	return fiber.Map{"pending": pending, "global_functions": globals}, nil
}

func reviewSummary(q *store.Queries) fiber.Handler {
	return func(c fiber.Ctx) error {
		counts, err := reviewCounts(c.Context(), q)
		if err != nil {
			return serverError(c, "count review items", err)
		}
		return c.JSON(counts)
	}
}

// reviewFilter reads an enum query filter; blank means "no filter".
func reviewFilter(c fiber.Ctx, key string, valid map[string]bool, fields map[string]string) sql.NullString {
	v := strings.TrimSpace(c.Query(key))
	if v == "" {
		return sql.NullString{}
	}
	if !valid[v] {
		fields[key] = "unknown " + key + " '" + v + "'"
	}
	return sql.NullString{String: v, Valid: true}
}

func listReview(q *store.Queries) fiber.Handler {
	return func(c fiber.Ctx) error {
		lq := parseListQuery(c)
		fields := map[string]string{}
		kind := reviewFilter(c, "kind", reviewKinds, fields)
		reason := reviewFilter(c, "reason", reviewReasons, fields)
		status := reviewFilter(c, "status", reviewStatuses, fields)
		if !status.Valid {
			status = sql.NullString{String: "pending", Valid: true}
		}
		if len(fields) > 0 {
			return validationError(c, fields)
		}
		search := sql.NullString{}
		if p := likePattern(lq.search); p != "" {
			search = sql.NullString{String: p, Valid: true}
		}

		total, err := q.CountReviewItems(c.Context(), store.CountReviewItemsParams{
			Kind: kind, Reason: reason, Status: status, Search: search,
		})
		if err != nil {
			return serverError(c, "count review items", err)
		}
		items := []fiber.Map{}
		if lq.offset() < total {
			rows, err := q.ListReviewItems(c.Context(), store.ListReviewItemsParams{
				Kind: kind, Reason: reason, Status: status, Search: search,
				PageSize: lq.pageSize, PageOffset: lq.offset(),
			})
			if err != nil {
				return serverError(c, "list review items", err)
			}
			for _, r := range rows {
				items = append(items, reviewItemResponse(r))
			}
		}
		globals, err := q.ListGlobalFunctions(c.Context())
		if err != nil {
			return serverError(c, "list global functions", err)
		}
		globalItems := make([]fiber.Map, 0, len(globals))
		for _, f := range globals {
			globalItems = append(globalItems, functionResponse(f))
		}
		counts, err := reviewCounts(c.Context(), q)
		if err != nil {
			return serverError(c, "count review items", err)
		}
		return c.JSON(fiber.Map{
			"items":            items,
			"total":            total,
			"page":             lq.page,
			"page_size":        lq.pageSize,
			"global_functions": globalItems,
			"counts":           counts,
		})
	}
}

// reviewPayload is the JSON written by catalog.linkItem / exampleItem /
// the unlinked-definition item: every value needed to recreate the row.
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

// errReviewResolved signals that the item was resolved concurrently.
var errReviewResolved = errors.New("review item is already resolved")

func reviewResolvedConflict(c fiber.Ctx) error {
	return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": errReviewResolved.Error()})
}

func assignReviewItem(q *store.Queries, d *sql.DB) fiber.Handler {
	return func(c fiber.Ctx) error {
		id, err := strconv.ParseInt(c.Params("id"), 10, 64)
		if err != nil {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "review item not found"})
		}
		var body struct {
			FunctionID int64 `json:"function_id"`
		}
		if err := c.Bind().Body(&body); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid JSON body"})
		}
		item, err := q.GetReviewItem(c.Context(), id)
		if errors.Is(err, sql.ErrNoRows) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "review item not found"})
		}
		if err != nil {
			return serverError(c, "read review item", err)
		}
		if item.Status != "pending" {
			return reviewResolvedConflict(c)
		}
		fn, err := q.GetFunction(c.Context(), body.FunctionID)
		if errors.Is(err, sql.ErrNoRows) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "function not found"})
		}
		if err != nil {
			return serverError(c, "read function", err)
		}
		if fn.Interface == "" {
			return validationError(c, map[string]string{
				"interface": "the target function is Global; move it to a Device first",
			})
		}

		var p reviewPayload
		if len(item.Payload) > 0 {
			if err := json.Unmarshal(item.Payload, &p); err != nil {
				return serverError(c, "decode review item payload", err)
			}
		}
		insert, rejected := ownedRowInsert(item, p, fn.ID)
		if rejected != nil {
			return validationError(c, rejected)
		}

		now := time.Now().UTC().Format(time.RFC3339)
		var resolved store.CatalogReviewItem
		err = func() error {
			tx, err := d.BeginTx(c.Context(), nil)
			if err != nil {
				return err
			}
			defer tx.Rollback()
			tq := q.WithTx(tx)
			if err := insert(c.Context(), tq, now); err != nil {
				return err
			}
			n, err := tq.ResolveReviewItem(c.Context(), store.ResolveReviewItemParams{
				Status:             "assigned",
				ResolvedFunctionID: sql.NullInt64{Int64: fn.ID, Valid: true},
				ResolvedAt:         sql.NullString{String: now, Valid: true},
				ID:                 item.ID,
			})
			if err != nil {
				return err
			}
			if n == 0 {
				return errReviewResolved
			}
			if resolved, err = tq.GetReviewItem(c.Context(), item.ID); err != nil {
				return err
			}
			return tx.Commit()
		}()
		if err != nil {
			if errors.Is(err, errReviewResolved) {
				return reviewResolvedConflict(c)
			}
			if store.IsUniqueViolation(err) {
				if item.Kind == "example" {
					return exampleConflict(c)
				}
				return fieldConflict(c, item.Name)
			}
			return serverError(c, "assign review item", err)
		}
		return c.JSON(reviewItemResponse(resolved))
	}
}

// ownedRowInsert validates the payload with the owned-CRUD rules and
// returns the insert to run inside the assign transaction, or the
// field-level validation messages.
func ownedRowInsert(item store.CatalogReviewItem, p reviewPayload, functionID int64) (func(context.Context, *store.Queries, string) error, map[string]string) {
	if item.Kind == "example" {
		script := strings.TrimSpace(p.Script)
		if script == "" {
			script = strings.TrimSpace(item.Name)
		}
		if script == "" {
			return nil, map[string]string{"script": "script is required"}
		}
		return func(ctx context.Context, tq *store.Queries, now string) error {
			_, err := tq.InsertFunctionExample(ctx, store.InsertFunctionExampleParams{
				FunctionID: functionID, Script: script, Meaning: p.Meaning,
				CreatedAt: now, UpdatedAt: now,
			})
			return err
		}, nil
	}

	b := fieldBody{
		definitionBody: definitionBody{
			Name:          item.Name,
			Description:   &p.Description,
			Type:          p.Type,
			Unit:          &p.Unit,
			DefaultValue:  p.DefaultValue,
			AllowedValues: &p.AllowedValues,
			Cardinality:   &p.Cardinality,
			ValuePattern:  &p.ValuePattern,
			Required:      &p.Required,
		},
		Position:   p.Position,
		SourceFile: &p.SourceFile,
	}
	if fields := b.validate(); len(fields) > 0 {
		return nil, fields
	}
	params := store.InsertFunctionParameterParams{
		FunctionID:    functionID,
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
	}
	return func(ctx context.Context, tq *store.Queries, now string) error {
		params.CreatedAt, params.UpdatedAt = now, now
		var err error
		if item.Kind == "criterion" {
			_, err = tq.InsertFunctionCriterion(ctx, store.InsertFunctionCriterionParams(params))
		} else {
			_, err = tq.InsertFunctionParameter(ctx, params)
		}
		return err
	}, nil
}

func discardReviewItems(q *store.Queries, d *sql.DB) fiber.Handler {
	return func(c fiber.Ctx) error {
		var body struct {
			IDs []int64 `json:"ids"`
		}
		if err := c.Bind().Body(&body); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid JSON body"})
		}
		now := sql.NullString{String: time.Now().UTC().Format(time.RFC3339), Valid: true}
		var discarded int64
		err := func() error {
			tx, err := d.BeginTx(c.Context(), nil)
			if err != nil {
				return err
			}
			defer tx.Rollback()
			tq := q.WithTx(tx)
			for _, id := range body.IDs {
				n, err := tq.ResolveReviewItem(c.Context(), store.ResolveReviewItemParams{
					Status: "discarded", ResolvedAt: now, ID: id,
				})
				if err != nil {
					return err
				}
				discarded += n
			}
			return tx.Commit()
		}()
		if err != nil {
			return serverError(c, "discard review items", err)
		}
		return c.JSON(fiber.Map{"discarded": discarded})
	}
}
