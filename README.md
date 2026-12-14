# backlog

A per-project capture inbox for findings worth deferring.

When a coding agent works on a task it routinely notices adjacent problems that
should be fixed later — a race condition, a flaky test, a leaky abstraction.
Today those findings are either fixed immediately, derailing the current task,
or mentioned in chat and lost. `backlog` is the cheap, durable place to put
them: one command to record a finding and get back to work, and a way to triage
what accumulated later.

It is deliberately **not** a task-execution system. There is no board, no
milestones, no assignment. Planning and execution already happen elsewhere, and
the binary stays unaware of them. A task does carry a `priority`, but it records
how severe the finding is — how bad it would be to leave it unfixed — which is
what the capturing agent knows. It is not a statement about when the work will
be done; that decision stays with the planning system triage promotes into.

## Installing

```
go install github.com/weldnor/backlog@latest
```

Install once; the binary works in any project. It finds the backlog by walking
up from the working directory to the nearest `.backlog/`, the way `git` finds a
repository, so it can be run from anywhere inside a project.

## Getting started

```
backlog init
backlog add "Session cache is not safe for concurrent readers" \
  --description "Two goroutines write the map without a lock." \
  --tag bug --file internal/session/cache.go
backlog list
```

`init` creates `.backlog/` and installs two Claude Code skills into
`.claude/skills/`. Commit both directories: the backlog and the guidance travel
with the repository.

## Commands

Every command that reports tasks accepts `--json` for machine consumption and
prints a human-readable form otherwise; `serve` and `tui` are the
exceptions, since they are interfaces rather than reports — `serve`'s own
`--json` prints the URL it is listening on, and `tui` has none. Diagnostics always go to standard error and failures
always exit non-zero, so `--json` output can be piped without filtering.

### `backlog init`

Creates `.backlog/tasks/` with a folder per status, writes
`.backlog/config.yaml` with the current format version, and installs the agent
skills. It is idempotent and
never destroys existing tasks, so it is safe to re-run — which is also how the
skills are brought up to date after upgrading the binary. Re-running it over a
backlog that already holds tasks but has no config file does not write one:
that backlog predates the current format, and `backlog migrate` upgrades it.

```
backlog init                 # create or refresh
backlog init --force         # also replace skills that were edited locally
backlog init --no-skills     # create the backlog without the agent skills
```

### `backlog add`

Records a task. Never prompts, so it works with no terminal attached.

```
backlog add "A one-line statement of the problem"
backlog add "HTTP 500 on login" \
  --description "Longer context: what is wrong and why it matters." \
  --tag bug --tag auth \
  --file internal/auth/session.go --file internal/auth/token.go \
  --priority high \
  --ref "issue:1423"
```

| Option | Meaning |
| --- | --- |
| `--title` | the title, if you would rather not pass it positionally |
| `--description` | the markdown body |
| `--priority` | `high`, `medium` (default) or `low` |
| `--tag` | a tag; repeatable |
| `--file` | a source file the finding concerns; repeatable |
| `--ref` | a free-form link to external work; repeatable |
| `--link` | a typed link to another task, `type:id`; repeatable — see `backlog link` |
| `--author` | `agent` (default) or `human` |
| `--assignee` | who the task is assigned to — see `backlog assign` |

The current git branch and commit are recorded automatically, and are simply
left out when the project is not a git repository.

Every task is recorded as `new`, whoever captures it. That status means
unreviewed — nobody has yet decided whether the finding is worth doing at
all. It is not a claim about priority or urgency; a `high`-priority task is
just as `new` as a `low`-priority one until someone looks at it. Moving a task
out of `new` is a deliberate decision, not something `add` does for you: see
`backlog set` below.

### `backlog list`

Shows tasks in every status, grouped in the order `new`, `todo`, `doing`,
`done`, `declined`. Five subcommands narrow the listing to a single status;
there is no flag for selecting status.

```
backlog list                     # every status
backlog list new                 # only this status: unreviewed
backlog list todo
backlog list doing
backlog list done
backlog list declined
backlog list done --tag bug      # repeatable; all given tags must match
backlog list --priority high     # repeatable; any given priority matches
backlog list --assignee alice    # matched case-insensitively
backlog list --json
```

The `--tag`, `--priority` and `--assignee` filters apply equally to the bare
command and to each subcommand. Tasks are ordered by descending priority,
then oldest first by `metadata.created`, with the identifier breaking a tie. The human output keeps that order within each
status group; `--json` is the same single sequence, ungrouped.

An empty result is an answer, not a failure: it exits zero.

