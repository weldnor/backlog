## 1. Shared mutation layer (`internal/ops`, no behaviour change)

- [x] 1.1 Create `internal/ops` with typed errors (`ErrBlocked` with blockers, `ErrHookRefused`, `ErrNoSuchTask`, `ErrInvalid`) and `SetStatus`/`SetPriority`/`Decline`/`ReviseReason`/`AddRefs` extracted from `runSet`; verify with new unit tests in `internal/ops` covering decline-needs-reason, reason cleared on leaving declined, blocked done refused, pre-hook veto leaves file unchanged
- [x] 1.2 Rewire `runSet` and the status/priority/reason part of `handlePatchTask` onto `internal/ops`; verify `go test ./internal/cli/... ./internal/webui/...` passes with no test edits
- [x] 1.3 Move `Add`, `Remove`, `Edit`, `Assign`, `LinkAdd`, `LinkRemove`, `TagRename`, `TagRemove` into `internal/ops` and rewire CLI and web UI; verify the full `go test ./...` passes with no test edits and `git diff --stat internal/cli/*_test.go internal/webui/*_test.go` is empty
- [x] 1.4 Add an `ops` test that a write after an outside edit of another field keeps that edit (re-read before write); verify it passes

## 2. Token grammar in Go

- [x] 2.1 Add `testdata/tokens.json` fixtures (input → title, priority, tags, assignee, status) and make `frontend/src/tokens.test.ts` read them; verify `npm test` in `frontend/` passes
- [x] 2.2 Implement `internal/tokens` (capture parse) and its filter extension (`>open`, all-tags, any-priority, free text via `internal/search` matching); verify Go tests pass against the same fixtures plus filter cases

## 3. TUI skeleton

- [x] 3.1 Add Bubble Tea, Bubbles and Lip Gloss to `go.mod`, pinned; verify `go build ./...` and `go mod tidy` leave no diff
- [x] 3.2 Register `backlog tui` with `--view`, `--filter`, `--ascii` and an optional id; refuse non-terminal stdin/stdout, unknown id and missing backlog before entering full screen; verify CLI tests for each refusal (exit code, stderr, empty stdout)
- [x] 3.3 Root model, `keys.go` keymap table, `glyphs.go` default and ASCII sets; verify a test asserting no key is bound twice within a mode and that `u` is bound nowhere
- [x] 3.4 Responsive layout from `WindowSizeMsg` (≥140 three panes, 100–139 two, <100 list only, <80×24 notice); verify `teatest` golden snapshots at 150×45, 120×40, 80×24 and 70×20

## 4. Views

- [x] 4.1 List view: grouping, `backlog list` order, sidebar counts and status narrowing, preview pane fields including decline reason, key bar; verify golden snapshot and a model test for `j/k` across groups
- [x] 4.2 Full-screen detail for narrow terminals and for `backlog tui <id>`; verify snapshot at 80×24
- [x] 4.3 Board view with `Tab` toggle, `h/l`, `j/k`, collapse of done/declined below the width threshold and `z`; verify snapshots at 150 and 80 columns
- [x] 4.4 Help overlay rendered from the keymap; verify it lists every binding and no undo entry

## 5. Mutations from the TUI

- [x] 5.1 Async `ops` calls as `tea.Cmd` with a per-call diagnostics buffer; results to toasts or dialogs; verify a test with a printing `post-set` hook that the output lands in a toast and nothing is written to the real stderr
- [x] 5.2 Status picker (`s`) and priority picker (`p` + `h/m/l`); verify model tests that the file moves folder and the toast appears
- [x] 5.3 Decline dialog with required reason; verify empty reason cannot confirm and cancel leaves the task unchanged
- [x] 5.4 Blocked-done dialog listing blockers with `g` go-to, `x` unlink via `ops.LinkRemove`, `Esc` dismiss; verify model tests for all three
- [x] 5.5 Board `H/L` moves through `ops.SetStatus`, into `declined` via the decline dialog; verify model tests
- [x] 5.6 In-place rename (`r`), tags (`t`), assign (`@`), link (`+`), delete (`D` with confirmation mentioning decline); verify model tests per action
- [x] 5.7 `$VISUAL`/`$EDITOR` round-trip via `tea.ExecProcess` on a temp copy, diffing against the original copy and applying changed fields through `ops`; reopen/discard on parse or validation error; verify tests with a fake editor script that edits the description, and one that breaks the frontmatter
- [x] 5.8 `y`/`Y` copy via OSC52 and `o` open first file; verify OSC52 sequence emitted in a model test

## 6. Capture, filter, saved views

- [x] 6.1 Capture overlay (`a`): live parse display, duplicate list from `internal/search` over every status, `↓` + `Enter` opens a duplicate, `Tab` description, save through `ops.Add` with `author: human`; verify model tests including empty-title refusal
- [x] 6.2 Filter overlay (`/`): live narrowing, highlight, `N of M` count, `n/N`, `Esc` clears, shared across list and board; verify model tests for the combined-query scenario
- [x] 6.3 Saved views in `os.UserConfigDir()/backlog/views.yaml`, save and `v`+digit recall; verify a test with a temp config dir that nothing is written under the project directory

## 7. Live reload

- [x] 7.1 One-second tick comparing (name, size, mtime) of `.backlog/tasks/*/`, full reload on change, selection kept or moved to a neighbour, toast for new ids; verify a test that runs `ops.Add` from outside the model and sees the task within two ticks

## 8. Mouse

- [x] 8.1 `--no-mouse` flag and `MouseModeCellMotion` in `View`; verify a teatest that the mouse-mode sequence is emitted by default and absent with `--no-mouse`
- [x] 8.2 Hit map recorded while rendering (list rows, cards, board columns, sidebar entries, picker options); verify a test that every visible row and card resolves to its task at 150×45 and 80×24
- [x] 8.3 Click to select, double-click to open, clicks in the sidebar and pickers, wheel scrolling of the pane under the pointer; verify model tests with `tea.MouseClickMsg` and `tea.MouseWheelMsg`
- [x] 8.4 Board drag and drop through `setStatus`: target-column highlight, drop on `declined` via the decline dialog, blocked `done` via the refusal, cancel on release outside a column or `Esc`; verify model tests for each and a snapshot mid-drag
- [x] 8.5 List drag and drop through `setStatus`: drop on a row or heading of another status group or on a sidebar status, highlight of the target heading and sidebar entry, no change within the own group; verify model tests for each target, decline, blocked `done` and cancel

## 9. Release

- [x] 9.1 README `backlog tui` section (launch flags including `--no-mouse`, layout, keys summary, mouse, no undo, saved views location); verify it reads correctly next to `serve`
- [x] 9.2 Bump the minor `Version` in `internal/cli/versioncmd.go` and run `go run . init`; verify `go run . validate` reports no stale skills
- [ ] 9.3 Manual check in Windows Terminal, legacy conhost with `--ascii`, and one macOS/Linux terminal, plus `NO_COLOR=1`, including clicks and a board drag in each; record results in the PR description
- [ ] 9.4 `openspec validate add-tui-mode --strict` and `go test ./...` pass
