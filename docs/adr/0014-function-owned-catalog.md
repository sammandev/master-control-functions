# Function-Owned Catalog

Accepted on 2026-11-30.

Parameters, criteria and examples now belong to exactly one Function, and every new Function belongs to exactly one named Device. This replaces the shared dictionary/link model in which a definition was keyed by `(name, device_name)` and attached to Functions through rows that did not carry an explicit Function interface. The old model made same-named fields dependent across Functions and made the owning Device ambiguous whenever the same Function key existed on multiple Devices.

Migration `0015_function_ownership.sql` creates `function_parameters`, `function_criteria`, `function_examples` and `catalog_review_items`. Owned rows use `function_id` with `ON DELETE CASCADE`. A pure Go placement step runs inside the migration transaction and maps every legacy row either to exactly one owned row or to a review item; legacy tables remain unchanged as the rollback snapshot and audit record. Review items use stable natural keys so re-imports do not reopen rows already assigned or discarded.

The `mcp_v1_*` views keep their existing column names, order and types over the owned tables so current MCP readers continue working. Their `function_interface` values are now exact ownership values rather than inference. New `mcp_v2_function_parameters`, `mcp_v2_function_criteria` and `mcp_v2_function_examples` views expose the exact per-Function rows, including `function_id`, for a future MCP release. Because the v1 definition shape allows only one row per `(name, device_name)`, same-Device disagreements are lossy there and must be reported with `docs/sql/function-ownership-report.sql`.

The workbook export uses the extended lossless layout: owned parameter and criteria rows carry `function_interface` plus their definition values, and examples carry `function_interface`. Legacy workbook layouts remain importable through the same placement rules used by the migration.

Rollback requires restoring the pre-migration PostgreSQL backup when data written by the new release must be removed. Simply routing traffic back to an old release is safe only before the new release accepts writes; the old release reads the frozen legacy tables and cannot see owned-row edits, review resolutions or new imports. Contracting or dropping the legacy tables is a separate later decision.