### `backlog search`

Case-insensitive substring search over titles, descriptions and tags — never
over status, priority, the reason a task was declined, or anything under
`metadata`. This is the mechanism for avoiding
duplicates; there is no automatic deduplication, because deciding whether two
descriptions mean the same thing is a job for a reader, not a string metric.

```
backlog search cache
backlog search "HTTP [45]0\d" --regex
backlog search cache --json
```

Results are deterministic: title matches first, then description and tag
matches, oldest first within each group. `--regex` is also
case-insensitive; use `(?-i)` to turn that off. An invalid pattern exits
non-zero with the syntax error.

Unlike `list`, `search` has no `--priority` filter and no status selector, and
priority never affects the ranking. Search answers "has this already been
recorded", which is a question about content; narrowing it by severity or
status would let a duplicate — or a previously declined finding — hide behind a
scope. Search therefore covers **every status unconditionally**: a `done` or
`declined` task is returned like any other, and its status travels with the
result so the caller can tell it apart from a live task.

### `backlog show`

```
backlog show k7f3a
backlog show k7f3a --json
backlog show 7               # a migrated task's old number still finds it
```

An unknown identifier exits non-zero. Identifiers are matched
case-insensitively, and a legacy number may be written with or without its
zero padding.

### `backlog set`

Changes status, priority, the decline reason and references, in any
combination; at least one is required. A status change moves the task file
into the folder for its new status (`.backlog/tasks/todo/`,
`.backlog/tasks/done/` and so on); any other change leaves it where it is.

```
backlog set k7f3a todo             # approved: worth doing
backlog set k7f3a doing
backlog set k7f3a done --ref "change:fix-session-cache"
backlog set k7f3a declined --reason "the call site is single-threaded"
backlog set k7f3a --reason "sharper wording for the same decision"
backlog set k7f3a --ref "issue:1423"
backlog set k7f3a --priority high
backlog set k7f3a doing --priority low
```

A task created by `backlog add` starts at `new`. `set` is how it moves on:
into `todo` once someone decides it is worth doing, straight to `declined` if
it is not, or straight to `done` if it turns out to already be fixed. There is
nothing special about the transition — `new` is a status like any other, and
`set` accepts it as a destination too, the way reopening a declined task
already does for `todo`.

Changing only the priority leaves the status alone. This is how triage revises
a severity that was judged in a hurry.

`--reason` is required when declining and rejected otherwise: `declined` with no
reason fails, and a reason given with any other status fails. On its own it
revises the text of a decline that already stands, which is only allowed on a
task that is already `declined`. Setting a declined task to any other status
clears the reason. A decline nobody can audit is the state the status exists to
eliminate, which is why the reason is not optional.

A task cannot be set to `done` while it records a `blocked-by` link to a task
that is not itself `done` or `declined`:

```
$ backlog set r8w2k done
task r8w2k cannot be marked done: blocked by task m2x9c (todo); finish, decline, or unlink it first
```

The fix is one of those three: finish or decline task m2x9c, or remove the link
with `backlog link rm r8w2k blocked-by m2x9c`. There is no override flag — bypassing
the check without touching the link would make it record a false claim about
what is still outstanding. The restriction only ever stops a move to `done`;
every other transition, including moving a blocked task to `doing`, is
unaffected.

### `backlog edit`

Changes title, description, tags or links — the fields `set` deliberately does
not reach, because they are prose and content rather than workflow state. At
least one is required.

```
backlog edit k7f3a --title "Sharper title"
backlog edit k7f3a --description "Updated context."
backlog edit k7f3a --tag bug --tag concurrency
backlog edit k7f3a --link blocks:m2x9c --link related:p4h7d
backlog edit k7f3a --title "..." --description "..." --tag bug
```

`--tag` and `--link` are each repeatable and, when given at all, replace the
entire tag or link list rather than adding to them — the same
full-replacement semantics the web UI uses. Adding a single link without
restating every existing one is what `backlog link add` is for. A title
change renames the file the same way `set` never does, since `set` never
touches the title.

### `backlog assign`

Changes who a task is assigned to. Unlike `set` and `edit`, it is its own
command rather than a flag on either, because assignment is neither workflow
state (status, priority) nor prose content (title, description, tags) — it
is who is doing the work — and it fires its own `pre-assign` / `post-assign`
hooks so a project can wire up a notification without also catching every
status or content change.

```
backlog assign k7f3a alice
backlog assign k7f3a --clear
```

