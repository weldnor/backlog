## ADDED Requirements

### Requirement: Old file layout warning in the UI
When any task file still lies directly in `.backlog/tasks/` rather than in a status folder, the UI SHALL show a warning banner above the task list stating how many files are affected and that `backlog validate --fix` moves them. Those tasks SHALL still be shown and editable like any other. The banner SHALL disappear once no such file remains, re-checked whenever the task set is reloaded. `GET /api/repo` SHALL report the count as `legacy_files`.

#### Scenario: Opening the UI on an old backlog
- **WHEN** the UI is opened on a backlog with three task files directly in `.backlog/tasks/`
- **THEN** a banner says three task files are in the old layout and names `backlog validate --fix`, and the three tasks are listed

#### Scenario: Opening the UI on a current backlog
- **WHEN** the UI is opened on a backlog whose task files are all in status folders
- **THEN** no layout banner is shown
