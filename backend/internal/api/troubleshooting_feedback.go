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

type troubleshootingFeedbackCounts struct {
	HelpfulCount    int64 `json:"helpful_count"`
	NotHelpfulCount int64 `json:"not_helpful_count"`
}

func feedbackCounts(c fiber.Ctx, q *store.Queries, guideID int64) (troubleshootingFeedbackCounts, error) {
	row, err := q.CountTroubleshootingFeedback(c.Context(), guideID)
	return troubleshootingFeedbackCounts{HelpfulCount: row.HelpfulCount, NotHelpfulCount: row.NotHelpfulCount}, err
}

func postTroubleshootingFeedback(q *store.Queries) fiber.Handler {
	type body struct {
		Helpful *bool  `json:"helpful"`
		Note    string `json:"note"`
	}
	return func(c fiber.Ctx) error {
		id, err := strconv.ParseInt(c.Params("id"), 10, 64)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
		}
		if _, err := q.GetTroubleshootingGuide(c.Context(), id); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "troubleshooting guide not found"})
			}
			return serverError(c, "read troubleshooting guide for feedback", err)
		}
		var input body
		if err := c.Bind().Body(&input); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid JSON body"})
		}
		input.Note = strings.TrimSpace(input.Note)
		fields := map[string]string{}
		if input.Helpful == nil {
			fields["helpful"] = "is required"
		}
		if len([]rune(input.Note)) > 500 {
			fields["note"] = "must be at most 500 characters"
		}
		if len(fields) > 0 {
			return validationError(c, fields)
		}
		if _, err := q.InsertTroubleshootingFeedback(c.Context(), store.InsertTroubleshootingFeedbackParams{
			GuideID: id, Helpful: *input.Helpful, Note: input.Note, CreatedAt: time.Now().UTC().Format(time.RFC3339),
		}); err != nil {
			return serverError(c, "create troubleshooting feedback", err)
		}
		counts, err := feedbackCounts(c, q, id)
		if err != nil {
			return serverError(c, "count troubleshooting feedback", err)
		}
		return c.Status(fiber.StatusCreated).JSON(counts)
	}
}
