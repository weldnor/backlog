## Purpose

Defines how a project's backlog is represented on disk: where it lives, how the CLI finds it, the format of a task file, and the rules that keep the store readable and safely hand-editable by both people and agents.

## Requirements

### Requirement: Backlog root discovery
The CLI SHALL locate the backlog by searching for a `.backlog/` directory in the current working directory and then in each ancestor directory, using the first one found. If no `.backlog/` directory is found, every command other than `init` SHALL fail with a non-zero exit code and a message explaining that no backlog was found.

#### Scenario: Command run from a nested directory
- **WHEN** a command is run from a subdirectory of a project whose root contains `.backlog/`
- **THEN** the CLI operates on that project's backlog

#### Scenario: No backlog in the directory tree
- **WHEN** `backlog list` is run in a directory that has no `.backlog/` in it or any ancestor
- **THEN** the command exits non-zero and reports that no backlog was found

#### Scenario: Nearest backlog wins
- **WHEN** a project containing `.backlog/` is nested inside another project that also contains `.backlog/`
- **THEN** the CLI operates on the nearest `.backlog/` directory

### Requirement: Per-status task folders
A backlog SHALL keep its tasks under `.backlog/tasks/`, in one folder per status: `.backlog/tasks/new/`, `.backlog/tasks/todo/`, `.backlog/tasks/doing/`, `.backlog/tasks/done/` and `.backlog/tasks/declined/`. A task file SHALL live in the folder named for the status its frontmatter declares; the frontmatter remains the source of truth for the status, and the folder mirrors it. A change of a task's status SHALL move its file into the folder for the new status, and the file SHALL never be present in two folders at once once the command completes. The CLI SHALL NOT require a configuration file to operate; the repository config file (see "Repository format version") records only the backlog's format. A status folder that does not exist (for example, an empty one not carried by version control) SHALL be treated as empty and created when a task is first written to it.

#### Scenario: A fresh backlog has a folder per status
- **WHEN** `backlog init` is run in a project with no backlog
- **THEN** `.backlog/tasks/new/`, `todo/`, `doing/`, `done/` and `declined/` are created

#### Scenario: A captured task lands in the new folder
- **WHEN** a task is created with `backlog add`
- **THEN** its file is written to `.backlog/tasks/new/`

#### Scenario: Task reaches a terminal status
- **WHEN** a task's status is set to `done` or `declined`
- **THEN** its status is updated and its file moves to `.backlog/tasks/done/` or `.backlog/tasks/declined/` respectively, keeping its name unless its title changed

#### Scenario: Task leaves a terminal status
- **WHEN** a task in status `done` or `declined` is set to `todo`
- **THEN** its status is updated and its file moves to `.backlog/tasks/todo/`

#### Scenario: A change that does not touch status
- **WHEN** a task's priority, title, description or tags change and its status does not
- **THEN** its file stays in the folder for its status

#### Scenario: A status folder missing after a clone
- **WHEN** a status folder does not exist because no task was ever in that status
- **THEN** commands treat it as empty, and the first task set to that status creates it

### Requirement: Old flat layout is still read and is warned about
A task file lying directly in `.backlog/tasks/` rather than in a status folder - the layout used before per-status folders existed - SHALL still be read by every command, so that upgrading the binary never hides a task. While any such file exists, every command that opens the backlog other than `init` and `validate` SHALL print a warning to standard error naming how many files are affected and that `backlog validate --fix` moves them; the warning SHALL NOT change the exit status or anything written to standard output. `validate` SHALL report each such file as a finding instead of printing the general warning. Writing a task that lies in the old layout SHALL move it into the folder for its status. The CLI SHALL NOT move old-layout files on its own other than through such a write or through `validate --fix`.

#### Scenario: A backlog written by an older version
- **WHEN** `backlog list` is run on a backlog whose task files lie directly in `.backlog/tasks/`
- **THEN** every task is listed, and standard error carries a warning about the old layout that names `backlog validate --fix`

#### Scenario: Machine-readable output stays clean
- **WHEN** `backlog list --json` is run on a backlog in the old layout
- **THEN** standard output is the same JSON it would be in the new layout and the warning goes only to standard error

#### Scenario: Saving an old-layout task moves it
- **WHEN** a task whose file lies directly in `.backlog/tasks/` is set to `todo`
- **THEN** its file is written to `.backlog/tasks/todo/` and no copy is left in `.backlog/tasks/`

