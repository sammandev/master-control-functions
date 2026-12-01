package api

import (
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gofiber/fiber/v3"
	"golang.org/x/text/unicode/norm"

	"webprogfndb/internal/store"
)

const (
	maxTroubleshootingRegistryLabelRunes = 64
	maxTroubleshootingRegistryKeyBytes   = 64
)

type troubleshootingRegistryBody struct {
	Label       *string `json:"label"`
	Description *string `json:"description"`
	SortOrder   *int64  `json:"sort_order"`
	Tone        *string `json:"tone"`
}

type troubleshootingRegistryReorderBody struct {
	Key     string `json:"key"`
	WithKey string `json:"with_key"`
}

type troubleshootingRegistryResponse struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Description string `json:"description"`
	SortOrder   int64  `json:"sort_order"`
	BuiltIn     bool   `json:"built_in"`
	GuideCount  int64  `json:"guide_count"`
	Tone        string `json:"tone,omitempty"`
}

func registerTroubleshootingRegistryRoutes(app *fiber.App, q *store.Queries, d *sql.DB) {
	app.Get("/api/troubleshooting/categories", listTroubleshootingCategories(q))
	app.Post("/api/troubleshooting/categories", createTroubleshootingCategory(q))
	app.Post("/api/troubleshooting/categories/reorder", reorderTroubleshootingCategories(q, d))
	app.Put("/api/troubleshooting/categories/:key", updateTroubleshootingCategory(q))
	app.Delete("/api/troubleshooting/categories/:key", deleteTroubleshootingCategory(q, d))
	app.Get("/api/troubleshooting/projects", listTroubleshootingProjects(q))
	app.Post("/api/troubleshooting/projects", createTroubleshootingProject(q))
	app.Post("/api/troubleshooting/projects/reorder", reorderTroubleshootingProjects(q, d))
	app.Put("/api/troubleshooting/projects/:key", updateTroubleshootingProject(q))
	app.Delete("/api/troubleshooting/projects/:key", deleteTroubleshootingProject(q))
}

func slugTroubleshootingKey(label string) string {
	var out strings.Builder
	separator := false
	for _, r := range norm.NFKD.String(strings.ToLower(strings.TrimSpace(label))) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			if separator && out.Len() > 0 {
				out.WriteByte('-')
			}
			out.WriteRune(r)
			separator = false
		} else {
			separator = true
		}
	}
	if out.Len() == 0 {
		return "item"
	}
	return capTroubleshootingKey(out.String(), maxTroubleshootingRegistryKeyBytes)
}

func capTroubleshootingKey(key string, limit int) string {
	if len(key) > limit {
		key = key[:limit]
	}
	key = strings.TrimRight(key, "-")
	if key == "" {
		return "item"
	}
	return key
}

func nextTroubleshootingKey(label string, existing map[string]bool) string {
	base := slugTroubleshootingKey(label)
	if !existing[base] {
		return base
	}
	for suffix := 2; ; suffix++ {
		token := "-" + strconv.Itoa(suffix)
		candidateBase := capTroubleshootingKey(base, maxTroubleshootingRegistryKeyBytes-len(token))
		candidate := candidateBase + token
		if !existing[candidate] {
			return candidate
		}
	}
}

func bindTroubleshootingRegistryBody(c fiber.Ctx) (troubleshootingRegistryBody, error) {
	var body troubleshootingRegistryBody
	if err := c.Bind().Body(&body); err != nil {
		return body, c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid JSON body"})
	}
	return body, nil
}

func registryLabelProblem(label string) string {
	if label == "" {
		return "is required"
	}
	if utf8.RuneCountInString(label) > maxTroubleshootingRegistryLabelRunes {
		return fmt.Sprintf("is too long (max %d characters)", maxTroubleshootingRegistryLabelRunes)
	}
	return ""
}

func categoryValues(body troubleshootingRegistryBody, existing *store.TroubleshootingCategory) (string, int64, map[string]string) {
	fields := map[string]string{}
	label := ""
	if existing != nil {
		label = existing.Label
	}
	if body.Label != nil {
		label = strings.TrimSpace(*body.Label)
	}
	if problem := registryLabelProblem(label); problem != "" {
		fields["label"] = problem
	}
	sortOrder := int64(0)
	if existing != nil {
		sortOrder = existing.SortOrder
	}
	if body.SortOrder != nil {
		sortOrder = *body.SortOrder
		if sortOrder <= 0 {
			fields["sort_order"] = "must be greater than zero"
		}
	}
	return label, sortOrder, fields
}

