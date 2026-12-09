## MODIFIED Requirements

### Requirement: Initialising a backlog
The CLI SHALL provide an `init` command that creates the backlog directory structure in the current directory. Running `init` in a directory that already has a backlog SHALL NOT destroy existing tasks.

#### Scenario: Initialising a fresh project
- **WHEN** `backlog init` is run in a project with no backlog
- **THEN** the task directory and a folder for each status are created, and the command reports where the backlog was created

#### Scenario: Re-running init
- **WHEN** `backlog init` is run in a project that already has a backlog containing tasks
- **THEN** all existing tasks are left untouched, including any still in the old flat layout

### Requirement: Changing task status
The CLI SHALL provide a `set` command that changes a task's status to one of `todo`, `doing`, `done` or `declined`, that changes its priority to one of `high`, `medium` or `low`, that records the reason a task was declined, and that can attach a free-form reference string to the task. Any combination SHALL be permitted in one invocation, and the command SHALL fail when none is supplied. A status change SHALL move the task file into the folder for its new status; a change that leaves the status as it is SHALL NOT move the file.

Setting a task to `declined` SHALL require a reason and SHALL fail without one, so that no decline can be recorded that a later reader cannot audit. Supplying a reason for any status other than `declined` SHALL fail. Supplying a reason alone SHALL be permitted only for a task already in status `declined`, and SHALL replace the recorded text. Setting a declined task to any other status SHALL remove its reason.

#### Scenario: Starting work
- **WHEN** a task in status `todo` is set to `doing`
- **THEN** its status is updated and its file moves from `.backlog/tasks/todo/` to `.backlog/tasks/doing/`

#### Scenario: Completing a task with a reference
- **WHEN** a task is set to `done` with a reference string supplied
- **THEN** the status is updated and the reference is recorded on the task

#### Scenario: Declining a task
- **WHEN** a task is set to `declined` with a reason supplied
- **THEN** the status is updated and the reason is recorded on the task

#### Scenario: Declining without a reason
- **WHEN** a task is set to `declined` with no reason supplied
- **THEN** the command exits non-zero, reports that a reason is required, and the task is unchanged

#### Scenario: Revising the reason on a declined task
- **WHEN** `backlog set` is invoked with a reason and no status on a task already in status `declined`
- **THEN** the recorded reason is replaced and the status is unchanged

#### Scenario: Reason supplied for another status
- **WHEN** `backlog set` is invoked with a reason and a status of `done`
- **THEN** the command exits non-zero, reports that a reason applies only to a declined task, and the task is unchanged

#### Scenario: Reason supplied for a task that is not declined
- **WHEN** `backlog set` is invoked with a reason and no status on a task in status `todo`
- **THEN** the command exits non-zero and the task is unchanged

#### Scenario: Reopening a declined task
- **WHEN** a task in status `declined` is set to `todo`
- **THEN** the status is updated and the reason is removed

#### Scenario: Raising a task's priority
- **WHEN** `backlog set` is invoked with a priority and no status
- **THEN** the priority is updated and the status is unchanged

#### Scenario: Changing status and priority together
- **WHEN** `backlog set` is invoked with both a status and a priority
- **THEN** both are updated in a single write

#### Scenario: Rejecting an invalid status
- **WHEN** `backlog set` is invoked with a status outside the permitted set
- **THEN** the command exits non-zero, lists the permitted values, and the task is unchanged

#### Scenario: Rejecting an invalid priority
- **WHEN** `backlog set` is invoked with a priority outside the permitted set
- **THEN** the command exits non-zero, lists the permitted values, and the task is unchanged

#### Scenario: Nothing to change
- **WHEN** `backlog set` is invoked with neither a status, nor a priority, nor a reason, nor a reference
- **THEN** the command exits non-zero and reports that there is nothing to do

#### Scenario: Setting the status a task already has
- **WHEN** a task already in status `doing` is set to `doing`
- **THEN** the command succeeds and the task is left in a valid state
