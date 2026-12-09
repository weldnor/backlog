## REMOVED Requirements

### Requirement: Single task directory
**Reason**: Tasks are split into a folder per status so that a person browsing `.backlog/tasks/` (or a file tree in an editor) can see at a glance what is new, in progress or finished. Replaced by "Per-status task folders" below.
**Migration**: Run `backlog validate --fix`, which moves every task file from `.backlog/tasks/` into `.backlog/tasks/<status>/`. Until then the files are still read and every command warns about them. File names and content do not change.

## ADDED Requirements

### Requirement: Per-status task folders
A backlog SHALL keep its tasks under `.backlog/tasks/`, in one folder per status: `.backlog/tasks/new/`, `.backlog/tasks/todo/`, `.backlog/tasks/doing/`, `.backlog/tasks/done/` and `.backlog/tasks/declined/`. A task file SHALL live in the folder named for the status its frontmatter declares; the frontmatter remains the source of truth for the status, and the folder mirrors it. A change of a task's status SHALL move its file into the folder for the new status, and the file SHALL never be present in two folders at once once the command completes. The CLI SHALL NOT require or read any configuration file. A status folder that does not exist (for example, an empty one not carried by version control) SHALL be treated as empty and created when a task is first written to it.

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

## MODIFIED Requirements

### Requirement: Identifier allocation and file naming
Each task SHALL have an identifier unique within the backlog, allocated as the lowest positive integer not already in use anywhere in the task tree, across every status folder and any file still in the old flat layout. A task file SHALL be named `<id>-<slug>.md`, where `<id>` is the identifier zero-padded to at least three digits and `<slug>` is a kebab-case reduction of the title. Concurrent creation SHALL NOT produce two tasks with the same identifier.

#### Scenario: First task in an empty backlog
- **WHEN** a task is created in a backlog with no existing tasks
- **THEN** it receives identifier 1 and is stored as `001-<slug>.md`

#### Scenario: Identifier reuse after deletion
- **WHEN** a task is created in a backlog whose highest identifier is 9 and whose identifier 4 is unused
- **THEN** the new task receives identifier 4

#### Scenario: Two tasks created at the same moment
- **WHEN** two processes create a task simultaneously in the same backlog
- **THEN** each task receives a distinct identifier and neither creation overwrites the other