#### Scenario: The warning stops once the files are moved
- **WHEN** `backlog validate --fix` has moved every old-layout file into its status folder
- **THEN** no command prints the old-layout warning any more

### Requirement: Task file format
A task SHALL be a single UTF-8 markdown file consisting of a YAML frontmatter block followed by a markdown body. The body SHALL be the task description and MAY be empty.

#### Scenario: Reading a task file
- **WHEN** the CLI reads a task file with valid frontmatter and a body
- **THEN** the frontmatter supplies the task's fields and the body supplies its description

#### Scenario: Description spanning multiple paragraphs
- **WHEN** a task body contains multiple markdown paragraphs
- **THEN** the full body is preserved verbatim on read and on any write that does not change the description

### Requirement: Author-owned frontmatter fields
Task frontmatter SHALL contain the top-level fields `id`, `title`, `status`, `priority`, `reason` and `tags`, which represent deliberate authoring intent and are safe to edit by hand. `id` SHALL be a positive integer. `title` SHALL be a non-empty single-line string. `status` SHALL be exactly one of `todo`, `doing`, `done`, `declined`, of which `done` and `declined` are terminal. `priority` SHALL be exactly one of `high`, `medium`, `low`, which are ordered from most to least severe. `tags` SHALL be a possibly empty list of non-empty strings.

`reason` SHALL be a non-empty string recording why a finding was declined, and SHALL be present exactly when the status is `declined`: a task in status `declined` SHALL carry a `reason`, and a task in any other status SHALL NOT. A task that leaves status `declined` SHALL have its `reason` removed, since the field describes a state the task is no longer in and version control retains what it said.

A task file that carries no `priority` field SHALL be read as though it declared `medium`, so that a backlog written before the field existed stays fully operable. Every task file the CLI writes SHALL carry an explicit `priority`.

#### Scenario: Unknown top-level field
- **WHEN** a task file contains a top-level frontmatter field the CLI does not recognise
- **THEN** the field is preserved on write and the CLI continues to operate on the task

#### Scenario: Invalid status value
- **WHEN** a task file declares a status outside the permitted set
- **THEN** commands that read the task report it as invalid rather than crashing

#### Scenario: Invalid priority value
- **WHEN** a task file declares a priority outside the permitted set
- **THEN** commands that read the task report it as invalid rather than crashing, in the same way as an invalid status

#### Scenario: Priority absent from an older task file
- **WHEN** a task file written before this field existed is read
- **THEN** the task is treated as priority `medium` and every command operates on it normally

#### Scenario: Priority written on every new task
- **WHEN** the CLI creates a task file
- **THEN** the file declares an explicit `priority`, even when the author supplied none

#### Scenario: Priority survives an unrelated write
- **WHEN** a task whose priority is `high` has its status changed
- **THEN** the written file still declares priority `high`

#### Scenario: Declined task carries its reason
- **WHEN** a task is set to status `declined` with a reason supplied
- **THEN** the written file declares both `status: declined` and the `reason` text

#### Scenario: Reason is removed when the task is reopened
- **WHEN** a task in status `declined` is set to `todo`
- **THEN** the written file declares `status: todo` and carries no `reason` field

#### Scenario: Declined task with no reason
- **WHEN** a hand-edited task file declares status `declined` and no `reason`
- **THEN** commands that read the task report it as invalid rather than crashing

#### Scenario: Reason on a task that is not declined
- **WHEN** a hand-edited task file declares a `reason` and a status other than `declined`
- **THEN** commands that read the task report it as invalid rather than crashing

#### Scenario: Reason survives an unrelated write
- **WHEN** a task in status `declined` has its priority changed
- **THEN** the written file still declares its original `reason`

### Requirement: Tool-owned metadata block
Task frontmatter SHALL contain a `metadata` mapping holding fields recorded by the tool rather than authored by hand: `schema` (format version), `created` (RFC 3339 timestamp), `author` (`agent` or `human`), `source` (a mapping with optional `files`, `branch` and `commit`), `refs` (a possibly empty list of free-form strings), and, on a task that `backlog migrate` gave a random identifier, `legacy-id` (the sequential number it carried before). The set of keys permitted under `metadata` SHALL be closed.