func projectValues(body troubleshootingRegistryBody, existing *store.TroubleshootingProject) (string, int64, map[string]string) {
	fields := map[string]string{}
	label := ""
	if existing != nil {
		label = existing.Label
	}
	if body.Label != nil {
		label = strings.TrimSpace(*body.Label)
	}
	if problem := registryLabelProblem(label); problem != "" {
		fields["label"] = problem
	}
	sortOrder := int64(0)
	if existing != nil {
		sortOrder = existing.SortOrder
	}
	if body.SortOrder != nil {
		sortOrder = *body.SortOrder
		if sortOrder <= 0 {
			fields["sort_order"] = "must be greater than zero"
		}
	}
	return label, sortOrder, fields
}

func categoryLabelExists(rows []store.TroubleshootingCategory, label, exceptKey string) bool {
	for _, row := range rows {
		if row.Key != exceptKey && strings.EqualFold(row.Label, label) {
			return true
		}
	}
	return false
}

func projectLabelExists(rows []store.TroubleshootingProject, label, exceptKey string) bool {
	for _, row := range rows {
		if row.Key != exceptKey && strings.EqualFold(row.Label, label) {
			return true
		}
	}
	return false
}

func nextCategoryOrder(rows []store.TroubleshootingCategory) int64 {
	var max int64
	for _, row := range rows {
		if row.SortOrder > max {
			max = row.SortOrder
		}
	}
	return max + 1
}

func nextProjectOrder(rows []store.TroubleshootingProject) int64 {
	var max int64
	for _, row := range rows {
		if row.SortOrder > max {
			max = row.SortOrder
		}
	}
	return max + 1
}

func createTroubleshootingCategory(q *store.Queries) fiber.Handler {
	return func(c fiber.Ctx) error {
		body, bindErr := bindTroubleshootingRegistryBody(c)
		if bindErr != nil {
			return bindErr
		}
		body.SortOrder = nil
		label, _, fields := categoryValues(body, nil)
		if len(fields) > 0 {
			return validationError(c, fields)
		}
		rows, err := q.ListTroubleshootingCategories(c.Context())
		if err != nil {
			return serverError(c, "list troubleshooting categories", err)
		}
		if categoryLabelExists(rows, label, "") {
			return validationError(c, map[string]string{"label": "already exists"})
		}
		keys := make(map[string]bool, len(rows))
		for _, row := range rows {
			keys[row.Key] = true
		}
		sortOrder := nextCategoryOrder(rows)
		var insertErr error
		for attempt := 0; attempt < 5; attempt++ {
			row, err := q.InsertTroubleshootingCategory(c.Context(), store.InsertTroubleshootingCategoryParams{
				Key:       nextTroubleshootingKey(label, keys),
				Label:     label,
				SortOrder: sortOrder,
			})
			if err == nil {
				return c.Status(fiber.StatusCreated).JSON(categoryRegistryResponse(row, 0))
			}
			insertErr = err
			if !store.IsUniqueViolation(err) {
				return serverError(c, "create troubleshooting category", err)
			}
			rows, err = q.ListTroubleshootingCategories(c.Context())
			if err != nil {
				return serverError(c, "reconcile troubleshooting category collision", err)
			}
			if categoryLabelExists(rows, label, "") {
				return validationError(c, map[string]string{"label": "already exists"})
			}
			for _, existing := range rows {
				keys[existing.Key] = true
			}
		}
		return serverError(c, "create troubleshooting category after key collisions", insertErr)
	}
}

