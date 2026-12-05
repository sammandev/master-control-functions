-- Keep the original grouping keys and store the guide's explicit selections
-- separately. An empty object represents a guide written by a legacy client.
ALTER TABLE troubleshooting_guides
    ADD COLUMN scope_tags JSONB NOT NULL DEFAULT '{}';
