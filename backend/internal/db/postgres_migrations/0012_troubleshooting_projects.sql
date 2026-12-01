-- Structured urgency/error identifiers are retired; authored text and steps are untouched.
-- A view cannot drop columns with CREATE OR REPLACE. Preserve explicit reader
-- grants across the required rebuild, including grants to PUBLIC.
ALTER VIEW mcp_v1_troubleshooting_guides RENAME TO mcp_v1_troubleshooting_guides_previous;
CREATE VIEW mcp_v1_troubleshooting_guides AS
SELECT g.id, g.title, g.category, g.device_name, g.function_name,
       g.symptom, g.root_cause, g.created_at, g.updated_at,
       (SELECT COUNT(*) FROM troubleshooting_steps s WHERE s.guide_id = g.id) AS step_count
FROM troubleshooting_guides g;
-- Copy explicit grants from the old contract before removing it.
DO $$
DECLARE grant_row RECORD;
BEGIN
    FOR grant_row IN
        SELECT grantee, privilege_type, is_grantable
        FROM information_schema.table_privileges
        WHERE table_schema = current_schema()
          AND table_name = 'mcp_v1_troubleshooting_guides_previous'
          AND grantee <> current_user
    LOOP
        EXECUTE format('GRANT %s ON mcp_v1_troubleshooting_guides TO %s%s',
            grant_row.privilege_type,
            CASE WHEN grant_row.grantee = 'PUBLIC' THEN 'PUBLIC' ELSE quote_ident(grant_row.grantee) END,
            CASE WHEN grant_row.is_grantable = 'YES' THEN ' WITH GRANT OPTION' ELSE '' END);
    END LOOP;
END $$;
DROP VIEW mcp_v1_troubleshooting_guides_previous;
DROP INDEX idx_troubleshooting_guides_error_code;
ALTER TABLE troubleshooting_guides
    DROP CONSTRAINT troubleshooting_guides_severity_fkey,
    DROP COLUMN severity,
    DROP COLUMN error_code;
DROP TABLE troubleshooting_severities;

CREATE TABLE troubleshooting_projects (
    key TEXT PRIMARY KEY CHECK (btrim(key) <> '' AND length(key) <= 64),
    label TEXT NOT NULL CHECK (btrim(label) <> '' AND length(label) <= 64),
    description TEXT NOT NULL CHECK (length(description) <= 240),
    sort_order BIGINT NOT NULL CHECK (sort_order > 0),
    built_in BOOLEAN NOT NULL DEFAULT FALSE
);
CREATE UNIQUE INDEX idx_troubleshooting_projects_label_ci ON troubleshooting_projects (lower(label));
CREATE TABLE troubleshooting_guide_projects (
    guide_id BIGINT NOT NULL REFERENCES troubleshooting_guides(id) ON DELETE CASCADE,
    project_key TEXT NOT NULL REFERENCES troubleshooting_projects(key) ON DELETE CASCADE,
    PRIMARY KEY (guide_id, project_key)
);
CREATE INDEX idx_troubleshooting_guide_projects_project ON troubleshooting_guide_projects(project_key);
CREATE INDEX idx_troubleshooting_guides_group ON troubleshooting_guides(device_name, function_name, category);
