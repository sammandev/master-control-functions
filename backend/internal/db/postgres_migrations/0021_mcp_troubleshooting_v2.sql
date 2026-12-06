-- Read-only Troubleshooting views for the MCP server, version 2 of the catalog
-- contract (docs/adr/0012-mcp-catalog-contract.md). Additive: no table changes
-- and the version 1 views keep their shape. Reader grants are not issued here;
-- see docs/sql/mcp-readonly-role.sql.
--
-- A guide saved before scope tags existed has scope_tags = '{}'. Its scope is
-- then the single device_name, function_name and category columns, so each
-- array falls back to that one value. An empty device name means Global.
CREATE VIEW mcp_v2_troubleshooting_guides AS
SELECT g.id, g.title, g.description, g.category, g.device_name, g.function_name,
       CASE WHEN jsonb_typeof(g.scope_tags->'device_names') = 'array'
                 AND jsonb_array_length(g.scope_tags->'device_names') > 0
            THEN g.scope_tags->'device_names'
            ELSE jsonb_build_array(g.device_name) END AS device_names,
       CASE WHEN jsonb_typeof(g.scope_tags->'function_names') = 'array'
                 AND jsonb_array_length(g.scope_tags->'function_names') > 0
            THEN g.scope_tags->'function_names'
            ELSE jsonb_build_array(g.function_name) END AS function_names,
       CASE WHEN jsonb_typeof(g.scope_tags->'category_keys') = 'array'
                 AND jsonb_array_length(g.scope_tags->'category_keys') > 0
            THEN g.scope_tags->'category_keys'
            ELSE jsonb_build_array(g.category) END AS category_keys,
       COALESCE((SELECT jsonb_agg(p.project_key ORDER BY p.project_key)
                 FROM troubleshooting_guide_projects p WHERE p.guide_id = g.id),
                '[]'::jsonb) AS project_keys,
       g.symptom, g.root_cause, g.final_solution,
       g.test_log_normal, g.test_log_debug, g.notes,
       (SELECT COUNT(*) FROM troubleshooting_steps s WHERE s.guide_id = g.id) AS step_count,
       (SELECT COUNT(*) FILTER (WHERE f.helpful)
        FROM troubleshooting_feedback f WHERE f.guide_id = g.id) AS helpful_count,
       (SELECT COUNT(*) FILTER (WHERE NOT f.helpful)
        FROM troubleshooting_feedback f WHERE f.guide_id = g.id) AS not_helpful_count,
       g.created_at, g.updated_at
FROM troubleshooting_guides g;

CREATE VIEW mcp_v2_troubleshooting_steps AS
SELECT s.id, s.guide_id, s.position, s.title, s.instruction, s.script_snippet, s.verification
FROM troubleshooting_steps s
ORDER BY s.guide_id, s.position, s.id;

CREATE VIEW mcp_v2_troubleshooting_categories AS
SELECT c.key, c.label, c.sort_order
FROM troubleshooting_categories c;

CREATE VIEW mcp_v2_troubleshooting_projects AS
SELECT p.key, p.label, p.sort_order
FROM troubleshooting_projects p;
