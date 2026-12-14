## Purpose

Defines `backlog tui`: an interactive, keyboard-first terminal interface onto the same backlog store, for the human loop of skimming what has accumulated, opening a task, deciding on it and moving to the next one without re-typing identifiers or leaving the terminal. Every machine-facing path keeps using the existing commands unchanged.

## ADDED Requirements

### Requirement: Starting the TUI
The CLI SHALL provide a `tui` command that opens a full-screen terminal UI onto the current backlog, and SHALL fail the way every other command does when no backlog is found. The command SHALL accept `--view list|board` to choose the initial view (default `list`), `--filter <query>` to start with a filter applied, `--ascii` to use the ASCII glyph set, `--no-mouse` to leave the mouse to the terminal, and an optional task identifier to start with that task's detail open. When standard input or standard output is not a terminal, or the given identifier does not exist, the command SHALL exit non-zero with a diagnostic on standard error without entering full-screen mode. Quitting SHALL restore the terminal and exit zero.

#### Scenario: Starting with defaults
- **WHEN** `backlog tui` is run in a terminal inside a project with a backlog
- **THEN** the list view opens showing every task, and pressing `q` restores the terminal and exits zero

#### Scenario: No backlog found
- **WHEN** `backlog tui` is run in a directory with no backlog in it or any ancestor
- **THEN** the command exits non-zero and reports that no backlog was found

#### Scenario: Not a terminal
- **WHEN** `backlog tui` is run with standard output redirected to a file or pipe
- **THEN** the command exits non-zero, reports that it needs an interactive terminal, and writes nothing to standard output

#### Scenario: Opening a task directly
- **WHEN** `backlog tui 7` is run and task 7 exists
- **THEN** the TUI opens with task 7 selected and its detail shown

#### Scenario: Unknown task identifier
- **WHEN** `backlog tui 999` is run and no task 999 exists
- **THEN** the command exits non-zero and reports the unknown identifier without entering full-screen mode

#### Scenario: Initial view and filter
- **WHEN** `backlog tui --view board --filter "!high"` is run
- **THEN** the board view opens with only high-priority tasks shown

### Requirement: List view
The list view SHALL show tasks in every status by default, grouped in the order `new`, `todo`, `doing`, `done`, `declined`, and ordered within each group by descending priority then ascending identifier, matching `backlog list`. Each row SHALL show the identifier, a priority marker, the title, the tags, the assignee and the task's age. A sidebar SHALL show the count of tasks per status, per priority and per tag, and selecting a status in it SHALL narrow the list to that status. A preview pane SHALL show the selected task's status, priority, title, tags, assignee, creation time and author, source branch and commit, files, links, decline reason when declined, and description. A key bar SHALL show the mode and the keys valid in it.

#### Scenario: Grouping and order
- **WHEN** the list view is open on a backlog with tasks in several statuses
- **THEN** tasks appear under one heading per non-empty status in the order `new`, `todo`, `doing`, `done`, `declined`, each group ordered by descending priority then ascending identifier

#### Scenario: Moving the selection
- **WHEN** `j` or `k` is pressed
- **THEN** the selection moves to the next or previous task across group boundaries and the preview pane shows the newly selected task

#### Scenario: Declined task preview
- **WHEN** a declined task is selected
- **THEN** the preview pane shows its decline reason

### Requirement: Board view
The TUI SHALL provide a board view, toggled with the list view by `Tab`, with one column per status in the order `new`, `todo`, `doing`, `done`, `declined`. `h`/`l` SHALL move between columns, `j`/`k` between cards, and `H`/`L` SHALL move the selected card to the previous or next column, applying exactly the same status change, validation and hooks as setting that status from the list. Moving a card into `declined` SHALL first ask for a reason. The active filter SHALL apply to the board as well. When the terminal is too narrow to show every column legibly, the board SHALL collapse the `done` and `declined` columns, and `z` SHALL toggle that collapse at any width.

#### Scenario: Moving a card
- **WHEN** a `todo` card is selected and `L` is pressed
- **THEN** the task's status becomes `doing`, its file moves to the `doing` folder, and the card appears in the `doing` column

#### Scenario: Moving a card into declined
- **WHEN** a `done` card is selected and `L` is pressed
- **THEN** the decline dialog opens, and the task is declined only once a non-empty reason is confirmed

