-- Add the verified-fix field to troubleshooting guides. The template splits
-- suspected causes (root_cause, relabeled as hypothesis in the UI) from the
-- confirmed resolution captured here. Existing guides already carry confirmed
-- causes in root_cause, so backfill final_solution with that text.
ALTER TABLE troubleshooting_guides
    ADD COLUMN final_solution TEXT NOT NULL DEFAULT '';

UPDATE troubleshooting_guides
SET final_solution = root_cause
WHERE final_solution = '' AND root_cause <> '';

CREATE OR REPLACE VIEW mcp_v1_troubleshooting_guides AS
SELECT g.id, g.title, g.category, g.device_name, g.function_name,
       g.symptom, g.root_cause, g.created_at, g.updated_at,
       (SELECT COUNT(*) FROM troubleshooting_steps s WHERE s.guide_id = g.id) AS step_count,
       g.test_log_normal, g.test_log_debug, g.notes, g.description, g.final_solution
FROM troubleshooting_guides g;