An assignee is free text — most often a handle or a name — with no closed
set of permitted values: who is available to work a backlog is a fact about
the team, not something the tool can enumerate. Unlike a decline reason, an
assignee is not tied to status: a task stays assigned through `done` or
`declined` as a record of who did the work, and `list --assignee` (matched
case-insensitively) finds it there too.

### `backlog link`

Adds or removes one typed link from a task to another, incrementally — unlike
`edit --link`'s full replacement, `link add` and `link rm` touch only the one
link named, so recording "this also blocks task m2x9c" never requires knowing or
restating the task's other links first.

```
backlog link add k7f3a blocks m2x9c
backlog link add k7f3a related p4h7d
backlog link rm k7f3a blocks m2x9c
```

The permitted types are `related`, `blocks`, `blocked-by`, `duplicates` and
`duplicated-by`. A link is recorded on the one task it is added to — never
mirrored onto the target automatically, so this stays a one-file operation
the same way every other write in this tool is. `backlog validate` is what
notices a target that does not exist, or a target that does not link back
with the type its side of the relationship expects (`blocks` expects
`blocked-by` back, and so on; `related` expects `related` back); neither is
something `--fix` repairs, since correcting it means writing to a second
task's file, and that file's author is who decides whether to.

### `backlog tag`

Renames or removes a tag across every task that carries it. A tag exists only
as text repeated on each task's `tags` list, so without this a typo made once
at capture time has to be fixed one task at a time by hand.

```
backlog tag rm flaky
backlog tag rename bug defect
```

Both match tag names case-insensitively, the same as `list --tag` and
`show`'s `HasTag`. `rename` deduplicates: if a task already carries the new
name, or ends up with both spellings, the result keeps one. Neither
subcommand touches a task that does not carry the given tag, and both print
which tasks changed.

### `backlog rm`

Permanently deletes a task.

```
backlog rm k7f3a
```

`rm` is for an entry that should never have been recorded — a duplicate, a
mis-capture, something filed by accident. It is not how you record a decision
not to act on a finding: that is `declined`, which keeps the finding and its
reasoning where `search` can still find them. The CLI enforces nothing here; the
distinction is guidance, and `rm` deletes whatever identifier it is given.

### `backlog stats`

Summarizes the backlog: totals by status and by priority, a count per tag, and
the average age of tasks still `new`, `todo` or `doing`. This is the
shape-of-the-backlog question a triage starts with, otherwise answered by
piping `list --json` through a script.

```
backlog stats
backlog stats --json
```

Age is computed from `metadata.created` and counted only for tasks in a
non-terminal status; a backlog with no open tasks reports that rather than a
misleading zero.

### `backlog validate`

Checks structure, per-file frontmatter and cross-file consistency. This is what
makes hand-editing a supported workflow rather than a hazard.

```
backlog validate
backlog validate --strict    # treat warnings as errors
backlog validate --fix       # repair the unambiguous findings
backlog validate --json
```

A declined task with no `reason`, and a `reason` on a task that is not
declined, are both reported as errors. Errors mean the backlog cannot be read or
operated on reliably; warnings mean it is readable but violates a convention. The command exits non-zero only on
errors, so it can gate a commit hook.

`--fix` repairs only what has a single unambiguous correction: renaming a file
whose slug drifted from its title, removing the `status` field a file from
before schema 2 still carries (the file stays in its folder, which is its
status — see below), moving every file left in the old flat layout into the
folder its `status` field names, adding a missing format version, writing
`priority: medium` into a file that declares no priority, normalising timestamp
formatting and de-duplicating tags. A priority outside the permitted set is
something someone typed deliberately, so it is reported and left as it is.
Anything else needing a
judgement is reported and left alone: two tasks sharing an identifier,
frontmatter that does not parse, a declined task with no reason, and a reason
recorded on a task that is not declined. The last two are prose to write or
prose to delete, which no tool can decide.

### `backlog migrate`

Upgrades the backlog to the current format, recorded as `version` in
`.backlog/config.yaml`. A backlog with no config file predates it and is
version 1.

```
backlog migrate
backlog migrate --json
```

The upgrade to version 2 gives every task that still carries a sequential
number a random identifier: it renames the file, records the old number in
`metadata.legacy-id`, and rewrites every link that named the old number. Text
in titles and descriptions is left alone. Run it on a clean working tree and
commit the result on its own:

```
backlog migrate
git add -A .backlog && git commit -m "Migrate backlog to random task identifiers"
```

