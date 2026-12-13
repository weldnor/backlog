## MODIFIED Requirements

### Requirement: Per-file checks
For each task file, validation SHALL verify that the frontmatter parses, that `id` and `title` are present and well-formed, that `priority`, when present, is one of the permitted values, that `reason` is present when and only when the task's status - the folder the file lies in - is `declined`, that `tags` is a list of non-empty strings, that timestamps are valid RFC 3339 values, that every key under `metadata` belongs to the closed permitted set, and that the identifier in the frontmatter matches the identifier in the file name. For a file still in the old flat layout, which has no folder, validation SHALL additionally verify that `status` is present and is one of the permitted values, since it is the only record of where the file belongs. A task file carrying no `priority` field SHALL be reported as a warning rather than an error, since the file is still fully readable and the omission has a single unambiguous correction.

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

#### Scenario: A task in a status folder with no status field
- **WHEN** a task file in `.backlog/tasks/doing/` carries no `status` field
- **THEN** validation reports no finding about its status

#### Scenario: Old-layout file with no usable status
- **WHEN** a task file lying directly in `.backlog/tasks/` declares no `status`, or a status outside the permitted set
- **THEN** validation reports an error marked as not repairable, since no folder can be chosen for it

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
- **WHEN** a task file in `.backlog/tasks/declined/` carries no `reason`
- **THEN** validation reports an error marked as not repairable

#### Scenario: Reason on a task that is not declined
- **WHEN** a task file that carries a `reason` lies in a status folder other than `declined/`
- **THEN** validation reports an error marked as not repairable

#### Scenario: Empty reason on a declined task
- **WHEN** a task file in `.backlog/tasks/declined/` declares a `reason` that is empty or only whitespace
- **THEN** validation reports an error, since a reason nobody can read is the state the field exists to prevent

#### Scenario: Identifier disagrees with file name
- **WHEN** a task file named for identifier 7 declares a different identifier in its frontmatter
- **THEN** validation reports an error

### Requirement: Cross-file consistency checks
Validation SHALL detect identifiers used by more than one task, task files whose name slug no longer matches their title, task files still in the old flat layout, and task files in a status folder that still carry a `status` field from the previous format. A file lying directly in `.backlog/tasks/` SHALL be reported as a warning stating that the layout is old and naming the expected status folder; it is repairable when its declared status is one of the permitted values. A file in a status folder that carries a `status` field SHALL be reported as a repairable warning stating that the folder is now the status; when the field names a different status than the folder, or a value outside the permitted set, the warning SHALL name both the field's value and the folder, and state that the folder is what counts. Because the folder is the status, a file in a status folder SHALL NOT be reported as being in the wrong folder.

#### Scenario: Duplicate identifier
- **WHEN** two task files declare the same identifier, in the same or in different status folders
- **THEN** validation reports an error naming both files

#### Scenario: Title changed by hand
- **WHEN** a task's title was edited so that the file name slug no longer matches it
- **THEN** validation reports a warning

#### Scenario: Leftover status field that agrees with the folder
- **WHEN** a task file in `.backlog/tasks/todo/` declares `status: todo`
- **THEN** validation reports a repairable warning that the `status` field is no longer used, and the run does not fail on that account

#### Scenario: Leftover status field that disagrees with the folder
- **WHEN** a task file in `.backlog/tasks/todo/` declares `status: done`
- **THEN** validation reports a repairable warning naming `done` and `.backlog/tasks/todo/` and stating that the task's status is `todo`

#### Scenario: A task in the old flat layout
- **WHEN** a task file lies directly in `.backlog/tasks/`
- **THEN** validation reports a repairable warning that the file is in the old layout, and the run does not fail on that account

#### Scenario: Status changed by hand
- **WHEN** a task file is moved from `.backlog/tasks/todo/` to `.backlog/tasks/done/` by hand and carries no `status` field
- **THEN** validation reports no placement finding, and the task's status is `done`

#### Scenario: A task in the folder for its status
- **WHEN** a task in status `declined` sits in `.backlog/tasks/declined/` and carries no `status` field
- **THEN** validation does not report its placement

### Requirement: Repair mode
Validation SHALL offer an opt-in repair mode that fixes only findings with a single unambiguous correction: renaming a file whose slug drifted from its title, adding a missing format version, adding a missing priority as the default `medium`, normalising timestamp formatting, de-duplicating tags, removing a leftover `status` field from a file in a status folder, and moving every file still in the old flat layout into the folder for its declared status without its `status` field. Removing a leftover `status` field SHALL leave the file in its folder, so that the folder's status is kept even when the field disagreed. It SHALL NOT attempt to repair findings that require a judgement, such as duplicate identifiers, unparseable frontmatter, a priority whose value is outside the permitted set, an old-layout file with no usable status, a declined task with no reason, or a reason recorded on a task that is not declined.

#### Scenario: Repairing a drifted file name
- **WHEN** repair mode is run on a backlog whose task file name no longer matches its title
- **THEN** the file is renamed and the action is reported

#### Scenario: Moving old-layout files into status folders
- **WHEN** repair mode is run on a backlog whose task files lie directly in `.backlog/tasks/`
- **THEN** each file whose task has no other blocking finding is moved into `.backlog/tasks/<status>/` for the status it declares, the written file carries no `status` field, and each move is reported

#### Scenario: Removing a leftover status field
- **WHEN** repair mode is run on a task file in `.backlog/tasks/todo/` that declares `status: todo`
- **THEN** the file is rewritten in place without the `status` field, declaring `metadata.schema: 2`, and the action is reported

#### Scenario: Moving a task whose status was edited by hand
- **WHEN** repair mode is run on a task file in `.backlog/tasks/todo/` that declares `status: done`
- **THEN** the file stays in `.backlog/tasks/todo/`, is rewritten without the `status` field, and the action reported names the dropped value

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
