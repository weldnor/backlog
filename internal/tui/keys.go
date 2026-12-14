package tui

// The keymap is the one table of every key the TUI answers to: Update looks
// actions up in it, and the key bar and the help overlay are rendered from
// it, so a key cannot do one thing and be documented as another. There is
// deliberately no undo: a change is reversed by making the opposite change.

type mode string

const (
	modeList     mode = "list"
	modeBoard    mode = "board"
	modeDetail   mode = "detail"
	modeStatus   mode = "status picker"
	modePriority mode = "priority picker"
	modeDecline  mode = "decline"
	modeBlocked  mode = "blocked"
	modeConfirm  mode = "delete"
	modeInput    mode = "input"
	modeCapture  mode = "capture"
	modeFilter   mode = "filter"
	modeSaveView mode = "save view"
	modeViewPick mode = "saved view"
	modeEditErr  mode = "edit failed"
	modeHelp     mode = "help"
	modeStats    mode = "stats"
)

type action string

const (
	actDown       action = "down"
	actUp         action = "up"
	actTop        action = "top"
	actBottom     action = "bottom"
	actPageDown   action = "page-down"
	actPageUp     action = "page-up"
	actOpen       action = "open"
	actBack       action = "back"
	actToggleView action = "toggle-view"
	actSidebar    action = "sidebar"
	actSideNext   action = "sidebar-next"
	actSidePrev   action = "sidebar-prev"
	actColLeft    action = "column-left"
	actColRight   action = "column-right"
	actMoveLeft   action = "move-left"
	actMoveRight  action = "move-right"

	actAdd      action = "add"
	actStatus   action = "status"
	actPriority action = "priority"
	actEditor   action = "editor"
	actRename   action = "rename"
	actTags     action = "tags"
	actAssign   action = "assign"
	actLink     action = "link"
	actDelete   action = "delete"
	actCopyID   action = "copy-id"
	actCopyPath action = "copy-path"
	actOpenFile action = "open-file"

	actFilter    action = "filter"
	actNextMatch action = "next-match"
	actPrevMatch action = "prev-match"
	actViews     action = "views"
	actSort      action = "sort"
	actFold      action = "fold"
	actValidate  action = "validate"
	actStats     action = "stats"
	actHelp      action = "help"
	actQuit      action = "quit"

	actPick1 action = "pick-1"
	actPick2 action = "pick-2"
	actPick3 action = "pick-3"
	actPick4 action = "pick-4"
	actPick5 action = "pick-5"
	actPick6 action = "pick-6"
	actPick7 action = "pick-7"
	actPick8 action = "pick-8"
	actPick9 action = "pick-9"
	actHigh  action = "high"
	actMed   action = "medium"
	actLow   action = "low"

	actConfirm  action = "confirm"
	actCancel   action = "cancel"
	actGoTo     action = "go-to"
	actUnlink   action = "unlink"
	actNextItem action = "next-item"
	actPrevItem action = "prev-item"
	actField    action = "field"
	actIntoList action = "into-list"
	actInEditor action = "in-editor"
	actSave     action = "save-view"
	actReopen   action = "reopen"
	actDiscard  action = "discard"
)

type binding struct {
	keys   []string
	label  string // the key as shown; empty means keys joined with "/"
	action action
	help   string
	group  string
	bar    bool // shown in the key bar
}

const (
	grpNav    = "Navigate"
	grpTask   = "Change the task"
	grpView   = "Views and filter"
	grpDialog = "In this dialog"
)

var navBindings = []binding{
	{keys: []string{"j", "down"}, label: "j/k", action: actDown, help: "next task", group: grpNav, bar: true},
	{keys: []string{"k", "up"}, action: actUp, help: "previous task", group: grpNav},
	{keys: []string{"g", "home"}, label: "g/G", action: actTop, help: "first task", group: grpNav},
	{keys: []string{"G", "end"}, action: actBottom, help: "last task", group: grpNav},
	{keys: []string{"ctrl+d", "pgdown"}, label: "ctrl+d/u", action: actPageDown, help: "half a page down", group: grpNav},
	{keys: []string{"ctrl+u", "pgup"}, action: actPageUp, help: "half a page up", group: grpNav},
	{keys: []string{"enter"}, label: "⏎", action: actOpen, help: "open the task full-screen", group: grpNav, bar: true},
	{keys: []string{"tab"}, action: actToggleView, help: "switch between list and board", group: grpNav, bar: true},
}

