## Why

Triage today means either a stream of `backlog list` / `show` / `set` calls with identifiers re-typed each time, or leaving the terminal for `backlog serve` and a browser. Task 1 in this repository's own backlog asks for an interactive terminal mode for viewing and managing the backlog; a keyboard-driven TUI gives the human loop (skim, open, decide, move on) without leaving the terminal the agent is already running in.

## What Changes

- New `backlog tui` command that opens a full-screen, keyboard-first terminal UI onto the current backlog:
  - **List view**: status sidebar with counts, the task list grouped by status in `backlog list` order, and a preview pane for the selected task; a key bar showing the keys valid in the current mode.
  - **Board view** (`Tab`): one column per status; cards can be moved between columns, applying the same rules as `backlog set`.
  - **Quick capture** (`a`): one-line input using the web UI's capture tokens (`!high #tag @who >todo`), with a live parse and a list of possibly-duplicate tasks from `backlog search` as the title is typed.
  - **Filter** (`/`): a query of status, tag, priority, assignee and free text, highlighted in place and shared between list and board.
  - **Dialogs**: one-key status and priority changes; declining requires a reason; marking a blocked task done is refused with the blockers named and three keyed ways out (go to blocker, unlink, cancel).
  - **Help overlay** (`?`) listing every key; non-blocking toasts for results, hook output and tasks changed outside the TUI.
  - **Live reload**: tasks created or changed by the CLI, an agent or the web UI while the TUI is open appear without restarting it.
  - **Saved views** stored per user (in the OS user config directory), never inside `.backlog/`.
  - **Mouse**: click to select a task, a status in the sidebar or an option in a picker; double-click to open a task; the wheel scrolls lists, columns, the detail and the help. On the board a card can be dragged to another column, and in the list a row can be dragged onto another status group or a status in the sidebar, applying the same status change as `H`/`L`, including the decline dialog and the blocked-done refusal. Every mouse action also has a key; `--no-mouse` leaves the mouse to the terminal so its own text selection works.
  - Adapts to terminal width (three panes → two → list only at 80×24), honours `NO_COLOR`, and offers an ASCII glyph set for terminals that cannot render the default symbols.
- No undo. A change made in the TUI is undone the way any other change is: by making the opposite change.
- Internal refactor first: the validate → pre-hook → write → post-hook sequence for every mutation, duplicated today between `internal/cli` and `internal/webui`, moves into one shared package used by the CLI, the web UI and the TUI. No observable behaviour of the CLI or web UI changes.
- Minor version bump.

## Capabilities

### New Capabilities
- `tui`: the `backlog tui` command — launching, layout and views, navigation and keys, mutations from the TUI and the rules they share with the CLI, capture, filtering, saved views, live reload, hook output handling, terminal adaptation.

### Modified Capabilities
<!-- none: the shared mutation package is a refactor; CLI and web UI requirements are unchanged -->

## Impact

- **Code**: new `internal/tui/` (models, views, keymap), new `internal/ops/` (shared mutation layer), `internal/cli/` and `internal/webui/handlers.go` rewired onto `internal/ops`; new `tui` command registration in `internal/cli/cli.go`; `Version` bump in `internal/cli/versioncmd.go`.
- **Dependencies**: adds the Charm stack (Bubble Tea, Bubbles, Lip Gloss) and their transitive modules to a `go.mod` that today has only `yaml.v3`. The binary stays a single static executable. Mouse support needs no further dependency.
- **Docs**: README gains a `backlog tui` section.
- **Skills**: none change; the TUI is a human interface and agents keep using the CLI.
- **Risk**: a long-running process holding task state can overwrite an edit made outside it; the design requires re-reading a task immediately before every write to close that window.
