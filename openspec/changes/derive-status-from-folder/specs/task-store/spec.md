## MODIFIED Requirements

### Requirement: Per-status task folders
A backlog SHALL keep its tasks under `.backlog/tasks/`, in one folder per status: `.backlog/tasks/new/`, `.backlog/tasks/todo/`, `.backlog/tasks/doing/`, `.backlog/tasks/done/` and `.backlog/tasks/declined/`. The folder a task file lies in SHALL be the task's status and the only record of it; the task file itself SHALL NOT be consulted for the status of a task in a status folder. A change of a task's status SHALL move its file into the folder for the new status, and the file SHALL never be present in two folders at once once the command completes. A task file moved by hand from one status folder to another SHALL be read as having the status of the folder it is now in. The CLI SHALL NOT require or read any configuration file. A status folder that does not exist (for example, an empty one not carried by version control) SHALL be treated as empty and created when a task is first written to it.

#### Scenario: A fresh backlog has a folder per status
- **WHEN** `backlog init` is run in a project with no backlog
- **THEN** `.backlog/tasks/new/`, `todo/`, `doing/`, `done/` and `declined/` are created

#### Scenario: A captured task lands in the new folder
- **WHEN** a task is created with `backlog add`
- **THEN** its file is written to `.backlog/tasks/new/` and reports status `new`

#### Scenario: Task reaches a terminal status
- **WHEN** a task's status is set to `done` or `declined`
- **THEN** its file moves to `.backlog/tasks/done/` or `.backlog/tasks/declined/` respectively, keeping its name unless its title changed, and the task reports the new status

#### Scenario: Task leaves a terminal status
- **WHEN** a task in status `done` or `declined` is set to `todo`
- **THEN** its file moves to `.backlog/tasks/todo/` and the task reports status `todo`

#### Scenario: A change that does not touch status
- **WHEN** a task's priority, title, description or tags change and its status does not
- **THEN** its file stays in the folder for its status

#### Scenario: Status changed by moving the file by hand
- **WHEN** a task file is moved from `.backlog/tasks/todo/` to `.backlog/tasks/doing/` outside the CLI, for example with `git mv`
- **THEN** `backlog show` and `backlog list` report the task in status `doing`, and `backlog validate` reports no placement finding for it

#### Scenario: A status folder missing after a clone
- **WHEN** a status folder does not exist because no task was ever in that status
- **THEN** commands treat it as empty, and the first task set to that status creates it

### Requirement: Old flat layout is still read and is warned about
A task file lying directly in `.backlog/tasks/` rather than in a status folder - the layout used before per-status folders existed - SHALL still be read by every command, so that upgrading the binary never hides a task. Such a file has no folder to take its status from, so its status SHALL be the one its frontmatter `status` field declares; this is the only case in which the CLI reads that field for a task's status. While any such file exists, every command that opens the backlog other than `init` and `validate` SHALL print a warning to standard error naming how many files are affected and that `backlog validate --fix` moves them; the warning SHALL NOT change the exit status or anything written to standard output. `validate` SHALL report each such file as a finding instead of printing the general warning. Writing a task that lies in the old layout SHALL move it into the folder for its declared status and SHALL drop the `status` field from the written file. The CLI SHALL NOT move old-layout files on its own other than through such a write or through `validate --fix`.

#### Scenario: A backlog written by an older version
- **WHEN** `backlog list` is run on a backlog whose task files lie directly in `.backlog/tasks/`
- **THEN** every task is listed with the status its frontmatter declares, and standard error carries a warning about the old layout that names `backlog validate --fix`

#### Scenario: Machine-readable output stays clean
- **WHEN** `backlog list --json` is run on a backlog in the old layout
- **THEN** standard output is the same JSON it would be in the new layout and the warning goes only to standard error

#### Scenario: Saving an old-layout task moves it
- **WHEN** a task whose file lies directly in `.backlog/tasks/` is set to `todo`
- **THEN** its file is written to `.backlog/tasks/todo/` without a `status` field and no copy is left in `.backlog/tasks/`

#### Scenario: The warning stops once the files are moved
- **WHEN** `backlog validate --fix` has moved every old-layout file into its status folder
- **THEN** no command prints the old-layout warning any more