var taskBindings = []binding{
	{keys: []string{"a"}, action: actAdd, help: "capture a new task", group: grpTask, bar: true},
	{keys: []string{"s"}, action: actStatus, help: "set status", group: grpTask, bar: true},
	{keys: []string{"p"}, action: actPriority, help: "set priority", group: grpTask, bar: true},
	{keys: []string{"e"}, action: actEditor, help: "edit in $VISUAL / $EDITOR", group: grpTask, bar: true},
	{keys: []string{"r"}, action: actRename, help: "rename", group: grpTask},
	{keys: []string{"t"}, action: actTags, help: "replace tags", group: grpTask},
	{keys: []string{"@"}, action: actAssign, help: "assign, or clear the assignee", group: grpTask},
	{keys: []string{"+"}, action: actLink, help: "add or remove a link", group: grpTask},
	{keys: []string{"D"}, action: actDelete, help: "delete (declining keeps it searchable)", group: grpTask},
	{keys: []string{"y"}, action: actCopyID, help: "copy the id", group: grpTask},
	{keys: []string{"Y"}, action: actCopyPath, help: "copy the file path", group: grpTask},
	{keys: []string{"o"}, action: actOpenFile, help: "open the task's first file", group: grpTask},
}

var globalBindings = []binding{
	{keys: []string{"/"}, action: actFilter, help: "filter", group: grpView, bar: true},
	{keys: []string{"n"}, label: "n/N", action: actNextMatch, help: "next match", group: grpView},
	{keys: []string{"N"}, action: actPrevMatch, help: "previous match", group: grpView},
	{keys: []string{"v"}, label: "v1-9", action: actViews, help: "recall a saved view", group: grpView},
	{keys: []string{"S"}, action: actSort, help: "sort by priority or by age", group: grpView},
	{keys: []string{"z"}, action: actFold, help: "fold or unfold done and declined", group: grpView},
	{keys: []string{"!"}, action: actValidate, help: "run validate", group: grpView},
	{keys: []string{"i"}, action: actStats, help: "stats", group: grpView},
	{keys: []string{"?"}, action: actHelp, help: "help", group: grpView, bar: true},
	{keys: []string{"q", "ctrl+c"}, label: "q", action: actQuit, help: "quit", group: grpView, bar: true},
	{keys: []string{"esc"}, action: actQuit, help: "quit", group: grpView},
}

func concat(lists ...[]binding) []binding {
	var out []binding
	for _, l := range lists {
		out = append(out, l...)
	}
	return out
}

func dialog(bs ...binding) []binding {
	for i := range bs {
		bs[i].group = grpDialog
		bs[i].bar = true
	}
	return bs
}

func pickBinding(n int, help string) binding {
	k := string(rune('0' + n))
	return binding{keys: []string{k}, action: action("pick-" + k), help: help}
}

var esc = binding{keys: []string{"esc"}, action: actCancel, help: "cancel"}

