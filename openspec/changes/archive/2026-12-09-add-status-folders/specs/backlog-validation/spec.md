## MODIFIED Requirements

### Requirement: Directory structure checks
Validation SHALL verify that the backlog directory contains the expected `.backlog/tasks/` directory and SHALL report as a stray any file or folder in the task tree that is neither a task file nor a status folder: a folder directly under `.backlog/tasks/` whose name is not a permitted status, and a file or folder inside a status folder that is not a task file. A task file lying directly in `.backlog/tasks/` is not a stray; it is reported by the placement check instead. A missing status folder SHALL NOT be reported.

#### Scenario: Missing task directory
- **WHEN** the `.backlog/tasks/` directory is absent
- **THEN** validation reports it as an error

#### Scenario: Stray file among tasks
- **WHEN** a file that is not a task markdown file is present in `.backlog/tasks/` or in a status folder
- **THEN** validation reports it as a warning

#### Scenario: Unknown folder among the status folders
- **WHEN** `.backlog/tasks/` contains a folder whose name is not a permitted status, such as `archive`
- **THEN** validation reports it as a warning

### Requirement: Cross-file consistency checks
Validation SHALL detect identifiers used by more than one task, task files whose name slug no longer matches their title, and task files that are not in the folder for their status. A file lying directly in `.backlog/tasks/` - the old flat layout - SHALL be reported as a warning stating that the layout is old and naming the expected status folder. A file inside a status folder other than the one its declared status names SHALL be reported as a warning naming the expected folder. Both are repairable when the declared status is one of the permitted values; a status outside the permitted set names no folder and is reported by the per-file checks.

#### Scenario: Duplicate identifier
- **WHEN** two task files declare the same identifier, in the same or in different status folders
- **THEN** validation reports an error naming both files

#### Scenario: Title changed by hand
- **WHEN** a task's title was edited so that the file name slug no longer matches it
- **THEN** validation reports a warning

#### Scenario: Status changed by hand
- **WHEN** a task file in `.backlog/tasks/todo/` declares status `done`
- **THEN** validation reports a repairable warning naming `.backlog/tasks/done/` as the expected folder

#### Scenario: A task in the old flat layout
- **WHEN** a task file lies directly in `.backlog/tasks/`
- **THEN** validation reports a repairable warning that the file is in the old layout, and the run does not fail on that account

#### Scenario: A task in the folder for its status
- **WHEN** a task in status `declined` sits in `.backlog/tasks/declined/`
- **THEN** validation does not report its placement

### Requirement: Repair mode
Validation SHALL offer an opt-in repair mode that fixes only findings with a single unambiguous correction: renaming a file whose slug drifted from its title, adding a missing format version, adding a missing priority as the default `medium`, normalising timestamp formatting, de-duplicating tags, and moving a task file into the folder for its declared status, including every file still in the old flat layout. It SHALL NOT attempt to repair findings that require a judgement, such as duplicate identifiers, unparseable frontmatter, a priority whose value is outside the permitted set, a declined task with no reason, or a reason recorded on a task that is not declined.

#### Scenario: Repairing a drifted file name
- **WHEN** repair mode is run on a backlog whose task file name no longer matches its title
- **THEN** the file is renamed and the action is reported

#### Scenario: Moving old-layout files into status folders
- **WHEN** repair mode is run on a backlog whose task files lie directly in `.backlog/tasks/`
- **THEN** each file whose task has no other blocking finding is moved into `.backlog/tasks/<status>/` and each move is reported

#### Scenario: Moving a task whose status was edited by hand
- **WHEN** repair mode is run on a task file in `.backlog/tasks/todo/` that declares status `done`
- **THEN** the file is moved to `.backlog/tasks/done/` and the action is reported

#### Scenario: Adding a missing priority
- **WHEN** repair mode is run on a backlog containing a task file with no priority field
- **THEN** the file is rewritten declaring priority `medium` and the action is reported

#### Scenario: Repair leaves an unrecognised priority alone
- **WHEN** repair mode is run on a task whose priority is a value outside the permitted set
- **THEN** the value is not replaced with the default, the task is not modified, and the finding is still reported

#### Scenario: Repair does not invent a reason
- **WHEN** repair mode is run on a task in status `declined` that carries no reason
- **THEN** the task is not modified and the finding is still reported

#### Scenario: Repair does not delete a misplaced reason
- **WHEN** repair mode is run on a task in status `todo` that carries a reason
- **THEN** the reason is not removed, the task is not modified, and the finding is still reported

#### Scenario: Repair leaves ambiguous findings alone
- **WHEN** repair mode is run on a backlog containing two tasks with the same identifier
- **THEN** neither task is modified and the finding is still reported

#### Scenario: Repair is opt-in
- **WHEN** validation is run without requesting repair
- **THEN** no file is modified