func createTroubleshootingProject(q *store.Queries) fiber.Handler {
	return func(c fiber.Ctx) error {
		body, bindErr := bindTroubleshootingRegistryBody(c)
		if bindErr != nil {
			return bindErr
		}
		body.SortOrder = nil
		label, _, fields := projectValues(body, nil)
		if len(fields) > 0 {
			return validationError(c, fields)
		}
		rows, err := q.ListTroubleshootingProjects(c.Context())
		if err != nil {
			return serverError(c, "list troubleshooting projects", err)
		}
		if projectLabelExists(rows, label, "") {
			return validationError(c, map[string]string{"label": "already exists"})
		}
		keys := make(map[string]bool, len(rows))
		for _, row := range rows {
			keys[row.Key] = true
		}
		sortOrder := nextProjectOrder(rows)
		var insertErr error
		for attempt := 0; attempt < 5; attempt++ {
			row, err := q.InsertTroubleshootingProject(c.Context(), store.InsertTroubleshootingProjectParams{
				Key:       nextTroubleshootingKey(label, keys),
				Label:     label,
				SortOrder: sortOrder,
			})
			if err == nil {
				return c.Status(fiber.StatusCreated).JSON(projectRegistryResponse(row, 0))
			}
			insertErr = err
			if !store.IsUniqueViolation(err) {
				return serverError(c, "create troubleshooting project", err)
			}
			rows, err = q.ListTroubleshootingProjects(c.Context())
			if err != nil {
				return serverError(c, "reconcile troubleshooting project collision", err)
			}
			if projectLabelExists(rows, label, "") {
				return validationError(c, map[string]string{"label": "already exists"})
			}
			for _, existing := range rows {
				keys[existing.Key] = true
			}
		}
		return serverError(c, "create troubleshooting project after key collisions", insertErr)
	}
}

func updateTroubleshootingCategory(q *store.Queries) fiber.Handler {
	return func(c fiber.Ctx) error {
		key := c.Params("key")
		existing, err := q.GetTroubleshootingCategory(c.Context(), key)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "troubleshooting category not found"})
			}
			return serverError(c, "read troubleshooting category", err)
		}
		body, bindErr := bindTroubleshootingRegistryBody(c)
		if bindErr != nil {
			return bindErr
		}
		label, sortOrder, fields := categoryValues(body, &existing)
		if len(fields) == 0 {
			rows, listErr := q.ListTroubleshootingCategories(c.Context())
			if listErr != nil {
				return serverError(c, "list troubleshooting categories", listErr)
			}
			if categoryLabelExists(rows, label, key) {
				fields["label"] = "already exists"
			}
		}
		if len(fields) > 0 {
			return validationError(c, fields)
		}
		row, err := q.UpdateTroubleshootingCategory(c.Context(), store.UpdateTroubleshootingCategoryParams{
			Label: label, SortOrder: sortOrder, Key: key,
		})
		if err != nil {
			if store.IsUniqueViolation(err) {
				return validationError(c, map[string]string{"label": "already exists"})
			}
			return serverError(c, "update troubleshooting category", err)
		}
		count, err := registryCategoryCount(c, q, key)
		if err != nil {
			return serverError(c, "count troubleshooting category guides", err)
		}
		return c.JSON(categoryRegistryResponse(row, count))
	}
}

func updateTroubleshootingProject(q *store.Queries) fiber.Handler {
	return func(c fiber.Ctx) error {
		key := c.Params("key")
		existing, err := q.GetTroubleshootingProject(c.Context(), key)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "troubleshooting project not found"})
			}
			return serverError(c, "read troubleshooting project", err)
		}
		body, bindErr := bindTroubleshootingRegistryBody(c)
		if bindErr != nil {
			return bindErr
		}
		label, sortOrder, fields := projectValues(body, &existing)
		if len(fields) == 0 {
			rows, listErr := q.ListTroubleshootingProjects(c.Context())
			if listErr != nil {
				return serverError(c, "list troubleshooting projects", listErr)
			}
			if projectLabelExists(rows, label, key) {
				fields["label"] = "already exists"
			}
		}
		if len(fields) > 0 {
			return validationError(c, fields)
		}
		row, err := q.UpdateTroubleshootingProject(c.Context(), store.UpdateTroubleshootingProjectParams{
			Label: label, SortOrder: sortOrder, Key: key,
		})
		if err != nil {
			if store.IsUniqueViolation(err) {
				return validationError(c, map[string]string{"label": "already exists"})
			}
			return serverError(c, "update troubleshooting project", err)
		}
		count, err := registryProjectCount(c, q, key)
		if err != nil {
			return serverError(c, "count troubleshooting project guides", err)
		}
		return c.JSON(projectRegistryResponse(row, count))
	}
}

