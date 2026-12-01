ALTER TABLE troubleshooting_categories
    DROP COLUMN description;

ALTER TABLE troubleshooting_projects
    DROP COLUMN description;

ALTER TABLE troubleshooting_guides
    ADD COLUMN test_log_indication TEXT NOT NULL DEFAULT '',
    ADD COLUMN notes TEXT NOT NULL DEFAULT '';

CREATE OR REPLACE VIEW mcp_v1_troubleshooting_guides AS
SELECT g.id, g.title, g.category, g.device_name, g.function_name,
       g.symptom, g.root_cause, g.created_at, g.updated_at,
       (SELECT COUNT(*) FROM troubleshooting_steps s WHERE s.guide_id = g.id) AS step_count,
       g.test_log_indication, g.notes
FROM troubleshooting_guides g;
