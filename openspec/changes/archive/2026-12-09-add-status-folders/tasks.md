## 1. Store

- [x] 1.1 `StatusPath`, `DirFor`, `LegacyFiles`; `Entries`, `UsedIDs`, `StrayFiles` walk the root and every status folder; `Entry.Folder`/`Legacy()`.
- [x] 1.2 `Init` creates the five status folders; `Create` claims in `tasks/new/` and renames into the status folder; `Save` writes to `DirFor(t)` and removes the old path.
- [x] 1.3 Store tests: init folders, create in `new/`, moves across every status, old-layout read + move on save, strays in root and status folders.

## 2. Validation

- [x] 2.1 Placement check: old layout and wrong status folder are repairable warnings; unknown folders under `tasks/` are strays.
- [x] 2.2 `--fix` moves files into their status folder and reports `moved to …`.
- [x] 2.3 Validation tests updated and extended.

## 3. CLI

- [x] 3.1 `openStore` prints the old-layout warning to stderr; `validate` skips it.
- [x] 3.2 CLI and e2e tests assert the new paths and the warning.

## 4. Browse UI

- [x] 4.1 `GET /api/repo` reports `legacy_files`.
- [x] 4.2 `LegacyLayoutBanner` above the list, refreshed with the task set; tests; rebuilt embedded assets.

## 5. Docs

- [x] 5.1 README layout, `set` and `validate` sections.
- [x] 5.2 Main specs synced from this change.
