package api

import (
	"database/sql"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"webprogfndb/internal/store"
)

// Troubleshooting Playbook & AI Knowledge Base CRUD.
// Multiple guides can share the same error_code, function_name, or device_name
// because a problem or error code can manifest in several ways with different
// root causes and step-by-step solutions.

type troubleshootingStepBody struct {
	Title         string `json:"title"`
	Instruction   string `json:"instruction"`
	ScriptSnippet string `json:"script_snippet"`
	Verification  string `json:"verification"`
}

func normalizeTroubleshootingProjects(keys []string) []string {
	unique := make(map[string]bool, len(keys))
	for _, key := range keys {
		unique[strings.TrimSpace(key)] = true
	}
	result := make([]string, 0, len(unique))
	for key := range unique {
		result = append(result, key)
	}
	sort.Strings(result)
	return result
}

type troubleshootingBody struct {
	Title         string                    `json:"title"`
	Description   *string                   `json:"description"`
	Category      string                    `json:"category"`
	ProjectKeys   []string                  `json:"project_keys"`
	DeviceName    string                    `json:"device_name"`
	FunctionName  string                    `json:"function_name"`
	ScopeTags     *troubleshootingScopeTags `json:"scope_tags,omitempty"`
	Symptom       string                    `json:"symptom"`
	RootCause     string                    `json:"root_cause"`
	FinalSolution string                    `json:"final_solution"`
	TestLogNormal string                    `json:"test_log_normal"`
	TestLogDebug  string                    `json:"test_log_debug"`
	Notes         string                    `json:"notes"`
	Steps         []troubleshootingStepBody `json:"steps"`
}

func troubleshootingDescription(value string) *string {
	return &value
}

func troubleshootingDescriptionValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func (b *troubleshootingBody) validate() map[string]string {
	return b.validateWithTextNormalization(true)
}

func (b *troubleshootingBody) validateWithTextNormalization(trimText bool) map[string]string {
	fields := map[string]string{}
	b.Title = strings.TrimSpace(b.Title)
	if b.Description != nil {
		description := strings.TrimSpace(*b.Description)
		b.Description = &description
	}
	b.Category = strings.ToLower(strings.TrimSpace(b.Category))
	b.ProjectKeys = normalizeTroubleshootingProjects(b.ProjectKeys)
	b.DeviceName = normalizeDeviceName(b.DeviceName)
	b.FunctionName = strings.TrimSpace(b.FunctionName)
	b.validateScopeTags(fields)
	if trimText {
		b.Symptom = strings.TrimSpace(b.Symptom)
		b.RootCause = strings.TrimSpace(b.RootCause)
		b.FinalSolution = strings.TrimSpace(b.FinalSolution)
	}

	if b.Title == "" {
		fields["title"] = "is required"
	}
	if b.Category == "" {
		fields["category"] = "is required"
	}
	for _, key := range b.ProjectKeys {
		if key == "" || len(key) > maxTroubleshootingRegistryKeyBytes {
			fields["project_keys"] = "must contain non-empty stable project keys (max 64 bytes)"
		}
	}
	if b.ScopeTags == nil {
		if problem := validateDeviceName(b.DeviceName); problem != "" {
			fields["device_name"] = problem
		}
	}
	if strings.TrimSpace(b.Symptom) == "" {
		fields["symptom"] = "is required"
	}
	if len(b.Steps) == 0 {
		fields["steps"] = "at least one resolution step is required"
	}
	for i := range b.Steps {
		s := &b.Steps[i]
		s.Title = strings.TrimSpace(s.Title)
		if trimText {
			s.Instruction = strings.TrimSpace(s.Instruction)
			s.Verification = strings.TrimSpace(s.Verification)
		}
		if s.Title == "" {
			fields["steps."+strconv.Itoa(i)+".title"] = "step " + strconv.Itoa(i+1) + ": title is required"
		}
		if strings.TrimSpace(s.Instruction) == "" {
			fields["steps."+strconv.Itoa(i)+".instruction"] = "step " + strconv.Itoa(i+1) + ": instruction is required"
		}
		if problem := validateTroubleshootingScriptSnippet(s.ScriptSnippet); problem != "" {
			fields["steps."+strconv.Itoa(i)+".script_snippet"] = problem
		}
	}
	return fields
}

