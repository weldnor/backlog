## Purpose

Defines the correctness check that makes hand-editing task files safe: it reports what is broken or untidy in a backlog, distinguishes fatal problems from cosmetic ones, and repairs the unambiguous cases on request.

## Requirements

### Requirement: Severity model
Validation SHALL classify each finding as either an error — the backlog cannot be read or operated on reliably — or a warning — the backlog is readable but violates a convention. A strict mode SHALL treat warnings as errors.

#### Scenario: Error and warning reported together
- **WHEN** a backlog contains one unreadable task and one task violating a naming convention
- **THEN** the first is reported as an error and the second as a warning

#### Scenario: Strict mode
- **WHEN** validation is run in strict mode on a backlog with warnings and no errors
- **THEN** the warnings are treated as errors

### Requirement: Exit status
Validation SHALL exit zero when no errors were found and non-zero when at least one error was found, so that it can gate a commit hook or an agent's own follow-up.

#### Scenario: Clean backlog
- **WHEN** validation finds nothing wrong
- **THEN** the command exits zero

#### Scenario: Warnings only
- **WHEN** validation finds warnings but no errors and strict mode was not requested
- **THEN** the command exits zero and still reports the warnings

#### Scenario: Errors present
- **WHEN** validation finds at least one error
- **THEN** the command exits non-zero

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

### Requirement: Per-file checks
For each task file, validation SHALL verify that the frontmatter parses, that `id`, `title` and `status` are present and well-formed, that `status` is one of the permitted values, that `priority`, when present, is one of the permitted values, that `reason` is present when and only when the status is `declined`, that `tags` is a list of non-empty strings, that timestamps are valid RFC 3339 values, that every key under `metadata` belongs to the closed permitted set, and that the identifier in the frontmatter matches the identifier in the file name. A task file carrying no `priority` field SHALL be reported as a warning rather than an error, since the file is still fully readable and the omission has a single unambiguous correction.

A declined task with no `reason`, and a `reason` on a task in any other status, SHALL each be reported as an error rather than a warning: the pairing is what makes a decline auditable, and neither case has a correction that does not require writing or deleting prose.

#### Scenario: Unparseable frontmatter
- **WHEN** a task file's frontmatter is not valid YAML
- **THEN** validation reports an error naming the file

#### Scenario: Misspelled metadata key
- **WHEN** a task file contains an unrecognised key under `metadata`
- **THEN** validation reports an error naming the key and, where a permitted key is similar, suggests it

#### Scenario: Unrecognised top-level field
- **WHEN** a task file contains an unrecognised field at the top level of the frontmatter
- **THEN** validation reports a warning rather than an error

#### Scenario: Priority outside the permitted set
- **WHEN** a task file declares a priority that is not `high`, `medium` or `low`
- **THEN** validation reports an error naming the value and listing the permitted ones

#### Scenario: Priority is missing
- **WHEN** a task file declares no priority at all
- **THEN** validation reports a warning marked as repairable

#### Scenario: Priority is not a string
- **WHEN** a task file's priority is a list or a mapping rather than a string
- **THEN** validation reports an error

#### Scenario: Declined task with no reason
- **WHEN** a task file declares status `declined` and carries no `reason`
- **THEN** validation reports an error marked as not repairable

#### Scenario: Reason on a task that is not declined
- **WHEN** a task file declares a `reason` and a status other than `declined`
- **THEN** validation reports an error marked as not repairable

#### Scenario: Empty reason on a declined task
- **WHEN** a task file declares status `declined` and a `reason` that is empty or only whitespace
- **THEN** validation reports an error, since a reason nobody can read is the state the field exists to prevent

#### Scenario: Identifier disagrees with file name
- **WHEN** a task file named for identifier 7 declares a different identifier in its frontmatter
- **THEN** validation reports an error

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

### Requirement: References are not resolved
Validation SHALL verify only that entries in `metadata.refs` are non-empty strings. It SHALL NOT interpret their content or check whether they point at anything that exists.

#### Scenario: Arbitrary reference string
- **WHEN** a task carries a reference string naming an external work item
- **THEN** validation accepts it without attempting to resolve it

#### Scenario: Empty reference
- **WHEN** a task carries an empty string in its reference list
- **THEN** validation reports an error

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

### Requirement: Validation output
Validation SHALL report findings grouped by file, each with its severity and an indication of whether repair mode can fix it, and SHALL support machine-readable output carrying the same information.

#### Scenario: Human-readable report
- **WHEN** validation is run without requesting JSON
- **THEN** findings are grouped by file with severities and a summary count

#### Scenario: Machine-readable report
- **WHEN** validation is run requesting JSON
- **THEN** the output is valid JSON listing each finding with its file, severity, message and repairability

### Requirement: Format version checks
Validation SHALL report, as a warning against `.backlog/config.yaml` that repair mode does not fix, a backlog whose format version is older than the current one, and a backlog at the current version in which any task still carries a legacy identifier; both findings SHALL name `backlog migrate`. It SHALL report a format version newer than the build understands, and a config file that cannot be read, as errors. It SHALL report a `metadata.legacy-id` recorded on more than one task as a warning on each of those files.

#### Scenario: An unmigrated backlog
- **WHEN** validation is run on a backlog with no config file
- **THEN** it reports a non-repairable warning naming `backlog migrate`, and the run does not fail on that account

#### Scenario: A newer format
- **WHEN** validation is run on a backlog whose config file records a version newer than the build
- **THEN** it reports an error