Until then every command keeps working and prints a warning to stderr,
`backlog serve` shows a banner, and `validate` reports a warning; nothing is
migrated behind your back. The command is idempotent, so it is also how a task
numbered on a branch cut before the migration and merged after it is
converted: its links to old numbers are resolved through `legacy-id`. It
refuses, changing nothing, when a file cannot be parsed or when one number
names more than one task, since a link to such a number cannot be rewritten
without guessing; give one of them another identifier first. A migration that
is interrupted leaves `.backlog/.migrate-ids.yaml` behind, and running it
again finishes it with the identifiers already handed out.

### `backlog serve`

Starts a local web UI for the backlog: a list and a board view, filters by
status/priority/tag/assignee and a free-text search, a detail dialog for
reading and editing a task, and a form for creating one. The read view shows
a task's links as clickable chips that open the linked task. Title,
description, tags, assignee and links can also be edited from the terminal
with `backlog edit` and `backlog assign`; `set` still only reaches status,
priority, the decline reason and references.

Unlike `backlog list`, the UI shows tasks in every status by default — `done`
and `declined` included — so the whole backlog is visible at a glance; the
status filter narrows from there.

On the board view a card can be dragged between columns to change the task's
status; the drop applies the same change, with the same validation, as editing
the status field would, and dropping onto the declined column first prompts for
a reason.

```
backlog serve
backlog serve --port 4173
backlog serve --no-open
backlog serve --host 0.0.0.0     # reachable beyond this machine — see below
```

| Option | Meaning |
| --- | --- |
| `--host` | the address to bind to; default `127.0.0.1` |
| `--port` | the port to listen on; default an OS-assigned free port |
| `--no-open` | do not launch a browser |
| `--json` | print `{"url": "..."}` instead of the plain-text URL |

The server binds to loopback by default and stays running until interrupted
(`Ctrl+C`), at which point it shuts down and the command exits zero. There is
no authentication: reaching the server is enough to read, create and edit
every task, which is fine as long as only this machine can reach it — exactly
the access a person already has to `.backlog/*.md` directly. Binding to
anything other than loopback (`--host 0.0.0.0`, say, for a remote dev
container) makes that write API reachable from the network, so `serve`
prints a warning to stderr the moment such a host is used.

Everything created or edited through the UI is written by the same
`internal/store` paths `add` and `set` use, to the same task files, with the
same validation. The UI records `author: human` on everything it creates,
since a person filling in a browser form is definitionally a human. There is
no way to delete a task from the UI — `rm` remains the only way, deliberately:
The web UI's first version is for creating and editing, not for a destructive
action with no confirmation-by-typing the way a terminal command has.

The UI is a single embedded page with no network dependency of its own — its
one font is vendored into the binary — so it works with `backlog` installed
on a machine with no internet access, the same as every other command.

### `backlog tui`

A full-screen, keyboard-first terminal UI onto the same backlog: the
`serve` web UI's list and board without leaving the terminal. It is for the
human loop of skimming what has accumulated, opening a task, deciding on it
and moving to the next one; agents keep using the other commands.

`backlog` with no command opens it too, when standard input and output are a
terminal and a backlog is found. Otherwise — piped, run by an agent, or
outside any backlog — it prints the help, as it always has.

```
backlog                              # the same as `backlog tui`, see below
backlog tui                          # the list view
backlog tui 7                        # open with task 7's detail shown
backlog tui --view board --filter "!high"
backlog tui --ascii --no-mouse
```

| Option | Meaning |
| --- | --- |
| `--view` | `list` (default) or `board` |
| `--filter` | a filter to start with, in the syntax of `/` below |
| `--ascii` | draw statuses and priorities with ASCII characters only, for terminals that cannot render the default symbols |
| `--no-mouse` | leave the mouse to the terminal, so its own text selection works |

Standard input and output must both be a terminal; otherwise, or when the
given task does not exist, the command exits non-zero without taking over the
screen. `q` restores the terminal and exits zero.

**Layout.** At 140 columns or more the screen shows a status sidebar with
counts, the task list grouped by status in `backlog list` order, and a preview
of the selected task; from 100 to 139 columns the list and preview, with `\`
toggling the sidebar; below 100 the list alone, with `Enter` opening a task
full-screen. Below 80×24 it shows only a notice. `Tab` switches to the board,
one column per status; below 120 columns the `done` and `declined` columns
fold to their headings, and `z` folds or unfolds them at any width. Under
`NO_COLOR` no colour is used and every status and priority keeps a glyph of
its own.

**Keys.** `?` lists every key; the main ones are:

| Key | Does |
| --- | --- |
| `j`/`k`, `g`/`G`, `Enter`, `Tab` | move, jump to the ends, open, switch list and board |
| `h`/`l`, `H`/`L` | on the board: change column, move the card to the previous or next column |
| `a` | capture a task: one line with `!high #tag @who >todo` tokens, listing possible duplicates as you type |
| `s`, `p` | status picker (`1`–`5`), priority picker (`h`/`m`/`l`) |
| `e` | edit the task file in `$VISUAL` or `$EDITOR` (`notepad` on Windows, `vi` elsewhere when neither is set) |
| `r`, `t`, `@`, `+`, `D` | rename, replace tags, assign, add or remove a link, delete |
| `/`, `n`/`N` | filter, next and previous match |
| `v` + digit | recall a saved view |
| `y`/`Y`, `o` | copy the id or the file path, open the task's first file |

