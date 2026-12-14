## Context

See proposal.md for the motivation. Today `task.Parse(name, data)` reads `status:` from the bytes alone and runs `checkReasonPairing` against it; `store.Entries` already records the folder each file came from (`Entry.Folder`, empty for the old flat layout), and `store.DirFor` picks the write folder from `t.Status`. `validate.checkPlacement` compares the two, and repair moves the file to match the frontmatter. `serialize.Bytes` always emits `status:`, and `SchemaVersion` is `1`.

## Goals / Non-Goals

**Goals:**
- One place decides a task's status: the folder, or `status:` for old-layout files only.
- Every check that depends on status (reason pairing, blockers, hooks, listings) sees the derived value without changes of its own.
- An existing backlog migrates in one `backlog validate --fix`, with no data lost silently on the way.

**Non-Goals:**
- Changing the CLI or HTTP surface: `set --status`, `list <status>`, `--json` and the web UI keep their shapes.
- Rejecting files whose `metadata.schema` is greater than the binary knows. That is a separate concern.
- Dropping support for the old flat layout.

## Decisions

### Parse is given the folder

`task.Parse` takes the folder as an argument: `Parse(name, folder string, data []byte)`. When `folder` is a valid status, `t.Status = folder`, and a `status:` key in the frontmatter is recorded as `t.HasStatusField` / `t.StatusFieldValue` (the raw value, empty when it is not a string). Parse raises no issue for it. `validate` builds the finding, because the message names the folder path, which only the store knows. When `folder` is empty (old layout), `readStatus` runs as it does today and its errors stay. `checkReasonPairing` then runs against the resolved status, so it stays inside Parse.

*Alternative:* parse as today and let the store overwrite `t.Status` afterwards. Rejected: reason pairing and every status-dependent issue would be computed against the wrong value and would have to be recomputed, which spreads the rule over two packages. Passing the folder keeps the rule in one function and keeps Parse a pure function of its inputs, easy to test.

Callers that parse bytes with no file behind them (tests, the web UI's create path if it parses) pass the intended folder, `task.StatusNew` for new tasks.

### Writes never emit `status`

`Bytes` drops the `status` case, and `status` leaves `TopLevelKeys`. After a successful write, `Save` and `Create` call `t.MarkWritten()`, which brings the in-memory task in line with the file (schema 2, no leftover field), so `--json` output after a write matches the disk. The preserved-keys pass skips `status` explicitly, so the leftover key is neither re-emitted nor reported as "unrecognised". It has its own message. `t.Status` stays on the model as the in-memory status that `Save` and `DirFor` use to pick the folder. The rename logic in `Save` is unchanged.

### Leftover field: warning, folder wins

The finding is a warning, not an error. The task is fully readable and the correction (delete one line) is unambiguous once the folder is the rule. When the values disagree the message names both, so a person reading `backlog validate` sees the disagreement before running `--fix`. Repair rewrites in place via `Save`, which already drops the field and stamps the schema.

*Alternative:* treat disagreement as a non-repairable judgement. Rejected by the user's decision: the folder is the source of truth, so the folder's value is not a guess.

### Placement check shrinks to the legacy case

`checkPlacement` keeps only the old-layout branch. The "status is X but file is in Y" branch is replaced by the leftover-field warning, which is built here from `HasStatusField` and `Entry.Folder`. Repair's move step only ever applies to old-layout files.

### Schema 2

`SchemaVersion = 2`. Repair's "missing schema" step stamps 2. Since every rewrite drops `status`, any written file is truthfully format 2, so `writeMetadata` writes `SchemaVersion` whenever a metadata block is written. A schema-1 file without a `status` field (impossible from the old binary, possible by hand) is read fine and gets no finding.

## Risks / Trade-offs

- [Hand edits made under the old rule are lost] Someone who edited `status: done` without moving the file meant "done". The new binary reads it as the folder's status. → The disagreement warning names both values. The migration note in the README and release notes says to run `backlog validate` and read the findings before `--fix`.
- [An unrelated write silently resolves a disagreement] `backlog edit` on such a file drops the field with no message. → Accepted: it is equivalent to what `--fix` does, and the folder already was the status. Documented under the leftover-field requirement.
- [Older binaries break on new files] A v0.4 binary reports "status is missing" on any file written by this one. → Called out as BREAKING in the proposal and release notes.
- [Agents that read raw files lose the status] A task file pasted on its own no longer says its status. → `backlog show` / `--json` include it. The bundled skills already direct agents to the CLI rather than raw files. Verify that while updating them.

## Migration Plan

1. Ship the binary.
2. In each backlog run `backlog validate`, review any disagreement warnings, then run `backlog validate --fix` and commit the result as one change (for example `chore(backlog): drop status field from task files`).
3. Rollback: revert that commit and reinstall the older binary. The old binary moves nothing on its own, and files that were never rewritten still carry `status:`.
