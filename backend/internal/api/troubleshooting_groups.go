package api

import (
	"database/sql"
	"encoding/json"
	"strings"

	"github.com/gofiber/fiber/v3"
	"webprogfndb/internal/store"
)

func troubleshootingProjects(c fiber.Ctx, q *store.Queries, id int64) ([]string, error) {
	keys, err := q.ListTroubleshootingGuideProjects(c.Context(), id)
	if keys == nil {
		keys = []string{}
	}
	return keys, err
}

func decodeTroubleshootingProjects(raw string) ([]string, error) {
	keys := []string{}
	err := json.Unmarshal([]byte(raw), &keys)
	if keys == nil {
		keys = []string{}
	}
	return keys, err
}

// Called only with the same transaction that writes guide metadata and steps.
func writeTroubleshootingProjects(c fiber.Ctx, q *store.Queries, id int64, keys []string) error {
	if err := q.DeleteTroubleshootingGuideProjects(c.Context(), id); err != nil {
		return err
	}
	for _, key := range keys {
		if err := q.InsertTroubleshootingGuideProject(c.Context(), store.InsertTroubleshootingGuideProjectParams{
			GuideID: id, ProjectKey: key,
		}); err != nil {
			return err
		}
	}
	return nil
}

type troubleshootingGroup struct {
	DeviceName   string   `json:"device_name"`
	FunctionName string   `json:"function_name"`
	Category     string   `json:"category"`
	ProjectKeys  []string `json:"project_keys"`
	GuideCount   int64    `json:"guide_count"`
}

func listTroubleshootingGroups(q *store.Queries, d *sql.DB) fiber.Handler {
	return func(c fiber.Ctx) error {
		search, category, device := troubleshootingFilters(c)
		lq := parseListQuery(c)
		// Count and page use one snapshot even if a concurrent writer changes a group.
		tx, err := d.BeginTx(c.Context(), &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
		if err != nil {
			return serverError(c, "begin troubleshooting groups", err)
		}
		defer tx.Rollback()
		tq := q.WithTx(tx)
		total, err := tq.CountTroubleshootingGroups(c.Context(), store.CountTroubleshootingGroupsParams{
			Search: search, Category: category, DeviceName: device,
		})
		if err != nil {
			return serverError(c, "count troubleshooting groups", err)
		}
		rows, err := tq.ListTroubleshootingGroups(c.Context(), store.ListTroubleshootingGroupsParams{
			Search: search, Category: category, DeviceName: device, Limit: lq.pageSize, Offset: lq.offset(),
		})
		if err != nil {
			return serverError(c, "list troubleshooting groups", err)
		}
		items := make([]troubleshootingGroup, 0, len(rows))
		for _, row := range rows {
			keys, err := decodeTroubleshootingProjects(row.ProjectKeysJson)
			if err != nil {
				return serverError(c, "decode troubleshooting group projects", err)
			}
			items = append(items, troubleshootingGroup{row.DeviceName, row.FunctionName, row.Category, keys, row.GuideCount})
		}
		if err := tx.Commit(); err != nil {
			return serverError(c, "finish troubleshooting groups", err)
		}
		return c.JSON(fiber.Map{"items": items, "total": total, "page": lq.page, "page_size": lq.pageSize})
	}
}

func listTroubleshootingGroupGuides(q *store.Queries) fiber.Handler {
	return func(c fiber.Ctx) error {
		fields := map[string]string{}
		for _, key := range []string{"device", "function_name", "category"} {
			if !c.RequestCtx().QueryArgs().Has(key) {
				fields[key] = "is required (use an empty value for Global or an unassigned function)"
			}
		}
		if len(fields) > 0 {
			return validationError(c, fields)
		}
		device := c.Query("device")
		if device == "_global" {
			device = ""
		} else {
			device = normalizeDeviceName(device)
		}
		rows, err := q.ListTroubleshootingGroupGuides(c.Context(), store.ListTroubleshootingGroupGuidesParams{
			DeviceName: device, FunctionName: strings.TrimSpace(c.Query("function_name")), Category: strings.ToLower(strings.TrimSpace(c.Query("category"))),
		})
		if err != nil {
			return serverError(c, "list troubleshooting group guides", err)
		}
		items := make([]troubleshootingListItem, 0, len(rows))
		for _, row := range rows {
			keys, err := decodeTroubleshootingProjects(row.ProjectKeysJson)
			if err != nil {
				return serverError(c, "read troubleshooting group guide projects", err)
			}
			tags, err := decodeTroubleshootingScope(row.ScopeTags)
			if err != nil {
				return serverError(c, "decode guide scope", err)
			}
			items = append(items, troubleshootingListItem{
				ID: row.ID, Title: row.Title, Description: row.Description, Category: row.Category, DeviceName: row.DeviceName, FunctionName: row.FunctionName,
				ScopeTags:   tags,
				ProjectKeys: keys, Symptom: row.Symptom, RootCause: row.RootCause, FinalSolution: row.FinalSolution, StepCount: row.StepCount, RelatedCount: row.RelatedCount,
				TestLogNormal: row.TestLogNormal, TestLogDebug: row.TestLogDebug, Notes: row.Notes,
				CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
			})
		}
		return c.JSON(fiber.Map{"items": items})
	}
}