#### Scenario: Filter carries across views
- **WHEN** a filter is active in the list view and `Tab` is pressed
- **THEN** the board shows only the tasks that filter matches

#### Scenario: Narrow terminal
- **WHEN** the board view is shown in an 80-column terminal
- **THEN** the `done` and `declined` columns are collapsed to their headings and counts, and `z` expands them

### Requirement: Changing status and priority
Pressing `s` on a selected task SHALL open a status picker where one key chooses each status; pressing `p` SHALL open a priority picker where `h`, `m` and `l` choose `high`, `medium` and `low`. A change SHALL be applied with the same validation, file move and hooks as `backlog set`, and its result SHALL be reported in a toast. Choosing `declined` SHALL open the decline dialog instead of applying directly. Choosing a different status for a declined task SHALL clear its reason, as `backlog set` does.

#### Scenario: Setting a status
- **WHEN** task 3 is `todo`, `s` is pressed and `doing` is chosen
- **THEN** task 3's status is `doing`, its file is in `.backlog/tasks/doing/`, and a toast reports the change

#### Scenario: Setting a priority
- **WHEN** `p` then `h` is pressed on a medium-priority task
- **THEN** the task's priority becomes `high` and its status is unchanged

### Requirement: Declining with a reason
The decline dialog SHALL require a non-empty reason before the task can be declined, SHALL refuse to confirm while the reason is empty, and SHALL leave the task unchanged when cancelled.

#### Scenario: Declining
- **WHEN** a reason is entered in the decline dialog and it is confirmed
- **THEN** the task's status is `declined` and its reason is the entered text

#### Scenario: Empty reason
- **WHEN** the decline dialog's reason is empty
- **THEN** confirming does nothing and the task is unchanged

#### Scenario: Cancelling
- **WHEN** the decline dialog is cancelled
- **THEN** the task's status and reason are unchanged

### Requirement: Refusing to mark a blocked task done
Marking done a task that records a `blocked-by` link to a task that is neither `done` nor `declined` SHALL be refused with the same rule as `backlog set`. The refusal SHALL name each blocking task with its status and title, and SHALL offer keys to go to a blocker, to remove the `blocked-by` link to it, or to dismiss the refusal. There SHALL be no way to override the check without changing the link or the blocker.

#### Scenario: Refusal
- **WHEN** task 11 is blocked by task 8, task 8 is `doing`, and task 11 is set to `done`
- **THEN** task 11 stays in its status and a dialog states it cannot be marked done because it is blocked by task 8 (doing)

#### Scenario: Going to the blocker
- **WHEN** the refusal dialog is shown and the go-to key is pressed
- **THEN** the dialog closes and task 8 is selected

#### Scenario: Unlinking
- **WHEN** the refusal dialog is shown and the unlink key is pressed
- **THEN** the `blocked-by` link from task 11 to task 8 is removed through the same path as `backlog link rm`, and task 11 is unchanged otherwise

### Requirement: Quick capture
Pressing `a` SHALL open a one-line capture input that accepts the same tokens as the web UI's inline draft: `!high`, `!med`, `!medium` and `!low` for priority, `#tag` for a tag, `@name` for the assignee and `>status` for a status among `new`, `todo`, `doing` and `done`; every other word is part of the title. The parsed title, priority, tags, assignee and status SHALL be shown as they are typed. While the title is non-empty, the input SHALL list tasks that `backlog search` would return for the title, in every status including `done` and `declined`, so a duplicate can be noticed before saving; selecting one SHALL open it instead of saving. `Tab` SHALL move to an optional description field. Saving SHALL create the task through the same path as `backlog add`, recording `author: human` and the current git branch and commit, and SHALL select the new task. An empty title SHALL not be saved.

#### Scenario: Capturing with tokens
- **WHEN** `Watcher misses renames #tui !high @anton >todo` is entered and saved
- **THEN** a task titled `Watcher misses renames` is created with tag `tui`, priority `high`, assignee `anton`, status `todo` and author `human`

#### Scenario: Possible duplicates
- **WHEN** the typed title matches the title or description of an existing declined task
- **THEN** that task is listed under the input with its status

#### Scenario: Cancelling capture
- **WHEN** the capture input is cancelled with `Esc`
- **THEN** no task is created

