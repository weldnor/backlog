## Why

Every task lives in one flat `.backlog/tasks/` directory, so the only way to see
what is new, in progress or finished is to run `backlog list` or open the UI.
Splitting the directory into one folder per status makes the state of the
backlog visible in a plain file tree, in an editor sidebar and in a pull
request diff (a status change shows up as a move between folders).

Existing backlogs are in the flat layout, so the new binary has to keep
reading them and tell the user, loudly but without breaking anything, that the
files should be moved.

## What Changes

- Tasks live in `.backlog/tasks/<status>/`, one folder per status: `new`,
  `todo`, `doing`, `done`, `declined`. The frontmatter `status` stays the
  source of truth; the folder mirrors it.
- `backlog init` creates the five status folders.
- A status change (CLI `set`, UI edit or board drag) moves the file into the
  folder for the new status. Identifiers stay unique across all folders.
- **Old layout**: task files lying directly in `.backlog/tasks/` are still
  read and written, but every command except `init` and `validate` prints a
  warning to stderr naming `backlog validate --fix`. Writing such a task moves
  it into its status folder.
- `backlog validate` reports each old-layout file, and each file sitting in
  the wrong status folder, as a repairable warning; `--fix` moves them. A
  folder under `.backlog/tasks/` that is not a status name is a stray.
- `backlog browse` shows a warning banner while old-layout files exist;
  `GET /api/repo` carries the count as `legacy_files`.

This reverses the single-directory decision of `remove-archive-directory`
(2026-09-08) for all statuses rather than just the terminal ones, which is why
the move is driven by the status itself and not by a terminal/non-terminal
split.

## Capabilities

### Modified Capabilities

- `task-store`: one folder per status replaces the single task directory;
  old-layout files are read and warned about; identifier uniqueness spans the
  whole tree.
- `task-management`: `init` creates the status folders; `set` moves a file on
  a status change.
- `backlog-validation`: structure, placement and repair cover status folders
  and the old layout.
- `browse-ui`: an old-layout warning banner.

## Impact

- Code: `internal/store` (`store.go`, `write.go`), `internal/validate`
  (`validate.go`, `repair.go`), `internal/cli` (`scope.go`,
  `validatecmd.go`), `internal/browse/handlers.go`, the frontend (`App.tsx`,
  `api.ts`, new `LegacyLayoutBanner.tsx`, `style.css`) and the rebuilt
  embedded assets.
- Existing backlogs: one `backlog validate --fix` run, then commit the moves.
