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

// combinedDeviceFunction renders the INI natural-key style reference
// "device|function" where DLL-sourced devices carry the DLL prefix
// (e.g. DLLWIFI_TEST|TX_MULTI_VERIFICATION) and built-in devices stay bare
// (e.g. SSH|SENDSTR_AND_WAITSTR), degrading to whichever side is present
// when the other is blank.
func combinedDeviceFunction(source, device, function string) string {
	devicePart := device
	if strings.EqualFold(source, "DLL") {
		devicePart = "DLL" + device
	}
	switch {
	case devicePart != "" && function != "":
		return devicePart + "|" + function
	case devicePart != "":
		return devicePart
	default:
		return function
	}
}

func troubleshootingGuideMarkdown(guide troubleshootingGuideResponse, alternatives []troubleshootingListItem) string {
	var out strings.Builder
	out.WriteString("# " + guide.Title + "\n\n")
	if guide.Description != "" {
		out.WriteString(guide.Description + "\n\n")
	}
	var metadata strings.Builder
	metadata.WriteString(markdownMetadata("Category", guide.Category))
	metadata.WriteString(markdownMetadata("Device/Function", combinedDeviceFunction(guide.FunctionSource, guide.DeviceName, guide.FunctionName)))
	if len(guide.ProjectKeys) > 0 {
		metadata.WriteString(markdownMetadata("Stations", strings.Join(guide.ProjectKeys, ", ")))
	}
	if tags := guide.ScopeTags; tags != nil {
		devices := append([]string(nil), tags.DeviceNames...)
		for i, name := range devices {
			if name == "" {
				devices[i] = "Global"
			}
		}
		metadata.WriteString(markdownMetadata("Device / Interface Scope", strings.Join(devices, ", ")))
		metadata.WriteString(markdownMetadata("Related Function Names", strings.Join(tags.FunctionNames, ", ")))
		metadata.WriteString(markdownMetadata("Testing Stages / Categories", strings.Join(tags.CategoryKeys, ", ")))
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
	out.WriteString("## Possible Causes / Hypothesis\n\n" + rootCause + "\n\n")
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