The filter combines `>status` (or `>open` for `new`, `todo` and `doing`),
`#tag` (all must match), `!priority` (any may match) and `@name`, with every
other word matched against title, description and tags as `backlog search`
does. `ctrl+s` in the filter saves it as a view. Saved views belong to you,
not to the project: they are kept in `backlog/views.yaml` under the user
configuration directory (`%AppData%` on Windows, `~/Library/Application
Support` on macOS, `$XDG_CONFIG_HOME` or `~/.config` elsewhere) and never
inside the repository.

**Mouse.** A click selects a task, a status in the sidebar or an option in a
picker; a double-click opens a task; the wheel scrolls the list, a board
column, the detail or the help. On the board a card can be dragged to another
column, and in the list a row can be dragged onto another status group (any
of its rows or its heading) or onto a status in the sidebar. The drop is the
same change as choosing that status in the picker, so dropping on `declined`
asks for a reason and dropping a blocked task on `done` is refused with its
blockers named. Releasing anywhere else, or `Esc` during the drag, changes
nothing. Every mouse action has a key as well.

**Same rules, no undo.** Every change goes through the same validation, file
moves and hooks as the matching command — `set`, `add`, `edit`, `assign`,
`link`, `rm` — and re-reads the task just before writing, so an edit made
elsewhere since the TUI loaded it is kept. Hook output is shown in the TUI
rather than written over the screen. Tasks created or changed by other
commands, agents or `serve` appear within two seconds. There is no undo: a
change is reversed by making the opposite one.

### `backlog version`

```
backlog version            # backlog 0.7.0 (b1f63b14c5ec, 2026-12-13T20:16:37Z)
backlog version --short    # 0.7.0
backlog version --json
```

Prints the release version and, when the binary was built inside a git
checkout, the commit it was built from, that commit's time, and `modified` if
the working tree had uncommitted changes. The commit comes from what `go build`
records in every binary on its own; a binary installed with
`go install github.com/weldnor/backlog@latest` carries no checkout and reports
the version alone. `backlog --version` and `-v` are the same command.

## The task file format

One markdown file per task, so that each operation touches exactly one file and
two agents on parallel branches do not conflict on the same lines.

```
.backlog/
  tasks/
    new/       # one folder per status; the folder a task's file lies in
    todo/      # is the task's status, and the file moves when the status
    doing/     # changes
    done/
    declined/
  hooks/       # scripts run around add/set/edit/rm — see Hooks below
```

The folder is the only record of a task's status: the file itself does not
say. Moving a file to another status folder by hand — with `git mv` or a file
manager — is a status change like `backlog set`, and every command agrees with
it (only the decline rules below still apply: a file moved into `declined/`
needs a `reason`, and one moved out of it must lose its reason). `backlog show`
and every `--json` output report the status. A status folder that git did not
carry because it was empty is simply created the first time a task needs it.

### Upgrading from schema 1

Before schema 2 every task file also carried a `status:` line, which was the
source of truth while the folder mirrored it. A file in a status folder that
still has that line is read normally, with its status taken from the folder
whatever the line says; `validate` reports the line as a repairable warning,
naming both values when they disagree, and any write to the task drops it.
To migrate a backlog in one go:

```
backlog validate             # read any "the status field says ..." warnings first
backlog validate --fix
git add -A .backlog && git commit -m "Drop the status field from backlog tasks"
```

When the line and the folder disagree, `--fix` keeps the folder and drops the
line. If the line was the edit someone meant, move the file into the right
folder (or run `backlog set`) before `--fix`. Binaries older than schema 2
report files without a `status:` line as invalid, so everyone on a project
upgrades together.

### Upgrading from the flat layout

Backlogs written by earlier versions keep every task directly in
`.backlog/tasks/`. Those files have no folder, so their `status:` line is
still what their status is read from. They are still read and written, so nothing
disappears after an upgrade, but every command prints a warning to stderr —
and `backlog serve` shows a banner — until they are moved:

