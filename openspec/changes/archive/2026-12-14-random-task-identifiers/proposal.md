## Why

A task's identifier is the lowest positive integer not yet in use. Inside one
working tree that is safe: the exclusive-create claim settles races between
processes. Across git branches it is not. Two branches that each capture a
finding both see, say, 6 as free and both write `006-<slug>.md`. The slugs
differ, so git merges the two files without a conflict and the backlog ends
up with two tasks numbered 6. Only `backlog validate` notices, and `--fix`
deliberately does not renumber. Picking the lowest free number makes it
worse: every branch converges on the same gap. Agents working on parallel
branches are the main way tasks get captured, so this is the common case,
not an edge case.

Changing how identifiers look is also the first change that has to rewrite
every existing task, and the backlog has nowhere to record which format it
is in.

## What Changes

- **BREAKING (format)**: a new task's identifier is five random characters,
  a lower-case letter followed by four from Crockford's base32 (`k7f3a`),
  drawn again if already in use. No shared counter, so parallel branches do
  not collide. Files are named `<id>-<slug>.md`.
- Sequential numbers from older backlogs are still read, written and
  accepted on the command line (`7` and `007` alike). Identifiers are matched
  case-insensitively.
- **BREAKING (JSON)**: `id` in the JSON task shape, in link entries and in
  hook payloads is a string. The HTTP API still accepts a bare number in a
  request body.
- Listings are ordered oldest first by `metadata.created`, the identifier
  breaking ties, instead of by identifier, which no longer carries an order.
  The TUI's sort label reads "priority, age" / "age".
- New repository-level file `.backlog/config.yaml` with `version: 2`.
  `init` writes it for a new backlog. A backlog without it is version 1.
- New command `backlog migrate`: gives every task with a sequential number a
  random identifier, renames its file, records the old number in the new
  tool-owned key `metadata.legacy-id`, rewrites every link to the old number,
  and bumps the config version. Idempotent; refuses without writing when a
  number names more than one task or a file cannot be parsed; resumable
  through a journal file if interrupted.
- `show`, `set` and the other commands that take an identifier also find a
  migrated task by its old number, through `legacy-id`.
- Every command except `init`, `validate` and `migrate` warns on stderr while
  the backlog needs `backlog migrate`; `validate` reports it as a
  non-repairable warning; `backlog serve` shows a banner and `GET /api/repo`
  reports `legacy_ids`.

## Capabilities

### Modified Capabilities
- `task-store`: identifier allocation and file naming, the config file, the
  `legacy-id` metadata key.
- `task-management`: list order, `show` by old number, `migrate`, `init`
  writing the config file.
- `task-search`: order within a rank.
- `backlog-validation`: format findings.
- `web-ui`: banner for sequential numbers.

## Impact

- `internal/task` (identifier type and helpers), `internal/store` (allocation,
  config file), new `internal/migrate`, `internal/cli` (`migrate`, warning,
  output), `internal/validate`, `internal/webui`, `internal/tui`,
  `internal/taskview`, `internal/hooks`, the React frontend and its embedded
  bundle, README.
