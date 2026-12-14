## ADDED Requirements

### Requirement: Sequential number warning in the UI
When any task still carries a legacy sequential identifier, the UI SHALL show a warning banner above the task list stating how many tasks are affected and that `backlog migrate` gives them random identifiers. Those tasks SHALL still be shown and editable like any other. The banner SHALL disappear once no such task remains, re-checked whenever the task set is reloaded. `GET /api/repo` SHALL report the count as `legacy_ids`. The task JSON SHALL carry identifiers as strings; a request body MAY still give a link's identifier as a number.

#### Scenario: Opening the UI on an unmigrated backlog
- **WHEN** the UI is opened on a backlog with two numbered tasks
- **THEN** a banner says two tasks are numbered sequentially and names `backlog migrate`

#### Scenario: Opening the UI on a migrated backlog
- **WHEN** every task carries a random identifier
- **THEN** no such banner is shown
