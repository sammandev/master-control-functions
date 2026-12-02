package api

import (
	"database/sql"
	"errors"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v3"

	"webprogfndb/internal/store"
)

func markdownFence(text string) string {
	longest := 0
	current := 0
	for _, r := range text {
		if r == '`' {
			current++
			if current > longest {
				longest = current
			}
		} else {
			current = 0
		}
	}
	if longest < 3 {
		return "```"
	}
	return strings.Repeat("`", longest+1)
}

func markdownCodeBlock(language, text string) string {
	fence := markdownFence(text)
	return fence + language + "\n" + text + "\n" + fence + "\n\n"
}

func markdownMetadata(label, value string) string {
	if strings.TrimSpace(value) == "" {
		return ""
	}
	return "- **" + label + ":** " + value + "\n"
}

func troubleshootingGuideMarkdown(guide troubleshootingGuideResponse, alternatives []troubleshootingListItem) string {
	var out strings.Builder
	out.WriteString("# " + guide.Title + "\n\n")
	if guide.Description != "" {
		out.WriteString(guide.Description + "\n\n")
	}
	var metadata strings.Builder
	metadata.WriteString(markdownMetadata("Category", guide.Category))
	metadata.WriteString(markdownMetadata("Device", guide.DeviceName))
	metadata.WriteString(markdownMetadata("Function", guide.FunctionName))
	if len(guide.ProjectKeys) > 0 {
		metadata.WriteString(markdownMetadata("Projects", strings.Join(guide.ProjectKeys, ", ")))
	}
	metadata.WriteString(markdownMetadata("Updated", guide.UpdatedAt))
	if metadata.Len() > 0 {
		out.WriteString(metadata.String() + "\n")
	}
	out.WriteString("## Observed Symptom\n\n" + guide.Symptom + "\n\n")
	rootCause := guide.RootCause
	if strings.TrimSpace(rootCause) == "" {
		rootCause = "No root cause recorded yet."
	}
	out.WriteString("## Root Cause\n\n" + rootCause + "\n\n")
	if guide.TestLogNormal != "" || guide.TestLogDebug != "" {
		out.WriteString("## Test Log Indication\n\n")
		if guide.TestLogNormal != "" {
			out.WriteString("### Normal Log\n\n" + markdownCodeBlock("text", guide.TestLogNormal))
		}
		if guide.TestLogDebug != "" {
			out.WriteString("### Debug Log\n\n" + markdownCodeBlock("text", guide.TestLogDebug))
		}
	}
	if guide.Notes != "" {
		out.WriteString("## Notes\n\n" + guide.Notes + "\n\n")
	}
	out.WriteString("## Step-by-Step Resolution\n\n")
	for _, step := range guide.Steps {
		out.WriteString("### Step " + strconv.FormatInt(step.Position, 10) + ": " + step.Title + "\n\n")
		out.WriteString(step.Instruction + "\n\n")
		if step.ScriptSnippet != "" {
			out.WriteString(markdownCodeBlock("text", step.ScriptSnippet))
		}
		if step.Verification != "" {
			out.WriteString("**Expected verification:**\n\n" + step.Verification + "\n\n")
		}
	}
	if len(alternatives) > 0 {
		out.WriteString("## Alternative Solutions\n\n")
		for _, alternative := range alternatives {
			out.WriteString("- " + alternative.Title + "\n")
		}
	}
	return strings.TrimRight(out.String(), "\n") + "\n"
}

func getTroubleshootingGuideMarkdown(q *store.Queries) fiber.Handler {
	return func(c fiber.Ctx) error {
		id, err := strconv.ParseInt(c.Params("id"), 10, 64)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
		}
		guide, err := troubleshootingDetail(c, q, id)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "troubleshooting guide not found"})
			}
			return serverError(c, "read troubleshooting guide for markdown", err)
		}
		rows, err := q.GetTroubleshootingRelatedGuides(c.Context(), id)
		if err != nil {
			return serverError(c, "list related troubleshooting guides for markdown", err)
		}
		alternatives := make([]troubleshootingListItem, 0, len(rows))
		for _, row := range rows {
			alternatives = append(alternatives, troubleshootingListItem{ID: row.ID, Title: row.Title})
		}
		c.Set(fiber.HeaderContentType, "text/markdown; charset=utf-8")
		return c.SendString(troubleshootingGuideMarkdown(guide, alternatives))
	}
}