```
backlog validate --fix
git add -A .backlog && git commit -m "Move backlog tasks into status folders"
```

The warning never changes the exit status or what goes to stdout, so `--json`
pipelines keep working in the meantime. A single old-layout task that is
saved for any other reason (a `set`, an edit in the UI) moves into its folder
on its own, and loses its `status:` line on the way.

Files are named `<id>-<slug>.md`, where the slug is a kebab-case reduction
of the title with non-ASCII letters kept as they are, and the identifier is
five random characters: a lower-case letter, then four from Crockford's base32
(`0-9` and `a-z` without `i`, `l`, `o` and `u`). Identifiers are random rather
than counted up because a backlog lives in git and is written on many branches
at once: two branches that each took "the next number" would take the same
one, and since the file names differ by slug, git would merge both without a
conflict. A random identifier needs no shared counter, so parallel branches do
not collide in any realistic backlog. Listings are ordered by creation time
rather than by identifier for the same reason.

A backlog written before random identifiers numbers its tasks `001`, `002`,
... Those are still read, written and accepted on the command line; see
`backlog migrate`.

```markdown
---
id: k7f3a
title: Session cache is not safe for concurrent readers
priority: medium
tags:
  - bug
  - concurrency
links:
  - type: blocked-by
    id: m2x9c
metadata:
  schema: 2
  created: 2026-08-30T20:59:51Z
  author: agent
  source:
    files:
      - internal/session/cache.go
    branch: main
    commit: 0badc0ffee1234567890abcdef
  refs:
    - issue:1423
---
Two goroutines write the map without a lock.
```

The frontmatter is split by one question: **would a person edit this field on
purpose?**

- **Top level — author-owned.** `id`, `title`, `priority`, `reason`,
  `assignee`, `tags`, `links`. Safe to edit by hand. A field the CLI does not
  recognise is preserved on write and reported only as a warning, leaving
  room to experiment.
- **`metadata` — tool-owned.** `schema`, `created`, `author`, `source`, `refs`,
  and `legacy-id`, the sequential number a migrated task used to carry.
  The key set is **closed**: an unrecognised key is an error, which is what
  catches a typo like `creted`.

`priority` is one of `high`, `medium` or `low`, and defaults to `medium`. A file
that declares no priority is read as `medium` — a backlog written before the
field existed keeps working — and `validate` reports it as a repairable warning
until `validate --fix`, or any other write to that file, adds the line. A value
outside the three is kept as written and reported as an error.

The status — the folder — is one of `new`, `todo`, `doing`, `done` or
`declined`. `new` is where every task lands at capture, before anyone has
decided whether it is worth doing at all; `backlog add` always puts it there,
regardless of who or what ran the command. `done` and `declined` are terminal
— the task is finished, either acted on or deliberately not.

`reason` is the prose explaining a decline, and is present **exactly when** the
file lies in `declined/`: a declined task without one is an error, and so is a
reason on a task in any other status. Neither is repairable — one needs prose
written and the other needs prose deleted, and both are judgements. Reopening a
declined task removes the field, because it describes a state the task is no
longer in and git already keeps what it said.

`assignee` is free text naming who is doing the task — most often a handle or
a name — with no closed set of permitted values, unlike `status` or
`priority`: who is available to work a backlog is a fact about the team, not
something the tool can enumerate. It is omitted from the file entirely when
the task is unassigned, and unlike `reason` it carries no status pairing: a
task stays assigned through `done` or `declined` as a record of who did the
work. Change it with `backlog assign` or from the web UI (`backlog serve`).

The body is the description, and is preserved verbatim by any write that does
not change it.

There is no `updated` field. It would add noise to every diff and, since only
the CLI would maintain it, hand-edits would silently make it lie. Git already
records modification time.

`.backlog/config.yaml` records the format version of the backlog as a whole,
which `backlog migrate` reads and bumps; it is also where repository-level
settings will go. The layout, the five statuses and the identifier scheme are
fixed.

Entries in `metadata.refs` are stored verbatim and never resolved. The binary
has no knowledge of OpenSpec, GitHub issues, or any other planning system; all
of that lives in the triage skill.

`links` is a list of `{type, id}` entries pointing at other tasks in the same
backlog — unlike `refs`, which point outside it and are never resolved, a
link's `id` names a task file the tool does know about. The permitted types
are `related`, `blocks`, `blocked-by`, `duplicates` and `duplicated-by`. A
link is recorded on the one task it is added to and never written onto the
target automatically, keeping every operation a one-file write; use
`backlog link` or `edit --link` to change it, and `backlog validate` to catch
a target that no longer exists or does not link back with the type its side
of the relationship expects.

