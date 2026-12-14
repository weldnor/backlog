# backlog

Go CLI (`main.go`, `internal/`) with an embedded React web UI (`frontend/`,
bundle committed under `internal/webui/web/`). See README.md → Development.

## Bump the version

The version is `Version` in `internal/cli/versioncmd.go` and is compiled into
the binary (`backlog version`). Bump it in every change a user can notice: a
new command or flag, changed output, a change to the task format or to the
skills under `internal/skills/files/`. Minor for features, patch for fixes;
refactors, tests and docs alone do not bump.

After a bump, run `go run . init` to restamp this repository's own skills in
`.claude/skills/` and commit them with the change, otherwise
`backlog validate` reports them as stale.
