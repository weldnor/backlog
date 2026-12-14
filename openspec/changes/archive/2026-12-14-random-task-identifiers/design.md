## Context

Identifiers were allocated as the lowest free integer, claimed by an
exclusive create of `NNN.md`. That is race-free within one working tree and
useless across branches, which is where agents capture most tasks.

## Goals / Non-Goals

**Goals:** identifiers that two branches cannot realistically both draw; an
explicit, reviewable upgrade path for existing backlogs; a place to record
the backlog's format for this and later migrations.

**Non-Goals:** rewriting `#7`-style references inside titles and
descriptions; a configurable identifier scheme; per-repository settings
beyond the version.

## Decisions

**Random, short, typeable.** Five characters: a letter, then four from
Crockford's base32 in lower case (no `i`, `l`, `o`, `u`). About 23 million
values. Creation still checks the working tree and redraws on a hit, so only
tasks created concurrently on different branches can collide, and for that
the space is ample. The leading letter keeps a new identifier from ever
being all digits, which is what tells it apart from a legacy number, and
keeps YAML from reading it as a number (`1e234`, `0x1ab`). Alternatives:
UUIDs or ULIDs (unique but too long to type in `backlog show`), a counter on
a shared ref or remote (needs network and push rights, fails offline),
renumbering duplicates after a merge (links written on the branch point at
the wrong task, and someone has to decide which task keeps the number).

**Legacy numbers stay valid.** An identifier is a string. A legacy one is
held in canonical decimal form (`7`), written in file names zero-padded as
before, and accepted on the command line with or without padding. Unmigrated
backlogs therefore keep working, and new tasks in them already get random
identifiers.

**Order by creation time.** Random identifiers carry no order. Listings and
search sort oldest first by `metadata.created`, identifier as the tie-break
(legacy numbers numerically, before random ones), which is what sequential
numbers used to approximate.

**Explicit migration, not automatic.** Rewriting every task file is a change
that should land in its own commit that someone chose to make, and an
automatic one would surprise whoever happened to run the next command, which
might be an agent on a feature branch. This follows the precedent of the
status-folder change: keep reading the old format, warn on every command,
upgrade with one explicit command. Unlike the layout move, the identifier
change is not a `validate --fix` repair: it changes identity, not just
placement, so it gets its own command, `backlog migrate`, which also gives
later format upgrades a home.

**`.backlog/config.yaml`.** `version: 2` is the backlog's format. No file
means version 1. `init` writes it only for a backlog with no tasks; re-running
`init` over an old backlog must not claim a migration that never ran. Unknown
keys are ignored so a newer build's settings do not break an older one; a
version newer than the build is an error in `validate` and `migrate`.

**`metadata.legacy-id`.** The migrated task keeps its old number. That keeps
numbers quoted in commit messages and pull requests resolvable (`show 7`),
and lets a later `migrate` resolve links on a task that comes from a branch
cut before the migration. A number recorded twice is reported by `validate`.

**Refuse rather than guess.** `migrate` writes nothing if a file cannot be
parsed or if a number names more than one task (two tasks numbered alike, or
a straggler whose number is already some migrated task's `legacy-id`),
since a link to it could be rewritten wrongly.

**Resumable.** All new identifiers are assigned and written to
`.backlog/.migrate-ids.yaml` before any task file changes; an interrupted run
resumes with them, so links already rewritten still lead somewhere. The
journal is removed at the end.

## Risks / Trade-offs

- JSON consumers that read `id` as a number break. The request side of the
  HTTP API still accepts numbers; the response side cannot keep both.
- References to old numbers in free text are not rewritten; `legacy-id`
  keeps them resolvable instead.
- Listing order now depends on `created`; a hand-written task with an
  unreadable timestamp sorts last.
