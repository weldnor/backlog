## MODIFIED Requirements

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

## ADDED Requirements

### Requirement: Repository format version
A backlog SHALL record its format as `version` in `.backlog/config.yaml`. A backlog without that file SHALL be read as version 1, the format in which tasks are numbered sequentially; the current version is 2, in which they carry random identifiers. A key in the file that the running build does not know SHALL be ignored. Every command that opens the backlog, other than `init`, `validate` and `migrate`, SHALL print a warning to standard error naming `backlog migrate` while the version is older than the current one or any task still carries a legacy identifier, and a different warning when the version is newer than the build understands. The warning SHALL NOT change the exit status or anything written to standard output. No command other than `migrate` SHALL change the version or migrate tasks.

#### Scenario: A backlog written by an older version
- **WHEN** `backlog list` is run on a backlog with no config file whose tasks are numbered
- **THEN** every task is listed, and standard error carries a warning naming `backlog migrate`

#### Scenario: A task merged from a branch older than the migration
- **WHEN** a backlog at version 2 contains a task with a legacy identifier
- **THEN** commands warn that tasks still carry a sequential number and name `backlog migrate`