### Requirement: Filtering
Pressing `/` SHALL open a filter input whose query combines, all of which must match: `>status` (one of the five statuses, or `>open` for `new`, `todo` and `doing`), `#tag` (all given tags must be present, case-insensitively), `!priority` (any given priority matches) and `@name` (case-insensitive assignee), with the remaining words matched case-insensitively against title, description and tags as `backlog search` does. The list SHALL update as the query is typed and matches SHALL be highlighted. The count of shown tasks out of the total SHALL be visible. `n` and `N` SHALL move to the next and previous match. `Esc` in the filter input SHALL clear the filter.

#### Scenario: Combined query
- **WHEN** the filter is `>open #webui !high origin`
- **THEN** only tasks in `new`, `todo` or `doing`, tagged `webui`, of high priority, and containing `origin` in their title, description or tags are shown

#### Scenario: Clearing
- **WHEN** a filter is active and `/` then `Esc` is pressed
- **THEN** every task is shown again

### Requirement: Saved views
The user SHALL be able to save the active filter under a name, and recall saved views with `v` followed by the view's number. Saved views SHALL be stored in the user's own configuration directory, never inside `.backlog/` or anywhere else in the repository, so `backlog validate` and version control are unaffected by them.

#### Scenario: Saving and recalling a view
- **WHEN** the filter `>new` is saved as `triage`, the filter is cleared, and `v` then that view's number is pressed
- **THEN** the filter `>new` is applied again

#### Scenario: Repository untouched
- **WHEN** a view is saved
- **THEN** no file is created or changed under the project directory

### Requirement: Editing a task
The TUI SHALL let the user rename a task (`r`), replace its tags (`t`), set or clear its assignee (`@`) and add or remove a typed link (`+`) in place, each through the same validation and hooks as `backlog edit`, `backlog assign` and `backlog link`. Pressing `e` SHALL open a temporary copy of the task's file in the editor named by `$VISUAL` or `$EDITOR`, falling back to a platform default when neither is set. When the editor exits, the edited copy SHALL be parsed; each changed field SHALL be applied through the same path as the matching command, and the task's file SHALL not be touched until then. When the copy does not parse or a change is refused, the TUI SHALL report why and offer to reopen the editor or discard the edit.

#### Scenario: Editing in the editor
- **WHEN** `e` is pressed, the description is changed in the editor and the editor exits
- **THEN** the task's description is updated and its other fields are unchanged

#### Scenario: Invalid edit
- **WHEN** the edited copy's frontmatter no longer parses
- **THEN** the task's file is unchanged, the parse error is shown, and the user can reopen the editor or discard

### Requirement: Deleting a task
Pressing `D` SHALL ask for confirmation naming the task, and on confirmation SHALL delete it through the same path as `backlog rm`. The confirmation SHALL point out that declining keeps the finding searchable.

#### Scenario: Confirmed delete
- **WHEN** `D` is pressed on task 6 and the confirmation is accepted
- **THEN** task 6's file is removed and the task disappears from every view

#### Scenario: Cancelled delete
- **WHEN** `D` is pressed and the confirmation is declined
- **THEN** the task is unchanged

### Requirement: No undo
The TUI SHALL NOT offer an undo command. Every change it makes is a normal write to the task's file with its hooks run, and is reversed only by making the opposite change.

#### Scenario: No undo key
- **WHEN** the help overlay is opened
- **THEN** no undo command is listed

### Requirement: Same rules as the CLI
Every change made from the TUI SHALL go through the same validation, file layout and pre- and post-hooks as the equivalent CLI command, so a change is accepted or refused identically wherever it is made. Immediately before applying a change, the TUI SHALL re-read the task from disk and apply the change to that current content, so an edit made outside the TUI since it was loaded is not overwritten. A change to a task that no longer exists SHALL be refused with a message.

#### Scenario: Pre-hook refusal
- **WHEN** a `pre-set` hook rejects a status change made from the TUI
- **THEN** the task is unchanged and the hook's output is shown as the reason

#### Scenario: Outside edit is kept
- **WHEN** the TUI has task 3 loaded, an agent changes task 3's description with `backlog edit`, and the TUI then changes task 3's priority
- **THEN** task 3 has both the agent's new description and the TUI's new priority

#### Scenario: Task deleted meanwhile
- **WHEN** task 5 is deleted outside the TUI and the TUI then tries to change its status
- **THEN** the change is refused with a message that task 5 no longer exists

