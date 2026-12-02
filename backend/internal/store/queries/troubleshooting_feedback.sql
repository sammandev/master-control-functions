-- name: InsertTroubleshootingFeedback :one
INSERT INTO troubleshooting_feedback (guide_id, helpful, note, created_at)
VALUES ($1, $2, $3, $4)
RETURNING id;

-- name: CountTroubleshootingFeedback :one
SELECT COUNT(*) FILTER (WHERE helpful)::bigint AS helpful_count,
       COUNT(*) FILTER (WHERE NOT helpful)::bigint AS not_helpful_count
FROM troubleshooting_feedback
WHERE guide_id = $1;