func reorderTroubleshootingCategories(q *store.Queries, d *sql.DB) fiber.Handler {
	return func(c fiber.Ctx) error {
		var body troubleshootingRegistryReorderBody
		if err := c.Bind().Body(&body); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid JSON body"})
		}
		body.Key = strings.TrimSpace(body.Key)
		body.WithKey = strings.TrimSpace(body.WithKey)
		fields := map[string]string{}
		if body.Key == "" {
			fields["key"] = "is required"
		}
		if body.WithKey == "" {
			fields["with_key"] = "is required"
		} else if body.WithKey == body.Key {
			fields["with_key"] = "must be different from key"
		}
		if len(fields) > 0 {
			return validationError(c, fields)
		}

		tx, err := d.BeginTx(c.Context(), nil)
		if err != nil {
			return serverError(c, "begin troubleshooting category reorder", err)
		}
		defer tx.Rollback()
		tq := q.WithTx(tx)
		first, err := tq.GetTroubleshootingCategory(c.Context(), body.Key)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "troubleshooting category not found"})
			}
			return serverError(c, "read troubleshooting category for reorder", err)
		}
		second, err := tq.GetTroubleshootingCategory(c.Context(), body.WithKey)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "troubleshooting category not found"})
			}
			return serverError(c, "read troubleshooting category for reorder", err)
		}
		firstOrder, secondOrder := first.SortOrder, second.SortOrder
		first, err = tq.UpdateTroubleshootingCategorySortOrder(c.Context(), store.UpdateTroubleshootingCategorySortOrderParams{
			Key: first.Key, SortOrder: secondOrder,
		})
		if err != nil {
			return serverError(c, "reorder troubleshooting category", err)
		}
		second, err = tq.UpdateTroubleshootingCategorySortOrder(c.Context(), store.UpdateTroubleshootingCategorySortOrderParams{
			Key: second.Key, SortOrder: firstOrder,
		})
		if err != nil {
			return serverError(c, "reorder troubleshooting category", err)
		}
		firstCount, err := registryCategoryCount(c, tq, first.Key)
		if err != nil {
			return serverError(c, "count troubleshooting category guides", err)
		}
		secondCount, err := registryCategoryCount(c, tq, second.Key)
		if err != nil {
			return serverError(c, "count troubleshooting category guides", err)
		}
		if err := tx.Commit(); err != nil {
			return serverError(c, "commit troubleshooting category reorder", err)
		}
		return c.JSON(fiber.Map{"items": []troubleshootingRegistryResponse{
			categoryRegistryResponse(first, firstCount), categoryRegistryResponse(second, secondCount),
		}})
	}
}

func reorderTroubleshootingProjects(q *store.Queries, d *sql.DB) fiber.Handler {
	return func(c fiber.Ctx) error {
		var body troubleshootingRegistryReorderBody
		if err := c.Bind().Body(&body); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid JSON body"})
		}
		body.Key = strings.TrimSpace(body.Key)
		body.WithKey = strings.TrimSpace(body.WithKey)
		fields := map[string]string{}
		if body.Key == "" {
			fields["key"] = "is required"
		}
		if body.WithKey == "" {
			fields["with_key"] = "is required"
		} else if body.WithKey == body.Key {
			fields["with_key"] = "must be different from key"
		}
		if len(fields) > 0 {
			return validationError(c, fields)
		}

		tx, err := d.BeginTx(c.Context(), nil)
		if err != nil {
			return serverError(c, "begin troubleshooting project reorder", err)
		}
		defer tx.Rollback()
		tq := q.WithTx(tx)
		first, err := tq.GetTroubleshootingProject(c.Context(), body.Key)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "troubleshooting project not found"})
			}
			return serverError(c, "read troubleshooting project for reorder", err)
		}
		second, err := tq.GetTroubleshootingProject(c.Context(), body.WithKey)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "troubleshooting project not found"})
			}
			return serverError(c, "read troubleshooting project for reorder", err)
		}
		firstOrder, secondOrder := first.SortOrder, second.SortOrder
		first, err = tq.UpdateTroubleshootingProjectSortOrder(c.Context(), store.UpdateTroubleshootingProjectSortOrderParams{
			Key: first.Key, SortOrder: secondOrder,
		})
		if err != nil {
			return serverError(c, "reorder troubleshooting project", err)
		}
		second, err = tq.UpdateTroubleshootingProjectSortOrder(c.Context(), store.UpdateTroubleshootingProjectSortOrderParams{
			Key: second.Key, SortOrder: firstOrder,
		})
		if err != nil {
			return serverError(c, "reorder troubleshooting project", err)
		}
		firstCount, err := registryProjectCount(c, tq, first.Key)
		if err != nil {
			return serverError(c, "count troubleshooting project guides", err)
		}
		secondCount, err := registryProjectCount(c, tq, second.Key)
		if err != nil {
			return serverError(c, "count troubleshooting project guides", err)
		}
		if err := tx.Commit(); err != nil {
			return serverError(c, "commit troubleshooting project reorder", err)
		}
		return c.JSON(fiber.Map{"items": []troubleshootingRegistryResponse{
			projectRegistryResponse(first, firstCount), projectRegistryResponse(second, secondCount),
		}})
	}
}

