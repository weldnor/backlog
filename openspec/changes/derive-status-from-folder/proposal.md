## Why

A task's status is stored twice: as `status:` in its frontmatter (declared the source of truth) and as the per-status folder it lives in (a mirror). The duplicate buys nothing - the folder is what people, git, file managers and `ls` actually see - and it creates a whole class of findings that exist only because the two can disagree: a file moved by hand with `git mv` or in a file manager is "misplaced", and an edited `status:` line leaves the file in the wrong folder. Making the folder the only record removes that class and makes a status change a pure rename.

## What Changes

- The folder a task file lives in (`.backlog/tasks/<status>/`) becomes the single source of truth for its status. Moving a file between status folders by hand is a valid status change.
- **BREAKING**: task files no longer carry a `status` field. Every file the CLI writes omits it, and `metadata.schema` is stamped as `2`. A binary older than this change reports such files as missing a status.
- A file in a status folder that still carries `status:` is read normally, with its status taken from the folder. `validate` reports the leftover field as a repairable warning (naming both values when they disagree), and `validate --fix` removes it - the folder wins. Any other write to the task drops the field too.
- Files still in the old flat layout (directly in `.backlog/tasks/`) have no folder to derive from, so their `status:` is still read, and is what moves them into a status folder on `validate --fix` or on any write.
- The "task is not in the folder for its status" finding and its repair disappear for files in status folders: placement can no longer be wrong.
- `reason` stays valid exactly when the status is `declined`, with the status now taken from the folder. A file moved by hand into or out of `declined/` is reported the same way a hand-edited `status:` is today.
- `show`, `list`, `--json` output, the web UI, hooks (`BACKLOG_TASK_STATUS`) and `set` behave as before: they report and change the status derived from the folder.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `task-store`: the folder becomes the source of truth for status; `status` leaves the author-owned frontmatter fields; the old flat layout keeps its `status:` as the only way to know where a file belongs; a leftover `status:` field in a status folder is read, ignored for the status, and dropped on write; files are written with `metadata.schema: 2`.
- `backlog-validation`: per-file checks no longer require `status` except for old-layout files; the misplaced-folder finding is replaced by a leftover-`status`-field finding; repair removes the leftover field instead of moving the file.

## Impact

- Code in `~/Projects/backlog`: `internal/task` (parse, serialize, model, `SchemaVersion`), `internal/store` (reading status from the folder, writes), `internal/validate` (placement check, repair), tests and e2e tests. `internal/webui` and `internal/hooks` should need no behavior change, only verification.
- Existing backlogs, including hive's: after upgrading, `backlog validate` warns about the `status:` field on every task until `backlog validate --fix` removes it, in one commit.
- Mixed-version teams: once any file is written by the new binary, older binaries report it as invalid. Everyone on a project upgrades together.