## Hooks

A hook is a script that runs when a task changes, the way a git hook runs
around a commit. It is how a Slack notification, a sync into an external
tracker, a policy check, or any other reaction to the backlog is wired up,
without the `backlog` binary knowing that system exists — it just runs
whatever is in `.backlog/hooks/` and moves on.

`backlog init` creates `.backlog/hooks/` (with a `README` explaining the
mechanism) but installs no hooks; a fresh backlog behaves exactly as before
until a script is added.

There are two kinds, one pair per mutating command:

| Event | Runs | Can it stop the change? |
| --- | --- | --- |
| `pre-add` / `post-add` | before / after `backlog add` creates a task | pre- can |
| `pre-set` / `post-set` | before / after `backlog set` changes status, priority, reason or refs | pre- can |
| `pre-edit` / `post-edit` | before / after `backlog edit` or `backlog tag` changes title, description or tags | pre- can |
| `pre-assign` / `post-assign` | before / after `backlog assign` changes who a task is assigned to | pre- can |
| `pre-rm` / `post-rm` | before / after `backlog rm` deletes a task | pre- can |

A **post-** hook is a side effect, not a gate: it observes a change that
already happened. A hook that fails — a non-zero exit, or one that could not
be run at all — is reported to standard error, but the `backlog` command that
triggered it still succeeds; the write already happened.

A **pre-** hook is a gate: it runs before anything is written, and a non-zero
exit stops the command with nothing changed — the task is not created,
edited or deleted, and the reason the hook printed is what the caller sees.
Unlike a post- hook, a pre- hook that exists but *could not be run at all*
(missing interpreter, a script left non-executable) also blocks, rather than
being skipped: a gate that quietly lets everything through when it fails to
start would be worse than no gate at all. There is no way to fix a change
from a pre- hook, only to allow or refuse it.

To install one, add a file to `.backlog/hooks/` named for the event — for
example `.backlog/hooks/pre-add` or `.backlog/hooks/post-add`. The task is
passed to it two ways: as JSON on stdin (the same shape `--json` prints), and
as environment variables for a one-liner that does not want to parse JSON:

```
BACKLOG_EVENT              the event name, e.g. pre-add
BACKLOG_ROOT                absolute path of .backlog
BACKLOG_PROJECT             absolute path of the project
BACKLOG_TASK_ID
BACKLOG_TASK_TITLE
BACKLOG_TASK_STATUS
BACKLOG_TASK_PRIORITY
BACKLOG_TASK_ASSIGNEE
BACKLOG_TASK_TAGS           comma-joined
BACKLOG_TASK_FILE           the task's file path
```

For `pre-add`, `BACKLOG_TASK_ID` and `BACKLOG_TASK_FILE` are empty: `add`
claims the identifier and writes the file in the same atomic step, so neither
exists yet when the hook that could still refuse it runs.

`post-set` and `pre-set` additionally carry `BACKLOG_PREVIOUS_STATUS` /
`BACKLOG_PREVIOUS_PRIORITY` and `BACKLOG_NEW_STATUS` / `BACKLOG_NEW_PRIORITY`
/ `BACKLOG_NEW_REASON` / `BACKLOG_NEW_REFS` respectively — `pre-set` sees the
task as it currently is (`BACKLOG_TASK_STATUS`, ...) alongside what is being
proposed (`BACKLOG_NEW_STATUS`, ...), so it can decide from both. `pre-edit`
carries `BACKLOG_NEW_TITLE` / `BACKLOG_NEW_DESCRIPTION` / `BACKLOG_NEW_TAGS`
the same way, current state in `BACKLOG_TASK_*`, the proposed one in
`BACKLOG_NEW_*`. `pre-assign` and `post-assign` carry `BACKLOG_NEW_ASSIGNEE`
and `BACKLOG_PREVIOUS_ASSIGNEE` respectively, the same pattern as `pre-set` /
`post-set`.

A pre-hook that refuses a change, for example, might reject deleting anything
still referenced elsewhere, or reject a status change that skips a status
(`new` straight to `done`), or reject a tag your team has retired:

```sh
#!/bin/sh
# .backlog/hooks/pre-set
if [ "$BACKLOG_NEW_STATUS" = "done" ] && [ "$BACKLOG_TASK_STATUS" = "new" ]; then
  echo "a task must go through todo or doing before done" >&2
  exit 1
fi
```

