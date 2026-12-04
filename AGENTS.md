# master-control-functions

CRUD web application over the script-definition knowledge workbook in `.dev-reference/`. PostgreSQL production database; SQLite is retained as migration input.

For database cutover or rollback, read `docs/postgresql-migration.md`. Database operations are user-run on the approved Ubuntu host; the agent must not access that host.

## Agent skills

### Issue tracker

Issues live as local markdown files under `.scratch/<feature>/`. See `docs/agents/issue-tracker.md`.

### Triage labels

Default five-role vocabulary (`needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`). See `docs/agents/triage-labels.md`.

### Domain docs

Single-context layout: `CONTEXT.md` + `docs/adr/` at repo root. See `docs/agents/domain.md`.

### Test-script device/function naming

When naming a device+function test-script item, always combine device name and function name: add `DLL` prefix for DLL-type devices only, no prefix for built-in devices. Examples: `DLLWIFI_TEST|TX_MULTI_VERIFICATION` (DLL), `SSH|SENDSTR_AND_WAITSTR` (built-in).

## Git commits

When the user asks to commit or push: author stays the local git identity (`sammandev`), and commit messages must not include any co-author trailer or AI attribution trailer.
