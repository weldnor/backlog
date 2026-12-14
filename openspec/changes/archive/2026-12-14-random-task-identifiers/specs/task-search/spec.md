## MODIFIED Requirements

### Requirement: Result ranking
Results SHALL be ordered with tasks matching in the title before tasks matching only in the description or tags, and within each group oldest first by `metadata.created`, the identifier breaking ties.

#### Scenario: Title matches rank first
- **WHEN** one task matches the query in its title and another matches only in its description
- **THEN** the title match is listed first

#### Scenario: Stable order within a rank
- **WHEN** several tasks match in their titles
- **THEN** they are listed oldest first