var keymap = map[mode][]binding{
	modeList: concat(navBindings, []binding{
		{keys: []string{"\\"}, action: actSidebar, help: "show or hide the sidebar", group: grpNav},
		{keys: []string{"]"}, label: "[/]", action: actSideNext, help: "narrow to the next status in the sidebar", group: grpNav},
		{keys: []string{"["}, action: actSidePrev, help: "narrow to the previous status in the sidebar", group: grpNav},
	}, taskBindings, globalBindings),
	modeBoard: concat(navBindings, []binding{
		{keys: []string{"h", "left"}, label: "h/l", action: actColLeft, help: "previous column", group: grpNav, bar: true},
		{keys: []string{"l", "right"}, action: actColRight, help: "next column", group: grpNav},
		{keys: []string{"H", "shift+left"}, label: "H/L", action: actMoveLeft, help: "move the card to the previous column", group: grpNav, bar: true},
		{keys: []string{"L", "shift+right"}, action: actMoveRight, help: "move the card to the next column", group: grpNav},
	}, taskBindings, globalBindings),
	modeDetail: concat([]binding{
		{keys: []string{"j", "down"}, label: "j/k", action: actDown, help: "scroll down", group: grpNav, bar: true},
		{keys: []string{"k", "up"}, action: actUp, help: "scroll up", group: grpNav},
		{keys: []string{"esc", "backspace"}, label: "esc", action: actBack, help: "back to the list", group: grpNav, bar: true},
	}, taskBindings, []binding{
		{keys: []string{"?"}, action: actHelp, help: "help", group: grpView, bar: true},
		{keys: []string{"q", "ctrl+c"}, label: "q", action: actQuit, help: "quit", group: grpView, bar: true},
	}),
	modeStatus: dialog(
		pickBinding(1, "new"), pickBinding(2, "todo"), pickBinding(3, "doing"),
		pickBinding(4, "done"), pickBinding(5, "declined (asks for a reason)"), esc,
	),
	modePriority: dialog(
		binding{keys: []string{"h"}, action: actHigh, help: "high"},
		binding{keys: []string{"m"}, action: actMed, help: "medium"},
		binding{keys: []string{"l"}, action: actLow, help: "low"},
		esc,
	),
	modeDecline: dialog(
		binding{keys: []string{"enter"}, label: "⏎", action: actConfirm, help: "decline (needs a reason)"},
		esc,
	),
	modeBlocked: dialog(
		binding{keys: []string{"g"}, action: actGoTo, help: "go to the blocker"},
		binding{keys: []string{"x"}, action: actUnlink, help: "remove the blocked-by link"},
		binding{keys: []string{"j", "down"}, label: "j/k", action: actNextItem, help: "choose a blocker"},
		binding{keys: []string{"k", "up"}, action: actPrevItem, help: "choose a blocker"},
		binding{keys: []string{"esc"}, action: actCancel, help: "keep as is"},
	),
	modeConfirm: dialog(
		binding{keys: []string{"y"}, action: actConfirm, help: "delete"},
		binding{keys: []string{"n", "esc"}, label: "n/esc", action: actCancel, help: "keep it"},
	),
	modeInput: dialog(
		binding{keys: []string{"enter"}, label: "⏎", action: actConfirm, help: "apply"},
		esc,
	),
	modeCapture: dialog(
		binding{keys: []string{"enter"}, label: "⏎", action: actConfirm, help: "save, or open the chosen similar task"},
		binding{keys: []string{"tab"}, action: actField, help: "switch between line and description"},
		binding{keys: []string{"down"}, label: "↓/↑", action: actIntoList, help: "choose a similar task"},
		binding{keys: []string{"up"}, action: actPrevItem, help: "back up the similar tasks"},
		binding{keys: []string{"ctrl+e"}, action: actInEditor, help: "write the description in $EDITOR"},
		esc,
	),
	modeFilter: dialog(
		binding{keys: []string{"enter"}, label: "⏎", action: actConfirm, help: "keep the filter"},
		binding{keys: []string{"ctrl+s"}, action: actSave, help: "save as a view"},
		binding{keys: []string{"esc"}, action: actCancel, help: "clear the filter"},
	),
	modeSaveView: dialog(
		binding{keys: []string{"enter"}, label: "⏎", action: actConfirm, help: "save the view under this name"},
		esc,
	),
	modeViewPick: dialog(
		pickBinding(1, "view 1"), pickBinding(2, "view 2"), pickBinding(3, "view 3"),
		pickBinding(4, "view 4"), pickBinding(5, "view 5"), pickBinding(6, "view 6"),
		pickBinding(7, "view 7"), pickBinding(8, "view 8"), pickBinding(9, "view 9"),
		esc,
	),
	modeEditErr: dialog(
		binding{keys: []string{"r"}, action: actReopen, help: "reopen the editor"},
		binding{keys: []string{"d", "esc"}, label: "d/esc", action: actDiscard, help: "discard the edit"},
	),
	modeHelp: dialog(
		binding{keys: []string{"j", "down"}, label: "j/k", action: actDown, help: "scroll"},
		binding{keys: []string{"k", "up"}, action: actUp, help: "scroll"},
		binding{keys: []string{"esc", "?", "q"}, label: "esc", action: actCancel, help: "close"},
	),
	modeStats: dialog(
		binding{keys: []string{"esc", "i", "q"}, label: "esc", action: actCancel, help: "close"},
	),
}

// helpModes is the order modes appear in the help overlay.
var helpModes = []mode{modeList, modeBoard, modeDetail, modeStatus, modePriority, modeDecline, modeBlocked,
	modeConfirm, modeInput, modeCapture, modeFilter, modeSaveView, modeViewPick, modeEditErr, modeHelp, modeStats}

// lookup finds the action key is bound to in m.
func lookup(m mode, key string) (action, bool) {
	for _, b := range keymap[m] {
		for _, k := range b.keys {
			if k == key {
				return b.action, true
			}
		}
	}
	return "", false
}

func (b binding) shown() string {
	if b.label != "" {
		return b.label
	}
	s := b.keys[0]
	for _, k := range b.keys[1:] {
		s += "/" + k
	}
	return s
}
