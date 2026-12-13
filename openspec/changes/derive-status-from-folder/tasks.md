## 1. Task model and parsing

- [x] 1.1 Change `task.Parse` to `Parse(name, folder string, data []byte)`: a valid status folder sets `t.Status`; an empty folder keeps today's `readStatus` with its errors. Update the call in `internal/store/store.go` and the calls in `parse_test.go`, and verify that `go build ./...` succeeds
- [x] 1.2 Record a `status` key found in a file inside a status folder as a leftover (`HasStatusField`, `StatusFieldValue`) without a parse issue; validate builds the finding (task 4.1). Verify with new `parse_test.go` cases: agreeing, disagreeing, invalid value, non-string value
- [x] 1.3 Run `checkReasonPairing` against the resolved status. Verify with tests: a file in `declined/` with no reason is an error, a file with a reason in `todo/` is an error, and an old-layout file with `status: declined` and a reason is clean
- [x] 1.4 Remove `status` from `TopLevelKeys` and from the preserved-unknown-keys pass, so that the leftover key gets no "unrecognised field" warning. Verify with a test that asserts exactly one issue for a leftover field

## 2. Serialization and format version

- [x] 2.1 Drop `status` from `Bytes`, and verify with a serialize test that the output of a task read with a leftover field contains no `status:` line while unknown fields survive
- [x] 2.2 Set `SchemaVersion = 2` and stamp it on every write that emits a metadata block. Verify with tests for `NewTask` and for rewriting a schema-1 file
- [x] 2.3 Check that a schema-1 file without a `status` field produces no issue, and verify with a parse test

## 3. Store

- [x] 3.1 Make sure `Create`, `Save` and `DirFor` pick the folder from in-memory `t.Status` only. Verify with `store_test.go` cases: moving an old-layout task into its declared folder drops the field, a status change moves the file, and an unrelated write keeps the file in its folder
- [x] 3.2 Add a store test that a file moved by hand between status folders is read with the new folder's status

## 4. Validation and repair

- [x] 4.1 Reduce `checkPlacement` to the old-layout branch only, so the leftover-field finding comes from parse issues. Verify with `validate_test.go`: a file in the wrong folder no longer gets a placement warning, and the leftover-field warning appears with both values when they disagree
- [x] 4.2 Have repair rewrite in place a file whose only repairable issue is a leftover field, report the dropped value when it disagreed, and keep moving old-layout files into their declared folder without the field. Verify with repair tests for agreeing, disagreeing and old-layout files
- [x] 4.3 Check that an old-layout file with a missing or invalid `status` is a non-repairable error that repair leaves alone, and verify with a test

## 5. Consumers

- [x] 5.1 Run the existing `internal/webui`, `internal/hooks` and `internal/cli` tests unchanged and verify they pass. Fix any fixture that writes `status:` into files inside status folders
- [x] 5.2 Update `e2e_test.go` fixtures and add one e2e case: `git mv` of a task file from `todo/` to `doing/` makes `backlog show --json` report `doing` and `backlog validate` exit 0. Verify that `go test ./...` passes

## 6. Docs and skills

- [x] 6.1 Rewrite "The task file format" in README.md (folder is the status, no `status` field, schema 2) and add an "Upgrading from schema 1" note: run `validate`, read any disagreement warnings, then `validate --fix` and commit. Verify that the README has no claim left that the frontmatter holds the status
- [x] 6.2 Grep `internal/skills/files/` for instructions that read or edit `status:` in files directly, and point them at `backlog set` / `show` instead. Verify with the `internal/skills` tests (update the checksums if they are pinned)

## 7. Release check

- [x] 7.1 Run `go vet ./...`, `go test ./...` and `openspec validate derive-status-from-folder --strict`, and verify all three pass
- [x] 7.2 On a copy of a real schema-1 backlog (for example hive's `.backlog/`), check that `backlog validate` shows one leftover-field warning per task, that `backlog validate --fix` clears them without moving any file, and that a second `validate` reports none
