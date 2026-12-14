## ADDED Requirements

### Requirement: Format version checks
Validation SHALL report, as a warning against `.backlog/config.yaml` that repair mode does not fix, a backlog whose format version is older than the current one, and a backlog at the current version in which any task still carries a legacy identifier; both findings SHALL name `backlog migrate`. It SHALL report a format version newer than the build understands, and a config file that cannot be read, as errors. It SHALL report a `metadata.legacy-id` recorded on more than one task as a warning on each of those files.

#### Scenario: An unmigrated backlog
- **WHEN** validation is run on a backlog with no config file
- **THEN** it reports a non-repairable warning naming `backlog migrate`, and the run does not fail on that account

#### Scenario: A newer format
- **WHEN** validation is run on a backlog whose config file records a version newer than the build
- **THEN** it reports an error