### Working on both Linux and Windows

Rather than one script format, backlog looks for several shapes of the same
event name and runs the first one it finds, so a project can ship whichever
shape fits how it is developed. This applies the same way to every event name,
`pre-` and `post-` alike — the examples below use `post-add`:

| File | Runs via |
| --- | --- |
| `post-add` (no extension) | executed directly — needs a shebang and the exec bit; Unix only |
| `post-add.ps1` | `pwsh` if installed, else Windows PowerShell — the one shape that runs unmodified on both Linux and Windows |
| `post-add.sh` | `sh` explicitly — for a Windows machine with Git Bash or WSL on PATH |
| `post-add.cmd` / `post-add.bat` | `cmd /C` |
| `post-add.exe` | executed directly |

A project that wants one hook script to work for every contributor typically
writes it as `.ps1`: PowerShell ships with Windows, and PowerShell 7+ (`pwsh`)
runs the same script on Linux and macOS. A project developed only on Unix can
just write a shell script with a shebang and `chmod +x` it, the way a git hook
would be written.

If a hook file exists but cannot be run — a `.ps1` hook with no PowerShell on
PATH, a bare script left non-executable — that is reported to standard error
rather than silently skipped, so a broken hook is easy to notice.

## The agent workflow

`backlog init` installs three Claude Code skills into the project. They are
separate files because a skill's description is what the model matches against
to decide whether to load it, and "record a finding you just hit", "close what
the branch already fixed" and "review what has accumulated" are three
different situations.

**`backlog-capture`** — the hot path. It fires when an agent, mid-task, finds a
problem outside the scope of what it was asked to do. Most of it is about the
threshold: a finding is recorded only when it is outside the current scope, is
not being fixed now, and concerns the repository rather than the session — and
never for stylistic preferences, speculative refactoring, or anything already
covered by work in progress. It requires a `backlog search` before every `add`,
and requires file references whenever the finding is tied to a location in the
code. The same search can turn up a task the current change has already fixed,
or an exact duplicate of what was about to be filed; the skill closes or
deletes that one on the spot rather than leaving it for a triage that may not
come soon, but only for those two unambiguous cases — anything else stays for
`backlog-triage` to judge.

**`backlog-sort`** — a narrow, mechanical pass over `new`, `todo` and `doing`
tasks: for each one, has anything touched its recorded files since the commit
it was captured on, and if so, does the finding still hold? It only ever
closes a task the branch has demonstrably already fixed; it never declines,
reprioritises, or promotes. That restriction is what makes it safe to run
often without a human standing over it, clearing the obvious cases so a fuller
triage isn't needed just to see what's still open.

**`backlog-triage`** — the cold path. It fires when someone asks for the backlog
to be reviewed. Every task starts `new` — captured, but not yet judged worth
doing at all — and triage's first job is working that queue down: approve a
task into `todo` once it is worth doing, or dispose of it some other way
without ever routing it through `todo`. It reads the accumulated tasks, checks
whether each still holds against the current code, and gives every one a
disposition: approve, promote, fix now, or decline with a reason that stays on
the task. It works out at run time which planning system the project uses,
and records the resulting link as a free-form reference.

The skills are stamped with the version of the binary that wrote them.
`backlog validate` warns when they fall behind, and `backlog init` brings them
up to date. A skill you have edited locally is never silently overwritten — it
is skipped, and only `backlog init --force` replaces it.

## Development

```
go build ./...
go test ./...
```

Building or installing the binary needs only the Go toolchain — the
web UI ships pre-built and embedded, so `go build` and
`go install github.com/weldnor/backlog@latest` never touch Node.

Working on the web UI itself does need Node (the version is pinned in
`frontend/.nvmrc`). The React + TypeScript source lives in `frontend/`; the
compiled bundle is committed under `internal/webui/web/` and embedded with
`go:embed`. After changing anything in `frontend/`, regenerate the bundle and
commit the result:

```
just build-web        # cd frontend && npm ci && npm run build
```

CI rebuilds the bundle from source and fails if the committed output under
`internal/webui/web/` is not in sync, so a stale bundle cannot land on the
default branch.

The release version lives in `internal/cli/versioncmd.go` (`Version`) and is
compiled into the binary. Bump it in the same change as anything a user can
notice — a new command or flag, changed output, a change to the task format
or the skills: minor for features, patch for fixes. It also stamps the
installed agent skills, so after a bump run `go run . init` to refresh this
repository's own copies under `.claude/skills/` and commit them.