#### Scenario: Recording where a finding was made
- **WHEN** a task is created with file references supplied
- **THEN** they are recorded under `metadata.source.files` together with the current branch and commit when the project is a git repository

#### Scenario: Linking a task to external work
- **WHEN** a free-form reference string is attached to a task
- **THEN** it is appended to `metadata.refs` and the CLI makes no attempt to interpret or resolve it

#### Scenario: A migrated task remembers its number
- **WHEN** `backlog migrate` gives task 7 a random identifier
- **THEN** its file records `legacy-id: 7` under `metadata`

### Requirement: No stored modification time
Task files SHALL NOT store a last-modified timestamp. Modification history is supplied by version control.

#### Scenario: Editing a task description
- **WHEN** a task's description is changed
- **THEN** the resulting file diff contains only the changed description and no timestamp change

### Requirement: Identifier allocation and file naming
Each task SHALL have an identifier unique within the backlog. A new task's identifier SHALL be five characters drawn at random: a lower-case letter followed by four characters from Crockford's base32 alphabet in lower case (`0`-`9` and `a`-`z` without `i`, `l`, `o` and `u`), drawn again if it is already in use anywhere in the task tree, across every status folder and any file still in the old flat layout. Identifiers SHALL NOT be allocated from a counter, so that tasks created on parallel version-control branches do not receive the same identifier. A task file SHALL be named `<id>-<slug>.md`, where `<slug>` is a kebab-case reduction of the title. Concurrent creation SHALL NOT produce two tasks with the same identifier.

A legacy identifier - a positive integer, from a backlog written before random identifiers - SHALL still be read and written, with its file named as before, zero-padded to at least three digits. Wherever an identifier is accepted as input, a legacy one SHALL be accepted with or without its zero padding, and every identifier SHALL be matched case-insensitively. An identifier that names no task but equals the `legacy-id` of a migrated task SHALL find that task.

#### Scenario: First task in an empty backlog
- **WHEN** a task is created in a backlog with no existing tasks
- **THEN** it receives a random identifier such as `k7f3a` and is stored as `k7f3a-<slug>.md`

#### Scenario: Two branches capture a task each
- **WHEN** a task is created on each of two branches cut from the same commit, and the branches are merged
- **THEN** the two tasks carry different identifiers and the merged backlog validates

#### Scenario: A drawn identifier is already taken
- **WHEN** the identifier drawn for a new task is already used by a task in any status folder
- **THEN** another one is drawn

#### Scenario: Two tasks created at the same moment
- **WHEN** two processes create a task simultaneously in the same backlog
- **THEN** each task receives a distinct identifier and neither creation overwrites the other

#### Scenario: A legacy task is still found
- **WHEN** `backlog show 007` or `backlog show 7` is run in a backlog with a task numbered 7
- **THEN** that task is shown

#### Scenario: A migrated task is found by its old number
- **WHEN** `backlog show 7` is run after `backlog migrate` gave task 7 a random identifier
- **THEN** the migrated task is shown

### Requirement: Durable writes
Any command that modifies a task SHALL leave the store in a consistent state: a task file is never observed partially written, and a failure during a write SHALL NOT destroy the previous content.

#### Scenario: Process interrupted mid-write
- **WHEN** the process is terminated while writing a task file
- **THEN** the task file on disk is either the complete previous version or the complete new version

### Requirement: Repository format version
A backlog SHALL record its format as `version` in `.backlog/config.yaml`. A backlog without that file SHALL be read as version 1, the format in which tasks are numbered sequentially; the current version is 2, in which they carry random identifiers. A key in the file that the running build does not know SHALL be ignored. Every command that opens the backlog, other than `init`, `validate` and `migrate`, SHALL print a warning to standard error naming `backlog migrate` while the version is older than the current one or any task still carries a legacy identifier, and a different warning when the version is newer than the build understands. The warning SHALL NOT change the exit status or anything written to standard output. No command other than `migrate` SHALL change the version or migrate tasks.

#### Scenario: A backlog written by an older version
- **WHEN** `backlog list` is run on a backlog with no config file whose tasks are numbered
- **THEN** every task is listed, and standard error carries a warning naming `backlog migrate`

#### Scenario: A task merged from a branch older than the migration
- **WHEN** a backlog at version 2 contains a task with a legacy identifier
- **THEN** commands warn that tasks still carry a sequential number and name `backlog migrate`