// validateTroubleshootingScriptSnippet applies the legacy INI-shape guard
// while leaving script lines and free-form operational snippets intact. Once
// a bracketed INI section starts, it must contain at least one key=value row;
// rows inside the section must use key=value. This keeps seeded legacy script
// references editable while rejecting incomplete snippets such as "[SSH]".
func validateTroubleshootingScriptSnippet(snippet string) string {
	trimmed := strings.TrimSpace(snippet)
	if trimmed == "" {
		return ""
	}
	lines := strings.Split(strings.ReplaceAll(trimmed, "\r\n", "\n"), "\n")
	inSection := false
	sectionLine := 0
	sectionHasEntry := false
	for i, raw := range lines {
		lineNumber := i + 1
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "//") || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			bracketedShellCommand := len(line) > 1 && (line[1] == ' ' || line[1] == '\t')
			if bracketedShellCommand && !inSection {
				continue
			}
			if !bracketedShellCommand && (!strings.HasSuffix(line, "]") || len(line) < 3 || strings.Count(line, "[") != 1 || strings.Count(line, "]") != 1) {
				return "line " + strconv.Itoa(lineNumber) + ": INI section headers must use [name]"
			}
			if inSection && !sectionHasEntry {
				return "line " + strconv.Itoa(sectionLine) + ": INI section must contain at least one key=value entry"
			}
			inSection = true
			sectionLine = lineNumber
			sectionHasEntry = false
			continue
		}
		if !inSection {
			continue
		}
		key, _, found := strings.Cut(line, "=")
		if !found || strings.TrimSpace(key) == "" {
			return "line " + strconv.Itoa(lineNumber) + ": INI entries must use key=value"
		}
		sectionHasEntry = true
	}
	if inSection && !sectionHasEntry {
		return "line " + strconv.Itoa(sectionLine) + ": INI section must contain at least one key=value entry"
	}
	return ""
}

func validateTroubleshootingRegistryKeys(c fiber.Ctx, q *store.Queries, categories []string, projects []string) (map[string]string, error) {
	fields := map[string]string{}
	for _, category := range categories {
		if _, err := q.GetTroubleshootingCategory(c.Context(), category); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				fields["category"] = "unknown category: " + category
			} else {
				return nil, err
			}
		}
	}
	for _, key := range projects {
		if _, err := q.GetTroubleshootingProject(c.Context(), key); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				fields["project_keys"] = "unknown project key: " + key
			} else {
				return nil, err
			}
		}
	}
	return fields, nil
}

func registryFieldError(c fiber.Ctx, fields map[string]string) error {
	return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
		"error":  "validation failed",
		"fields": fields,
	})
}

type troubleshootingStepResponse struct {
	ID            int64  `json:"id"`
	Position      int64  `json:"position"`
	Title         string `json:"title"`
	Instruction   string `json:"instruction"`
	ScriptSnippet string `json:"script_snippet"`
	Verification  string `json:"verification"`
}

type troubleshootingGuideResponse struct {
	ID           int64    `json:"id"`
	Title        string   `json:"title"`
	Description  string   `json:"description"`
	Category     string   `json:"category"`
	ProjectKeys  []string `json:"project_keys"`
	DeviceName   string   `json:"device_name"`
	FunctionName string   `json:"function_name"`
	// FunctionSource is resolved from the catalog by (device, function
	// name); "" when the referenced function is unknown to the catalog.
	FunctionSource string                        `json:"function_source"`
	ScopeTags      *troubleshootingScopeTags     `json:"scope_tags,omitempty"`
	Symptom        string                        `json:"symptom"`
	RootCause      string                        `json:"root_cause"`
	FinalSolution  string                        `json:"final_solution"`
	TestLogNormal  string                        `json:"test_log_normal"`
	TestLogDebug   string                        `json:"test_log_debug"`
	Notes          string                        `json:"notes"`
	Steps          []troubleshootingStepResponse `json:"steps"`
	CreatedAt      string                        `json:"created_at"`
	UpdatedAt      string                        `json:"updated_at"`
	Feedback       troubleshootingFeedbackCounts `json:"feedback"`
}