### Requirement: Author-owned frontmatter fields
Task frontmatter SHALL contain the top-level fields `id`, `title`, `priority`, `reason` and `tags`, which represent deliberate authoring intent and are safe to edit by hand. `id` SHALL be a positive integer. `title` SHALL be a non-empty single-line string. `priority` SHALL be exactly one of `high`, `medium`, `low`, which are ordered from most to least severe. `tags` SHALL be a possibly empty list of non-empty strings.

A task's status is not a frontmatter field: it is the folder the file lies in (see Per-status task folders), exactly one of `new`, `todo`, `doing`, `done`, `declined`, of which `done` and `declined` are terminal.

`reason` SHALL be a non-empty string recording why a finding was declined, and SHALL be present exactly when the task's status is `declined`: a task in status `declined` SHALL carry a `reason`, and a task in any other status SHALL NOT. A task that leaves status `declined` through the CLI SHALL have its `reason` removed, since the field describes a state the task is no longer in and version control retains what it said.

A task file that carries no `priority` field SHALL be read as though it declared `medium`, so that a backlog written before the field existed stays fully operable. Every task file the CLI writes SHALL carry an explicit `priority`.

#### Scenario: Unknown top-level field
- **WHEN** a task file contains a top-level frontmatter field the CLI does not recognise
- **THEN** the field is preserved on write and the CLI continues to operate on the task

#### Scenario: Invalid status value
- **WHEN** a task file lying directly in `.backlog/tasks/` declares a status outside the permitted set
- **THEN** commands that read the task report it as invalid rather than crashing

#### Scenario: Written files carry no status field
- **WHEN** the CLI creates or rewrites a task file
- **THEN** the written frontmatter contains no `status` field

#### Scenario: Invalid priority value
- **WHEN** a task file declares a priority outside the permitted set
- **THEN** commands that read the task report it as invalid rather than crashing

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
- **THEN** the file lies in `.backlog/tasks/declined/` and declares the `reason` text

#### Scenario: Reason is removed when the task is reopened
- **WHEN** a task in status `declined` is set to `todo`
- **THEN** the file lies in `.backlog/tasks/todo/` and carries no `reason` field

#### Scenario: Declined task with no reason
- **WHEN** a task file in `.backlog/tasks/declined/` carries no `reason`, for example because it was moved there by hand
- **THEN** commands that read the task report it as invalid rather than crashing

#### Scenario: Reason on a task that is not declined
- **WHEN** a task file that carries a `reason` lies in a status folder other than `declined/`, for example because it was moved out of `declined/` by hand
- **THEN** commands that read the task report it as invalid rather than crashing

#### Scenario: Reason survives an unrelated write
- **WHEN** a task in status `declined` has its priority changed
- **THEN** the written file still declares its original `reason`

## ADDED Requirements

### Requirement: Leftover status field from the previous format
A task file in a status folder that still carries a top-level `status` field - written by a version of the CLI that stored the status in the frontmatter - SHALL be read normally, with its status taken from the folder whatever the field says, including a value outside the permitted set. Any write of such a task SHALL drop the field. The field SHALL NOT be preserved the way an unrecognised top-level field is.

#### Scenario: Field agrees with the folder
- **WHEN** a task file in `.backlog/tasks/todo/` declares `status: todo`
- **THEN** every command treats the task as status `todo`

#### Scenario: Field disagrees with the folder
- **WHEN** a task file in `.backlog/tasks/todo/` declares `status: done`
- **THEN** every command treats the task as status `todo`, and the file is not moved

#### Scenario: An unrelated write drops the field
- **WHEN** the priority of a task whose file in `.backlog/tasks/todo/` declares `status: todo` is changed
- **THEN** the written file carries the new priority and no `status` field, and stays in `.backlog/tasks/todo/`

### Requirement: Format version
The current task file format version SHALL be `2`: the format in which the status is recorded only by the folder. Every task file the CLI creates SHALL declare `metadata.schema: 2`, and every rewrite of a file that declares a `metadata.schema` SHALL declare `2`, since a rewrite always drops any `status` field. A file whose `metadata.schema` is `1` SHALL be read normally and SHALL NOT be reported for its version alone.

#### Scenario: A new task is stamped with the current format
- **WHEN** a task is created with `backlog add`
- **THEN** its file declares `metadata.schema: 2`

#### Scenario: Migrating a file from the previous format
- **WHEN** a task file in `.backlog/tasks/todo/` declares `metadata.schema: 1` and `status: todo`, and the task is rewritten
- **THEN** the written file declares `metadata.schema: 2` and no `status` field
