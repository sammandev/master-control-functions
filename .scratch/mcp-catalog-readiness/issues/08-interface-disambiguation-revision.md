# 08: Explicit interface on links and examples; catalog revision

**What to build:** Links and examples identify their Function only by (source, name). Eleven names are shared across interfaces, for example BUILT-IN `OPEN`/`CLOSE` across SSH, TELNET, RS232 and CMD_CONSOLE. Add an explicit `function_interface` column filled on import where the name is unambiguous. Ambiguous rows are resolved in the UI, and the MCP filters on the new column. Also expose a catalog revision, such as the latest `updated_at` or a counter, so the MCP can cache snapshots.

**Blocked by:** 02

**Status:** ready-for-human

- [x] Workbook import/export contract for the interface column decided (header or inference)
- [x] Migration, UI to resolve ambiguous rows, `mcp_v2_*` views
- [x] MCP filters links and examples by interface
- [x] Revision marker exposed and consumed by MCP caching

## Comments

Triage 2026-12-04: the ask was delivered ahead of this ticket by the
function-ownership work (ADR-0014, migration 0015). Verified in code:

- `function_parameters`/`function_criteria`/`function_examples` are owned
  by `function_id` and cascade; unplaceable legacy rows land in
  `catalog_review_items` (`orphan`/`ambiguous`/`missing_function`/…) with
  `resolved_function_id`, resolvable in the review UI (`/review`).
- `mcp_v1_parameter_links`, `mcp_v1_criteria_links`, `mcp_v1_examples`
  expose `function_interface` (= owning Function's interface, never
  ambiguous post-ownership); `mcp_v2_function_parameters`,
  `mcp_v2_function_criteria`, `mcp_v2_function_examples` expose the exact
  per-Function contract the MCP already consumes (`owned_*` snapshot
  fields, `contract.mcp_v2` detection in `postgres.rs`).
- MCP disambiguation: `select_fields` filters links by
  `device_name == device_scope` (the view's `device_name` is the owning
  interface), and `function_examples` matches on source+name, interface
  scope, and script-resolves-to-same-function. The eleven shared
  (source, name) pairs no longer merge schemas.
- Workbook contract: exporter writes `function_interface`; importer
  places rows exactly when present and routes the rest to review.
- Revision: `catalog_info` returns `revision: "sha256:<content-hash>"`
  (`revision_source: "content_hash"`), documented for client-side cache
  invalidation. Stronger than `updated_at`; no server-side cache exists
  to consume it.

Residual for human verification on the production host (overlaps issue
07): confirm `catalog_review_items` has no pending rows for the eleven
ambiguous pairs after the next import, and spot-check MCP
`get_function`/`list_function_fields` parity for `OPEN`/`CLOSE` across
SSH vs TELNET vs RS232 vs CMD_CONSOLE.
