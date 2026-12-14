## MODIFIED Requirements

### Requirement: Initialising a backlog
The CLI SHALL provide an `init` command that creates the backlog directory structure in the current directory. Running `init` in a directory that already has a backlog SHALL NOT destroy existing tasks. `init` SHALL write `.backlog/config.yaml` at the current format version when the file is absent and the backlog holds no task files, and SHALL NOT write it over a backlog that already holds tasks, which predates the file and is upgraded by `migrate`.

#### Scenario: Initialising a fresh project
- **WHEN** `backlog init` is run in a project with no backlog
- **THEN** the task directory, a folder for each status and the config file at the current version are created, and the command reports where the backlog was created

#### Scenario: Re-running init
- **WHEN** `backlog init` is run in a project that already has a backlog containing tasks
- **THEN** all existing tasks are left untouched, including any still in the old flat layout, and no config file is written if there was none

### Requirement: Listing tasks by status
The CLI SHALL provide a `list` command that, invoked with no subcommand, shows tasks in every status. Four subcommands — `todo`, `doing`, `done`, `declined` — SHALL each narrow the listing to tasks in that one status. There SHALL be no flag for selecting status. The command SHALL support filtering by tag and by priority, applied equally to the bare command and to each subcommand. A priority filter MAY be given more than once, in which case a task matches when its priority is any of those given; the tag, priority and subcommand selectors combine so that a task is shown only when it satisfies all of them. Results SHALL be ordered deterministically by descending priority, and oldest first by `metadata.created` among tasks of equal priority, the identifier breaking ties. Human-readable output SHALL additionally group the results by status in the order `todo`, `doing`, `done`, `declined`, preserving that order within each group; machine-readable output SHALL present them as a single sequence in that order.

#### Scenario: Default listing shows every status
- **WHEN** `backlog list` is run in a backlog containing tasks in every status
- **THEN** tasks in all four statuses are shown, grouped in the order `todo`, `doing`, `done`, `declined`

#### Scenario: Narrowing to one status
- **WHEN** `backlog list declined` is run
- **THEN** only tasks in status `declined` are shown

#### Scenario: Narrowing to completed tasks
- **WHEN** `backlog list done` is run
- **THEN** only tasks in status `done` are shown

#### Scenario: A status subcommand excludes other statuses
- **WHEN** `backlog list todo` is run in a backlog that also contains a declined task
- **THEN** the declined task is not shown

#### Scenario: Unknown subcommand
- **WHEN** `backlog list` is run with a word that is not one of the four status subcommands
- **THEN** the command exits non-zero and lists the permitted subcommands

#### Scenario: Filtering a subcommand by tag
- **WHEN** `backlog list todo --tag bug` is run
- **THEN** only tasks in status `todo` that carry the tag `bug` are shown

#### Scenario: Filtering by priority
- **WHEN** `backlog list` is run with a priority filter naming `high`
- **THEN** only tasks whose priority is `high` are shown

#### Scenario: Filtering by several priorities
- **WHEN** `backlog list` is run with a priority filter naming `high` and again naming `medium`
- **THEN** tasks of either priority are shown and tasks of priority `low` are not

#### Scenario: Priority and tag filters combine
- **WHEN** `backlog list` is run with a priority filter and a tag filter
- **THEN** only tasks satisfying both are shown

#### Scenario: Rejecting an invalid priority filter
- **WHEN** `backlog list` is run with a priority filter outside the permitted set
- **THEN** the command exits non-zero and lists the permitted values

#### Scenario: Order within a status group
- **WHEN** a status group contains tasks of mixed priority
- **THEN** they are shown highest priority first, and oldest first among tasks of equal priority

#### Scenario: Declined tasks keep their priority
- **WHEN** a backlog contains a declined task whose priority is `high`
- **THEN** that priority is shown unchanged and does not affect the task's disposition

#### Scenario: Order of machine-readable results
- **WHEN** `backlog list` is run requesting JSON in a backlog with tasks of mixed priority
- **THEN** the tasks appear as one sequence ordered by descending priority, then oldest first

#### Scenario: Nothing matches
- **WHEN** `backlog list` is run and no task matches
- **THEN** the command exits zero and reports that nothing matched

### Requirement: Viewing a task
The CLI SHALL provide a `show` command that displays a single task by identifier, including its priority, its description, its reason when it is declined, and its recorded metadata.

#### Scenario: Showing an existing task
- **WHEN** `backlog show` is invoked with the identifier of an existing task
- **THEN** the task's identifier, title, status, priority, tags, description and metadata are displayed

#### Scenario: Showing an archived task
- **WHEN** `backlog show` is invoked with the identifier of a task in status `done`
- **THEN** the task is found and displayed

#### Scenario: Showing a declined task
- **WHEN** `backlog show` is invoked with the identifier of a task in status `declined`
- **THEN** the task is found and displayed together with the reason it was declined

#### Scenario: Unknown identifier
- **WHEN** `backlog show` is invoked with an identifier that does not exist
- **THEN** the command exits non-zero and reports that no such task exists

#### Scenario: Showing a task by its old number
- **WHEN** `backlog show 7` is run after `backlog migrate` gave task 7 a random identifier
- **THEN** the migrated task is displayed, together with the number it used to carry

## ADDED Requirements

### Requirement: Migrating a backlog to the current format
The CLI SHALL provide a `migrate` command that upgrades the backlog to the current format version. Upgrading to version 2 SHALL give every task that carries a legacy identifier a fresh random identifier, rename its file accordingly, record the old number as `metadata.legacy-id`, rewrite every link in every task that names the old number so that it names the new identifier, and write the current version to `.backlog/config.yaml`. A link naming a number that no task carries SHALL be left as it is. Text in titles and descriptions SHALL NOT be rewritten. Hooks SHALL NOT run. The command SHALL be idempotent, and SHALL also convert a task with a legacy identifier found in a backlog already at the current version, resolving its links through `legacy-id`. It SHALL refuse, writing nothing, when any task file cannot be parsed, when any number is carried or recorded as `legacy-id` by more than one task, or when the recorded version is newer than the build understands. It SHALL record the identifiers it assigns before writing any task, so that a run interrupted part way and run again completes with the same identifiers. It SHALL report each renamed task with its old and new identifier, in human-readable and machine-readable form.

#### Scenario: Migrating an old backlog
- **WHEN** `backlog migrate` is run on a backlog of tasks numbered 1 to 3, where task 3 is blocked by task 1
- **THEN** each task gets a random identifier and a matching file name, records its old number as `legacy-id`, task 3's link names task 1's new identifier, and the config file records version 2

#### Scenario: Nothing to do
- **WHEN** `backlog migrate` is run on a backlog at the current version with no legacy identifiers
- **THEN** nothing is written and the command reports that the backlog is up to date

#### Scenario: Two tasks share a number
- **WHEN** `backlog migrate` is run on a backlog where two task files both declare identifier 1
- **THEN** the command exits non-zero naming both files, and no file is changed
