## Decisions

### Folder per status, frontmatter stays authoritative

`store.DirFor(t)` maps a task to `tasks/<status>/`. Reads never infer status
from the folder: a file whose folder disagrees with its frontmatter is read
with the frontmatter's status and reported by `validate` as misplaced
(repairable). A task whose status is not a permitted value has no folder, so
`DirFor` leaves it where it is; the parser already reports the bad status.

### Identifier claims stay in one directory

`Create` claims an identifier by exclusive create of a bare `NNN.md`. That is
only race-free within one namespace, so every claim is made in `tasks/new/`
regardless of the task's status, and the rename that attaches the slug also
carries the file to its status folder. The post-claim collision scan covers the
whole tree. A process killed between claim and rename leaves a valid task file
that `validate --fix` renames and, if needed, moves.

### Old layout: read, warn, migrate on request

Old-layout files are read like any other, so upgrading never hides a task.
Silent bulk migration was rejected: it would turn any read-only command into a
large unrequested diff. Instead `openStore` warns on stderr (stdout and exit
codes are unaffected, so `--json` pipelines keep working), `validate` reports
each file, and `validate --fix` performs the move. A single task that is saved
for another reason moves into its folder as a side effect, the same way a
title edit renames it.

### Save order

`Save` writes the new file atomically in the target folder before removing the
old path, so an interrupted move leaves a duplicate (reported by validate as a
duplicate identifier) rather than a lost task.