type troubleshootingListItem struct {
	ID            int64                     `json:"id"`
	Title         string                    `json:"title"`
	Description   string                    `json:"description"`
	Category      string                    `json:"category"`
	ProjectKeys   []string                  `json:"project_keys"`
	DeviceName    string                    `json:"device_name"`
	FunctionName  string                    `json:"function_name"`
	ScopeTags     *troubleshootingScopeTags `json:"scope_tags,omitempty"`
	Symptom       string                    `json:"symptom"`
	RootCause     string                    `json:"root_cause"`
	FinalSolution string                    `json:"final_solution"`
	TestLogNormal string                    `json:"test_log_normal"`
	TestLogDebug  string                    `json:"test_log_debug"`
	Notes         string                    `json:"notes"`
	StepCount     int64                     `json:"step_count"`
	RelatedCount  int64                     `json:"related_count"`
	CreatedAt     string                    `json:"created_at"`
	UpdatedAt     string                    `json:"updated_at"`
}

func registerTroubleshootingRoutes(app *fiber.App, q *store.Queries, d *sql.DB) {
	app.Get("/api/troubleshooting", listTroubleshootingGuides(q))
	app.Post("/api/troubleshooting", createTroubleshootingGuide(q, d))
	app.Get("/api/troubleshooting/devices", listTroubleshootingDevices(q))
	app.Get("/api/troubleshooting/groups", listTroubleshootingGroups(q, d))
	app.Get("/api/troubleshooting/groups/guides", listTroubleshootingGroupGuides(q))
	app.Get("/api/troubleshooting/:id/related", listRelatedTroubleshootingGuides(q))
	app.Get("/api/troubleshooting/:id/markdown", getTroubleshootingGuideMarkdown(q))
	app.Post("/api/troubleshooting/:id/feedback", postTroubleshootingFeedback(q))
	app.Get("/api/troubleshooting/:id", getTroubleshootingGuide(q))
	app.Put("/api/troubleshooting/:id", updateTroubleshootingGuide(q, d))
	app.Delete("/api/troubleshooting/:id", deleteTroubleshootingGuide(q))
}

func troubleshootingDetail(c fiber.Ctx, q *store.Queries, id int64) (troubleshootingGuideResponse, error) {
	g, err := q.GetTroubleshootingGuide(c.Context(), id)
	if err != nil {
		return troubleshootingGuideResponse{}, err
	}
	projects, err := troubleshootingProjects(c, q, id)
	if err != nil {
		return troubleshootingGuideResponse{}, err
	}
	rows, err := q.ListTroubleshootingSteps(c.Context(), id)
	if err != nil {
		return troubleshootingGuideResponse{}, err
	}
	feedback, err := feedbackCounts(c, q, id)
	if err != nil {
		return troubleshootingGuideResponse{}, err
	}
	steps := make([]troubleshootingStepResponse, 0, len(rows))
	for _, r := range rows {
		steps = append(steps, troubleshootingStepResponse{
			ID:            r.ID,
			Position:      r.Position,
			Title:         r.Title,
			Instruction:   r.Instruction,
			ScriptSnippet: r.ScriptSnippet,
			Verification:  r.Verification,
		})
	}
	functionSource := ""
	if g.FunctionName != "" {
		functionSource, err = q.GetFunctionSourceByInterfaceAndName(c.Context(), g.DeviceName, g.FunctionName)
		if err != nil {
			return troubleshootingGuideResponse{}, err
		}
	}
	tags, err := decodeTroubleshootingScope(g.ScopeTags)
	if err != nil {
		return troubleshootingGuideResponse{}, err
	}
	return troubleshootingGuideResponse{
		ID:             g.ID,
		Title:          g.Title,
		Description:    g.Description,
		Category:       g.Category,
		ProjectKeys:    projects,
		DeviceName:     g.DeviceName,
		FunctionName:   g.FunctionName,
		FunctionSource: functionSource,
		ScopeTags:      tags,
		Symptom:        g.Symptom,
		RootCause:      g.RootCause,
		FinalSolution:  g.FinalSolution,
		TestLogNormal:  g.TestLogNormal,
		TestLogDebug:   g.TestLogDebug,
		Notes:          g.Notes,
		Steps:          steps,
		CreatedAt:      g.CreatedAt,
		UpdatedAt:      g.UpdatedAt,
		Feedback:       feedback,
	}, nil
}