### Requirement: Hook output
Output that hooks write while the TUI is in full-screen mode SHALL NOT be written to the terminal directly. It SHALL be shown in the TUI, as a toast for post-hooks and as the refusal reason for a pre-hook that rejects a change. A hook that runs SHALL NOT block navigation of the TUI while it runs.

#### Scenario: Post-hook output
- **WHEN** a `post-add` hook prints a line after a task is captured
- **THEN** that line appears in a toast and the screen is not corrupted

### Requirement: Live reload
While the TUI is open, tasks created, changed, moved or deleted outside it SHALL appear in every view within two seconds without restarting the TUI, keeping the current selection when the selected task still exists. A task created outside the TUI SHALL be announced in a toast.

#### Scenario: Task added by an agent
- **WHEN** `backlog add "New finding"` is run in another terminal while the TUI is open
- **THEN** within two seconds the new task appears in the list and a toast announces it

#### Scenario: Selected task deleted outside
- **WHEN** the selected task is deleted outside the TUI
- **THEN** the selection moves to a neighbouring task

### Requirement: Mouse
Unless started with `--no-mouse`, the TUI SHALL accept the mouse: a click SHALL select the task, sidebar status or picker option under the pointer, a double-click on a task SHALL open its detail, and the wheel SHALL scroll the pane under the pointer. On the board, dragging a card onto another column SHALL apply exactly the status change, validation and hooks that choosing that status from the status picker would: a drop on `declined` SHALL open the decline dialog, and a drop on `done` for a blocked task SHALL be refused with the blocked dialog. In the list, dragging a row onto a row or heading of another status group, or onto a status in the sidebar, SHALL apply the same status change in the same way. A drag released outside any drop target, or on the task's own status, or cancelled with `Esc`, SHALL change nothing. Every mouse action SHALL also be reachable from the keyboard.

#### Scenario: Dragging a card
- **WHEN** a `todo` card is dragged onto the `done` column and released
- **THEN** the task's status is `done` and its file is in `.backlog/tasks/done/`

#### Scenario: Dropping into declined
- **WHEN** a card is dropped on the `declined` column
- **THEN** the decline dialog opens, and the task is declined only once a non-empty reason is confirmed

#### Scenario: Dragging a row in the list
- **WHEN** a `new` row is dragged onto the `doing` group heading, onto a row in the `doing` group, or onto `doing` in the sidebar, and released
- **THEN** the task's status is `doing` and its file is in `.backlog/tasks/doing/`

#### Scenario: Cancelled drag
- **WHEN** a drag is released outside every drop target, on the task's own status, or `Esc` is pressed during it
- **THEN** the task is unchanged

#### Scenario: Click to select
- **WHEN** a task's row in the list is clicked
- **THEN** that task is selected and the preview pane shows it

#### Scenario: Without the mouse
- **WHEN** `backlog tui --no-mouse` is run
- **THEN** no mouse-reporting mode is enabled and the terminal's own text selection works

### Requirement: Help and key bar
Pressing `?` SHALL open an overlay listing every key in every mode, grouped by purpose. No key SHALL have two different meanings within the same mode. Toasts SHALL appear without taking keyboard focus and disappear on their own.

#### Scenario: Help overlay
- **WHEN** `?` is pressed in the list view
- **THEN** an overlay lists every key, and `Esc` closes it

### Requirement: Adapting to the terminal
The layout SHALL adapt to the terminal size: at 140 columns or more it SHALL show the sidebar, list and preview; from 100 to 139 columns the list and preview, with the sidebar toggled by `\`; below 100 columns the list alone, with `Enter` opening the selected task full-screen. Below 80×24 it SHALL show only a notice that the terminal is too small. When `NO_COLOR` is set, the TUI SHALL use no colour and status and priority SHALL remain distinguishable by glyph alone. With `--ascii`, status and priority glyphs SHALL be drawn with ASCII characters only.

#### Scenario: Narrow terminal
- **WHEN** the TUI runs in an 80×24 terminal
- **THEN** only the task list is shown, and `Enter` opens the selected task's detail full-screen

#### Scenario: Resizing
- **WHEN** the terminal is widened from 90 to 150 columns while the TUI is open
- **THEN** the sidebar and preview pane appear without restarting

#### Scenario: No colour
- **WHEN** `NO_COLOR` is set
- **THEN** no colour escape sequences are emitted and each status still has its own glyph
