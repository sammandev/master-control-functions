-- Split Test Log Indication into Normal and Debug logs. Existing text becomes
-- the Normal Log; Debug Log starts empty. No authored text is discarded.
ALTER TABLE troubleshooting_guides
    RENAME COLUMN test_log_indication TO test_log_normal;

ALTER TABLE troubleshooting_guides
    ADD COLUMN test_log_debug TEXT NOT NULL DEFAULT '';

-- A view cannot rename columns with CREATE OR REPLACE. Preserve explicit reader
-- grants across the required rebuild, including grants to PUBLIC.
ALTER VIEW mcp_v1_troubleshooting_guides RENAME TO mcp_v1_troubleshooting_guides_previous;
CREATE VIEW mcp_v1_troubleshooting_guides AS
SELECT g.id, g.title, g.category, g.device_name, g.function_name,
       g.symptom, g.root_cause, g.created_at, g.updated_at,
       (SELECT COUNT(*) FROM troubleshooting_steps s WHERE s.guide_id = g.id) AS step_count,
       g.test_log_normal, g.test_log_debug, g.notes
FROM troubleshooting_guides g;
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