func writeTroubleshootingSteps(c fiber.Ctx, q *store.Queries, guideID int64, steps []troubleshootingStepBody) error {
	if err := q.DeleteTroubleshootingSteps(c.Context(), guideID); err != nil {
		return err
	}
	for i, s := range steps {
		_, err := q.InsertTroubleshootingStep(c.Context(), store.InsertTroubleshootingStepParams{
			GuideID:       guideID,
			Position:      int64(i + 1),
			Title:         s.Title,
			Instruction:   s.Instruction,
			ScriptSnippet: s.ScriptSnippet,
			Verification:  s.Verification,
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func troubleshootingFilters(c fiber.Ctx) (search, category, deviceName sql.NullString) {
	if s := strings.TrimSpace(c.Query("search")); s != "" {
		if p := likePattern(s); p != "" {
			search = sql.NullString{String: p, Valid: true}
		}
	}
	if cat := strings.ToLower(strings.TrimSpace(c.Query("category"))); cat != "" && cat != "_all" {
		category = sql.NullString{String: cat, Valid: true}
	}
	if c.RequestCtx().QueryArgs().Has("device") {
		dev := strings.TrimSpace(string(c.RequestCtx().QueryArgs().Peek("device")))
		if dev != "_all" {
			if dev == "_global" {
				dev = ""
			} else {
				dev = normalizeDeviceName(dev)
			}
			deviceName = sql.NullString{String: dev, Valid: true}
		}
	}
	return
}

// listTroubleshootingDevices returns every Device name guides are scoped to,
// including names imported without a Device catalog entry.
func listTroubleshootingDevices(q *store.Queries) fiber.Handler {
	return func(c fiber.Ctx) error {
		names, err := q.ListTroubleshootingDeviceNames(c.Context())
		if err != nil {
			return serverError(c, "list troubleshooting devices", err)
		}
		if names == nil {
			names = []string{}
		}
		return c.JSON(fiber.Map{"items": names})
	}
}

func listTroubleshootingGuides(q *store.Queries) fiber.Handler {
	return func(c fiber.Ctx) error {
		search, category, deviceName := troubleshootingFilters(c)
		lq := parseListQuery(c)
		total, err := q.CountTroubleshootingGuides(c.Context(), store.CountTroubleshootingGuidesParams{
			Search:     search,
			Category:   category,
			DeviceName: deviceName,
		})
		if err != nil {
			return serverError(c, "count troubleshooting guides", err)
		}
		rows, err := q.ListTroubleshootingGuides(c.Context(), store.ListTroubleshootingGuidesParams{
			Search:     search,
			Category:   category,
			DeviceName: deviceName,
			Limit:      lq.pageSize,
			Offset:     lq.offset(),
		})
		if err != nil {
			return serverError(c, "list troubleshooting guides", err)
		}
		items := make([]troubleshootingListItem, 0, len(rows))
		for _, r := range rows {
			projects, err := decodeTroubleshootingProjects(r.ProjectKeysJson)
			if err != nil {
				return serverError(c, "decode troubleshooting projects", err)
			}
			tags, err := decodeTroubleshootingScope(r.ScopeTags)
			if err != nil {
				return serverError(c, "decode guide scope", err)
			}
			items = append(items, troubleshootingListItem{
				ID:            r.ID,
				ScopeTags:     tags,
				Title:         r.Title,
				Description:   r.Description,
				Category:      r.Category,
				ProjectKeys:   projects,
				DeviceName:    r.DeviceName,
				FunctionName:  r.FunctionName,
				Symptom:       r.Symptom,
				RootCause:     r.RootCause,
				FinalSolution: r.FinalSolution,
				TestLogNormal: r.TestLogNormal,
				TestLogDebug:  r.TestLogDebug,
				Notes:         r.Notes,
				StepCount:     r.StepCount,
				RelatedCount:  r.RelatedCount,
				CreatedAt:     r.CreatedAt,
				UpdatedAt:     r.UpdatedAt,
			})
		}
		return c.JSON(fiber.Map{
			"items":     items,
			"total":     total,
			"page":      lq.page,
			"page_size": lq.pageSize,
		})
	}
}

func createTroubleshootingGuide(q *store.Queries, d *sql.DB) fiber.Handler {
	return func(c fiber.Ctx) error {
		var b troubleshootingBody
		if err := c.Bind().Body(&b); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid JSON body"})
		}
		if fields := b.validate(); len(fields) > 0 {
			return validationError(c, fields)
		}
		fields, err := validateTroubleshootingRegistryKeys(c, q, b.categoryKeys(), b.ProjectKeys)
		if err != nil {
			return serverError(c, "validate troubleshooting registry keys", err)
		}
		if len(fields) > 0 {
			return registryFieldError(c, fields)
		}
		now := time.Now().UTC().Format(time.RFC3339)
		tags, err := b.scopeJSON(nil)
		if err != nil {
			return serverError(c, "encode guide scope", err)
		}

		var id int64
		err = func() error {
			tx, err := d.BeginTx(c.Context(), nil)
			if err != nil {
				return err
			}
			defer tx.Rollback()
			tq := q.WithTx(tx)
			g, err := tq.InsertTroubleshootingGuide(c.Context(), store.InsertTroubleshootingGuideParams{
				Title:         b.Title,
				Description:   troubleshootingDescriptionValue(b.Description),
				Category:      b.Category,
				DeviceName:    b.DeviceName,
				FunctionName:  b.FunctionName,
				ScopeTags:     tags,
				Symptom:       b.Symptom,
				RootCause:     b.RootCause,
				FinalSolution: b.FinalSolution,
				TestLogNormal: b.TestLogNormal,
				TestLogDebug:  b.TestLogDebug,
				Notes:         b.Notes,
				CreatedAt:     now,
				UpdatedAt:     now,
			})
			if err != nil {
				return err
			}
			id = g.ID
			if err := writeTroubleshootingProjects(c, tq, id, b.ProjectKeys); err != nil {
				return err
			}
			if err := writeTroubleshootingSteps(c, tq, id, b.Steps); err != nil {
				return err
			}
			return tx.Commit()
		}()
		if err != nil {
			return serverError(c, "create troubleshooting guide", err)
		}
		out, err := troubleshootingDetail(c, q, id)
		if err != nil {
			return serverError(c, "read created troubleshooting guide", err)
		}
		return c.Status(fiber.StatusCreated).JSON(out)
	}
}

func listRelatedTroubleshootingGuides(q *store.Queries) fiber.Handler {
	return func(c fiber.Ctx) error {
		id, err := strconv.ParseInt(c.Params("id"), 10, 64)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
		}
		if _, err := q.GetTroubleshootingGuide(c.Context(), id); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "troubleshooting guide not found"})
			}
			return serverError(c, "read troubleshooting guide for related guides", err)
		}
		rows, err := q.GetTroubleshootingRelatedGuides(c.Context(), id)
		if err != nil {
			return serverError(c, "list related troubleshooting guides", err)
		}
		items := make([]troubleshootingListItem, 0, len(rows))
		for _, row := range rows {
			projects, err := decodeTroubleshootingProjects(row.ProjectKeysJson)
			if err != nil {
				return serverError(c, "decode related troubleshooting projects", err)
			}
			tags, err := decodeTroubleshootingScope(row.ScopeTags)
			if err != nil {
				return serverError(c, "decode guide scope", err)
			}
			items = append(items, troubleshootingListItem{
				ID: row.ID, Title: row.Title, Description: row.Description, Category: row.Category, ProjectKeys: projects,
				ScopeTags:  tags,
				DeviceName: row.DeviceName, FunctionName: row.FunctionName,
				Symptom: row.Symptom, RootCause: row.RootCause, FinalSolution: row.FinalSolution, StepCount: row.StepCount, RelatedCount: row.RelatedCount,
				TestLogNormal: row.TestLogNormal, TestLogDebug: row.TestLogDebug, Notes: row.Notes,
				CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
			})
		}
		return c.JSON(fiber.Map{"items": items, "total": len(items)})
	}
}