func registryCategoryCount(c fiber.Ctx, q *store.Queries, key string) (int64, error) {
	return q.CountTroubleshootingCategoryGuides(c.Context(), key)
}

func registryProjectCount(c fiber.Ctx, q *store.Queries, key string) (int64, error) {
	return q.CountTroubleshootingProjectGuides(c.Context(), key)
}

func listTroubleshootingCategories(q *store.Queries) fiber.Handler {
	return func(c fiber.Ctx) error {
		rows, err := q.ListTroubleshootingCategories(c.Context())
		if err != nil {
			return serverError(c, "list troubleshooting categories", err)
		}
		countRows, err := q.ListTroubleshootingCategoryGuideCounts(c.Context())
		if err != nil {
			return serverError(c, "count troubleshooting categories", err)
		}
		counts := make(map[string]int64, len(countRows))
		for _, row := range countRows {
			counts[row.Key] = row.GuideCount
		}
		sort.Slice(rows, func(i, j int) bool {
			if rows[i].SortOrder != rows[j].SortOrder {
				return rows[i].SortOrder < rows[j].SortOrder
			}
			return strings.ToLower(rows[i].Label) < strings.ToLower(rows[j].Label)
		})
		items := make([]troubleshootingRegistryResponse, 0, len(rows))
		for _, row := range rows {
			items = append(items, categoryRegistryResponse(row, counts[row.Key]))
		}
		return c.JSON(fiber.Map{"items": items, "total": len(items)})
	}
}

func listTroubleshootingProjects(q *store.Queries) fiber.Handler {
	return func(c fiber.Ctx) error {
		rows, err := q.ListTroubleshootingProjects(c.Context())
		if err != nil {
			return serverError(c, "list troubleshooting projects", err)
		}
		countRows, err := q.ListTroubleshootingProjectGuideCounts(c.Context())
		if err != nil {
			return serverError(c, "count troubleshooting projects", err)
		}
		counts := make(map[string]int64, len(countRows))
		for _, row := range countRows {
			counts[row.Key] = row.GuideCount
		}
		sort.Slice(rows, func(i, j int) bool {
			if rows[i].SortOrder != rows[j].SortOrder {
				return rows[i].SortOrder < rows[j].SortOrder
			}
			return strings.ToLower(rows[i].Label) < strings.ToLower(rows[j].Label)
		})
		items := make([]troubleshootingRegistryResponse, 0, len(rows))
		for _, row := range rows {
			items = append(items, projectRegistryResponse(row, counts[row.Key]))
		}
		return c.JSON(fiber.Map{"items": items, "total": len(items)})
	}
}

func categoryRegistryResponse(row store.TroubleshootingCategory, guideCount int64) troubleshootingRegistryResponse {
	return troubleshootingRegistryResponse{
		Key: row.Key, Label: row.Label,
		SortOrder: row.SortOrder, BuiltIn: row.BuiltIn, GuideCount: guideCount,
	}
}

func projectRegistryResponse(row store.TroubleshootingProject, guideCount int64) troubleshootingRegistryResponse {
	return troubleshootingRegistryResponse{
		Key: row.Key, Label: row.Label,
		SortOrder: row.SortOrder, BuiltIn: row.BuiltIn, GuideCount: guideCount,
	}
}

