## Context

Every mutation today is orchestrated twice. `runSet` in `internal/cli/lifecycle.go` validates the request, `Find`s the task, checks `task.Blockers` before `done`, runs `hooks.RunPre`, applies the change (clearing the reason when leaving `declined`), `Save`s and runs `hooks.Run`; `handlePatchTask` in `internal/webui/handlers.go` repeats the same sequence with its own error mapping, and the same holds for add, edit, assign, link and rm. A TUI would be a third copy of each.

Both existing interfaces are short-lived per operation: the CLI loads, changes and saves within one process run, and the web UI re-`Find`s the task on every PATCH. `store.Save` does no compare-and-swap, so freshness comes entirely from reading immediately before writing. A TUI holds tasks in memory for as long as it is open, so that has to be made explicit.

Hooks write diagnostics to an `io.Writer` (`env.Stderr` in the CLI, `opts.Log` or discard in the web UI). In full-screen mode anything written to the real stderr corrupts the screen.

`go.mod` currently depends only on `yaml.v3`. The capture-token grammar exists only in TypeScript (`frontend/src/tokens.ts`).

The layout and keys are drawn in the design canvas https://claude.ai/artifact/7nkeRQx9fSPzZ2Kdg8hdGX (list, board, capture/filter, dialogs, help); where it and this document disagree, this document wins.

## Goals / Non-Goals

**Goals:**
- One implementation of each mutation's rules, shared by CLI, web UI and TUI, so the three can never disagree about what is allowed.
- A TUI that is safe to leave open next to agents writing the same backlog.
- A UI layer that is unit-testable without a real terminal.

**Non-Goals:**
- Undo, of any depth.
- Bulk operations over several marked tasks (a later change; hook semantics for partial failure need their own design).
- Editing attachments, refs or metadata beyond what the editor round-trip covers.
- Any change to CLI or web UI output or behaviour.

## Decisions

### D1. Extract `internal/ops` before writing the TUI
A package with one function per mutation — `Add`, `SetStatus`, `SetPriority`, `Decline`, `ReviseReason`, `AddRefs`, `Edit`, `Assign`, `LinkAdd`, `LinkRemove`, `Remove`, `TagRename`, `TagRemove` — each taking the store, a diagnostics writer and a typed request, and owning: fresh `Find`, validation, blocker check, pre-hook, apply, `Save`, post-hook. Errors are typed (`ErrBlocked` carrying the blockers, `ErrHookRefused`, `ErrNoSuchTask`, `ErrInvalid`) so each interface maps them to its own presentation: CLI usage errors and exit codes, HTTP status codes, TUI dialogs.

CLI and web UI are rewired first and their existing tests must pass unchanged; only then does TUI work begin. *Alternative*: have the TUI shell out to `backlog set …` — rejected: process spawn per keystroke-action, string parsing of results, and no structured `ErrBlocked` for the blocked dialog.

### D2. Freshness by re-read, not by locking
Because every `ops` function starts with `Find(id)`, the TUI gets "re-read immediately before writing" for free and never passes a cached `*task.Task` into a write. The remaining window (another process writing between that `Find` and `Save`) is the same one the CLI and web UI already accept. *Alternative*: mtime compare-and-swap in `store.Save` — deferred; it would change store semantics for all three interfaces and deserves its own change.

The `$EDITOR` round-trip is the one long window: the TUI records the file's content hash when opening the temp copy, and on return diffs the edited copy against the *original copy* (not against disk) to get the set of changed fields, then applies only those through `ops`. An outside edit to an untouched field survives; an outside edit to the same field is overwritten, which the toast reports.

### D3. Bubble Tea + Bubbles + Lip Gloss
Elm-style model/update/view fits a UI that is mostly state transitions; `tea.ExecProcess` handles suspending for `$EDITOR`; `WindowSizeMsg` drives the responsive layout; Lip Gloss handles `NO_COLOR` and colour-profile downgrade; `teatest` gives golden-output tests. *Alternative*: tview/tcell — fewer modules but widget-oriented and harder to style to the canvas; raw tcell — too much to build. The dependency cost is accepted for this command only; no other package imports the Charm modules.

### D4. Structure of `internal/tui`
- `model.go`: root model; holds the task snapshot, selection, active view, filter, overlay stack, toasts.
- `list.go`, `board.go`, `detail.go`: views as pure functions of the model and the terminal size.
- `capture.go`, `filter.go`, `dialogs.go`, `help.go`: overlays, each its own sub-model.
- `keys.go`: the single keymap table (mode → key → action → help text). The help overlay and the key bar are rendered from it, and a test asserts no key is bound twice within a mode.
- `glyphs.go`: default and ASCII glyph sets.
- `query.go`: parser for the filter grammar.

Every `ops` call runs inside a `tea.Cmd` (off the update loop) with a per-call `bytes.Buffer` as the diagnostics writer; the result message carries the error and the buffer, which become a toast or a dialog. That is what keeps hook output off the terminal and keeps navigation responsive while a hook runs.