func getTroubleshootingGuide(q *store.Queries) fiber.Handler {
	return func(c fiber.Ctx) error {
		id, err := strconv.ParseInt(c.Params("id"), 10, 64)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
		}
		out, err := troubleshootingDetail(c, q, id)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "troubleshooting guide not found"})
			}
			return serverError(c, "read troubleshooting guide", err)
		}
		return c.JSON(out)
	}
}

func updateTroubleshootingGuide(q *store.Queries, d *sql.DB) fiber.Handler {
	return func(c fiber.Ctx) error {
		id, err := strconv.ParseInt(c.Params("id"), 10, 64)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
		}
		var b troubleshootingBody
		if err := c.Bind().Body(&b); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid JSON body"})
		}
		if fields := b.validate(); len(fields) > 0 {
			return validationError(c, fields)
		}
		fields, err := validateTroubleshootingRegistryKeys(c, q, b.categoryKeys(), b.ProjectKeys)
		if err != nil {
			return serverError(c, "validate troubleshooting registry keys", err)
		}
		if len(fields) > 0 {
			return registryFieldError(c, fields)
		}
		existing, err := q.GetTroubleshootingGuide(c.Context(), id)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "troubleshooting guide not found"})
			}
			return serverError(c, "read troubleshooting guide", err)
		}
		description := existing.Description
		if b.Description != nil {
			description = *b.Description
		}
		tags, err := b.scopeJSON(&existing)
		if err != nil {
			return serverError(c, "encode guide scope", err)
		}
		now := time.Now().UTC().Format(time.RFC3339)

		err = func() error {
			tx, err := d.BeginTx(c.Context(), nil)
			if err != nil {
				return err
			}
			defer tx.Rollback()
			tq := q.WithTx(tx)
			if err := tq.UpdateTroubleshootingGuideMeta(c.Context(), store.UpdateTroubleshootingGuideMetaParams{
				Title:         b.Title,
				Description:   description,
				Category:      b.Category,
				DeviceName:    b.DeviceName,
				FunctionName:  b.FunctionName,
				ScopeTags:     tags,
				Symptom:       b.Symptom,
				RootCause:     b.RootCause,
				FinalSolution: b.FinalSolution,
				TestLogNormal: b.TestLogNormal,
				TestLogDebug:  b.TestLogDebug,
				Notes:         b.Notes,
				UpdatedAt:     now,
				ID:            id,
			}); err != nil {
				return err
			}
			if err := writeTroubleshootingProjects(c, tq, id, b.ProjectKeys); err != nil {
				return err
			}
			if err := writeTroubleshootingSteps(c, tq, id, b.Steps); err != nil {
				return err
			}
			return tx.Commit()
		}()
		if err != nil {
			return serverError(c, "update troubleshooting guide", err)
		}
		out, err := troubleshootingDetail(c, q, id)
		if err != nil {
			return serverError(c, "read updated troubleshooting guide", err)
		}
		return c.JSON(out)
	}
}

func deleteTroubleshootingGuide(q *store.Queries) fiber.Handler {
	return func(c fiber.Ctx) error {
		id, err := strconv.ParseInt(c.Params("id"), 10, 64)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
		}
		affected, err := q.DeleteTroubleshootingGuide(c.Context(), id)
		if err != nil {
			return serverError(c, "delete troubleshooting guide", err)
		}
		if affected == 0 {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "troubleshooting guide not found"})
		}
		return c.SendStatus(fiber.StatusNoContent)
	}
}
