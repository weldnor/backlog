## 1. Identifiers

- [x] 1.1 `task.ID`/`Link.ID` become strings; `NewID`, `NormalizeID`, `IsLegacyID`, `CompareIDs`, `DisplayID`; file names for both shapes.
- [x] 1.2 `Store.Create` draws random identifiers and keeps the exclusive-create claim; `Find` normalizes input and falls back to `legacy-id`.
- [x] 1.3 Listings and search ordered by `created`, then identifier.

## 2. Repository version and migration

- [x] 2.1 `.backlog/config.yaml` read/write; `init` writes it for an empty backlog only.
- [x] 2.2 `metadata.legacy-id` parsed, written and shown.
- [x] 2.3 `internal/migrate`: rename, rewrite links, record `legacy-id`, bump version, journal, refusals.
- [x] 2.4 `backlog migrate` command with `--json`; stderr warning from every command that opens the backlog.
- [x] 2.5 `validate` format findings.

## 3. Interfaces

- [x] 3.1 JSON shape, hooks, HTTP API (`legacy_ids` in `/api/repo`, numbers still accepted in requests).
- [x] 3.2 TUI: identifier column width, narrow board cards, sort label.
- [x] 3.3 Frontend: string identifiers, banner, rebuilt bundle.

## 4. Tests and docs

- [x] 4.1 Unit, CLI and end-to-end tests, including two branches merging cleanly.
- [x] 4.2 README; main specs synced from this change.