### D5. One token grammar for capture and filter, ported to Go
`internal/tokens` (Go) mirrors `frontend/src/tokens.ts`: `!high|!med|!medium|!low`, `#tag`, `@who`, `>status`. The filter reuses it, adding `>open` and multi-valued semantics (all tags, any priority). A shared fixture file `testdata/tokens.json` of input → expected parse is read by both the Go tests and the frontend's `tokens.test.ts`, so the two parsers cannot drift. *Alternative*: a separate `is:`/`tag:` filter syntax — rejected; two grammars for the same concepts in one tool.

### D6. Live reload by polling
A `tea.Tick` every second walks `.backlog/tasks/*/` and compares (name, size, mtime) against the last walk; any difference triggers a full `store.Tasks()` reload. Backlogs are small (hundreds of files); a walk is sub-millisecond. *Alternative*: fsnotify — another dependency, and rename events on Windows are the least reliable part of it; polling meets the two-second requirement everywhere. Created IDs not present before are announced in a toast.

### D7. Saved views in the user config directory
`os.UserConfigDir()/backlog/views.yaml`, a list of `{name, query}` encoded with the existing `yaml.v3`. Not keyed per project: queries are project-agnostic. Never written under the repository, so `validate`, `StrayFiles` and git are unaffected.

### D8. Keymap (resolves the conflicts found in the first draft)
- Navigation: `j/k`, `g/G`, `ctrl+d/ctrl+u`, `Enter`, `Tab`, `\` (sidebar); board adds `h/l` and `H/L` (move card).
- Task: `a` add, `s` status, `p` priority, `e` editor, `r` rename, `t` tags, `@` assign, `+` link, `D` delete, `y`/`Y` copy id/path, `o` open first file.
- Global: `/` filter, `n/N` match, `v`+digit saved view, `S` sort, `z` fold done/declined, `!` validate, `i` stats, `?` help, `q` quit.
- Status picker digits `1–5` exist only inside the picker; the board has no direct digit shortcuts.
- Capture: `Enter` save, `Tab` description field, `↓` into the duplicate list, `ctrl+e` open in editor, `Esc` cancel.
- Blocked dialog: `g` go to blocker, `x` unlink, `Esc` dismiss.
- No `u` anywhere.

### D9. Glyphs
Default statuses `◌ ○ ◐ ● ⊘`, priorities `▲ ● ▽`. Several are East-Asian-ambiguous width; widths are measured with the same rune-width function Lip Gloss uses, and `--ascii` switches to `[n] [t] [~] [x] [-]` and `!!! !! !`. Under `NO_COLOR` glyphs carry all meaning.

### D10. Mouse through a hit map built while rendering
`View` enables `MouseModeCellMotion`, unless `--no-mouse` was given: motion is reported only while a button is held, which is all a drag needs, and there is no hover traffic. Each render records which screen cells belong to which list row, card, board column, sidebar entry and picker option; mouse messages are resolved through that map, so the layout code stays the one source of truth for where things are. A click selects, a double-click on a task opens its detail, the wheel scrolls the pane under the pointer. A drag starts on press over a card, highlights the column under the pointer while it moves, and on release over another column calls the same `setStatus` as `H`/`L`: a drop may skip columns, a drop on `declined` opens the decline dialog, and a drop on `done` for a blocked task opens the refusal. Release outside any column, or `Esc` during the drag, cancels it. In the list a row is dragged the same way: the drop targets are the rows and headings of the other status groups and the statuses in the sidebar, so a status the filter hides can still be reached; the target heading and sidebar entry are highlighted, with the words "drop: set <status>" for `NO_COLOR`. Reordering within a group is not offered: the list order is derived (priority, then id) and there is no manual rank to store. *Alternative*: recompute positions from the model on every mouse event — rejected, as it duplicates the layout arithmetic and drifts from it.

## Risks / Trade-offs

- [Refactor regresses CLI or web UI] → `internal/ops` lands in its own commits with no behaviour change; the existing `internal/cli` and `internal/webui` test suites are the gate, and are not edited in those commits beyond imports.
- [Lost update between re-read and write] → same window as CLI/web UI today; documented; compare-and-swap left for a later change.
- [Editor round-trip overwrites an outside change to the same field] → only changed fields are applied, and the toast names the fields written.
- [Dependency footprint] → isolated to `internal/tui`; `go mod why` in review; versions pinned.
- [Terminal compatibility on Windows conhost] → `--ascii` and colour-profile downgrade; manual check in Windows Terminal and conhost listed in tasks.
- [Mouse capture takes over the terminal's own text selection] → `--no-mouse`; most terminals still select with Shift held, and every mouse action has a key.
- [Two token parsers] → shared fixture file tested from both sides.

## Migration Plan

Additive. Ship the `ops` refactor (no version bump), then `backlog tui` with a minor bump and `go run . init` to restamp skills. Rollback is removing the command; no data format changes.

## Open Questions

- Default editor on Windows when neither `$VISUAL` nor `$EDITOR` is set: `notepad` is the obvious choice; confirm during implementation.
- Whether `i` (stats) is an overlay or a sidebar section; either satisfies the spec.