func deleteTroubleshootingCategory(q *store.Queries, d *sql.DB) fiber.Handler {
	return func(c fiber.Ctx) error {
		return deleteTroubleshootingRegistryItem(c, q, d, true)
	}
}

func deleteTroubleshootingProject(q *store.Queries) fiber.Handler {
	return func(c fiber.Ctx) error {
		key := c.Params("key")
		project, err := q.GetTroubleshootingProject(c.Context(), key)
		if errors.Is(err, sql.ErrNoRows) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "troubleshooting project not found"})
		}
		if err != nil {
			return serverError(c, "read troubleshooting project", err)
		}
		if project.BuiltIn {
			return validationError(c, map[string]string{"key": "built-in entries cannot be deleted"})
		}
		affected, err := q.DeleteTroubleshootingProject(c.Context(), key)
		if err != nil {
			return serverError(c, "delete troubleshooting project", err)
		}
		if affected != 1 {
			return validationError(c, map[string]string{"key": "cannot be deleted"})
		}
		return c.SendStatus(fiber.StatusNoContent)
	}
}

func deleteTroubleshootingRegistryItem(c fiber.Ctx, q *store.Queries, d *sql.DB, category bool) error {
	key := c.Params("key")
	replacement := strings.ToLower(strings.TrimSpace(c.Query("reassign_to")))
	if replacement == "" {
		return validationError(c, map[string]string{"reassign_to": "is required"})
	}
	if replacement == key {
		return validationError(c, map[string]string{"reassign_to": "must be different from the deleted key"})
	}

	tx, err := d.BeginTx(c.Context(), nil)
	if err != nil {
		return serverError(c, "begin troubleshooting registry deletion", err)
	}
	defer tx.Rollback()
	tq := q.WithTx(tx)
	if category {
		source, err := tq.GetTroubleshootingCategory(c.Context(), key)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "troubleshooting category not found"})
			}
			return serverError(c, "read troubleshooting category", err)
		}
		if source.BuiltIn {
			return validationError(c, map[string]string{"key": "built-in entries cannot be deleted"})
		}
		if _, err := tq.GetTroubleshootingCategory(c.Context(), replacement); err != nil {
			return troubleshootingReplacementError(c, tq, replacement, err, false)
		}
		if _, err := tq.ReassignTroubleshootingGuideCategories(c.Context(), store.ReassignTroubleshootingGuideCategoriesParams{
			NewKey: replacement, UpdatedAt: time.Now().UTC().Format(time.RFC3339), OldKey: key,
		}); err != nil {
			return serverError(c, "reassign troubleshooting guide categories", err)
		}
		if affected, err := tq.DeleteTroubleshootingCategory(c.Context(), key); err != nil {
			return serverError(c, "delete troubleshooting category", err)
		} else if affected != 1 {
			return validationError(c, map[string]string{"key": "cannot be deleted"})
		}
	}
	if err := tx.Commit(); err != nil {
		return serverError(c, "commit troubleshooting registry deletion", err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func troubleshootingReplacementError(c fiber.Ctx, q *store.Queries, replacement string, err error, checkingProject bool) error {
	if !errors.Is(err, sql.ErrNoRows) {
		return serverError(c, "read troubleshooting replacement", err)
	}
	var oppositeErr error
	if checkingProject {
		_, oppositeErr = q.GetTroubleshootingCategory(c.Context(), replacement)
	} else {
		_, oppositeErr = q.GetTroubleshootingProject(c.Context(), replacement)
	}
	message, classifyErr := classifyTroubleshootingReplacementError(err, oppositeErr)
	if classifyErr != nil {
		return serverError(c, "read troubleshooting replacement", classifyErr)
	}
	return validationError(c, map[string]string{"reassign_to": message})
}

func classifyTroubleshootingReplacementError(replacementErr, oppositeErr error) (string, error) {
	if replacementErr != nil && !errors.Is(replacementErr, sql.ErrNoRows) {
		return "", replacementErr
	}
	if oppositeErr == nil {
		return "must reference the same registry type", nil
	}
	if !errors.Is(oppositeErr, sql.ErrNoRows) {
		return "", oppositeErr
	}
	return "does not exist", nil
}
