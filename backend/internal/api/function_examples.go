package api

import (
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"webprogfndb/internal/store"
)

// Function-owned Examples: each Example belongs to exactly one Function and
// is unique by script within it.

type exampleBody struct {
	Script  string `json:"script"`
	Meaning string `json:"meaning"`
}

type exampleResponse struct {
	ID         int64  `json:"id"`
	FunctionID int64  `json:"function_id"`
	Script     string `json:"script"`
	Meaning    string `json:"meaning"`
	CreatedAt  string `json:"created_at"`
	UpdatedAt  string `json:"updated_at"`
	// ScriptIssues are structural problems the MCP would report for this
	// line. They warn; they never block a save.
	ScriptIssues []scriptIssue `json:"script_issues"`
}

// exampleScriptIssues checks an example line against its owning Function.
func exampleScriptIssues(f store.Function, script string) []scriptIssue {
	issues := checkExampleScript(script, []exampleTarget{
		{f.Source, f.Interface, f.Name, nullableConvention(f.Convention)},
	})
	if issues == nil {
		return []scriptIssue{}
	}
	return issues
}

func exampleItem(f store.Function, e store.FunctionExample) exampleResponse {
	return exampleResponse{
		ID:           e.ID,
		FunctionID:   e.FunctionID,
		Script:       e.Script,
		Meaning:      e.Meaning,
		CreatedAt:    e.CreatedAt,
		UpdatedAt:    e.UpdatedAt,
		ScriptIssues: exampleScriptIssues(f, e.Script),
	}
}

// registerFunctionExampleRoutes wires /api/functions/:id/examples.
func registerFunctionExampleRoutes(app *fiber.App, q *store.Queries) {
	base := "/api/functions/:id/examples"
	app.Get(base, listFunctionExamples(q))
	app.Post(base, createFunctionExample(q))
	app.Put(base+"/:exampleId", updateFunctionExample(q))
	app.Delete(base+"/:exampleId", deleteFunctionExample(q))
}

func parseExampleBody(c fiber.Ctx) (*exampleBody, error) {
	var b exampleBody
	if err := c.Bind().Body(&b); err != nil {
		return nil, c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid JSON body"})
	}
	b.Script = strings.TrimSpace(b.Script)
	if b.Script == "" {
		return nil, validationError(c, map[string]string{"script": "script is required"})
	}
	return &b, nil
}

func exampleConflict(c fiber.Ctx) error {
	return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": "this example already exists on this function"})
}

func parseExampleID(c fiber.Ctx) (int64, error) {
	return strconv.ParseInt(c.Params("exampleId"), 10, 64)
}

func listFunctionExamples(q *store.Queries) fiber.Handler {
	return func(c fiber.Ctx) error {
		f, ok, err := loadFunction(c, q)
		if !ok {
			return err
		}
		lq := parseListQuery(c)
		total, err := q.CountFunctionExamples(c.Context(), f.ID)
		if err != nil {
			return serverError(c, "count examples", err)
		}
		items := []exampleResponse{}
		if lq.offset() < total {
			rows, err := q.ListFunctionExamples(c.Context(), store.ListFunctionExamplesParams{
				FunctionID: f.ID, PageSize: lq.pageSize, PageOffset: lq.offset(),
			})
			if err != nil {
				return serverError(c, "list examples", err)
			}
			for _, r := range rows {
				items = append(items, exampleItem(f, r))
			}
		}
		return c.JSON(fiber.Map{
			"items":     items,
			"total":     total,
			"page":      lq.page,
			"page_size": lq.pageSize,
		})
	}
}

func createFunctionExample(q *store.Queries) fiber.Handler {
	return func(c fiber.Ctx) error {
		f, ok, err := loadFunction(c, q)
		if !ok {
			return err
		}
		b, err := parseExampleBody(c)
		if b == nil {
			return err
		}
		now := time.Now().UTC().Format(time.RFC3339)
		row, err := q.InsertFunctionExample(c.Context(), store.InsertFunctionExampleParams{
			FunctionID: f.ID,
			Script:     b.Script,
			Meaning:    b.Meaning,
			CreatedAt:  now,
			UpdatedAt:  now,
		})
		if err != nil {
			if store.IsUniqueViolation(err) {
				return exampleConflict(c)
			}
			return serverError(c, "create example", err)
		}
		return c.Status(fiber.StatusCreated).JSON(exampleItem(f, row))
	}
}

func updateFunctionExample(q *store.Queries) fiber.Handler {
	return func(c fiber.Ctx) error {
		f, ok, err := loadFunction(c, q)
		if !ok {
			return err
		}
		id, err := parseExampleID(c)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid example id"})
		}
		b, err := parseExampleBody(c)
		if b == nil {
			return err
		}
		row, err := q.UpdateFunctionExample(c.Context(), store.UpdateFunctionExampleParams{
			Script:     b.Script,
			Meaning:    b.Meaning,
			UpdatedAt:  time.Now().UTC().Format(time.RFC3339),
			ID:         id,
			FunctionID: f.ID,
		})
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "example not found"})
			}
			if store.IsUniqueViolation(err) {
				return exampleConflict(c)
			}
			return serverError(c, "update example", err)
		}
		return c.JSON(exampleItem(f, row))
	}
}

func deleteFunctionExample(q *store.Queries) fiber.Handler {
	return func(c fiber.Ctx) error {
		f, ok, err := loadFunction(c, q)
		if !ok {
			return err
		}
		id, err := parseExampleID(c)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid example id"})
		}
		affected, err := q.DeleteFunctionExample(c.Context(), store.DeleteFunctionExampleParams{ID: id, FunctionID: f.ID})
		if err != nil {
			return serverError(c, "delete example", err)
		}
		if affected == 0 {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "example not found"})
		}
		return c.SendStatus(fiber.StatusNoContent)
	}
}
