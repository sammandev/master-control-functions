-- Add a concise operator-facing summary to troubleshooting guides.
ALTER TABLE troubleshooting_guides
    ADD COLUMN description TEXT NOT NULL DEFAULT '';

-- PostgreSQL allows CREATE OR REPLACE VIEW to append columns. Preserve the
-- existing column order and expose description after the established fields.
CREATE OR REPLACE VIEW mcp_v1_troubleshooting_guides AS
SELECT g.id, g.title, g.category, g.device_name, g.function_name,
       g.symptom, g.root_cause, g.created_at, g.updated_at,
       (SELECT COUNT(*) FROM troubleshooting_steps s WHERE s.guide_id = g.id) AS step_count,
       g.test_log_normal, g.test_log_debug, g.notes, g.description
FROM troubleshooting_guides g;
