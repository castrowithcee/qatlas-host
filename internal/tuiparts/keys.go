package tuiparts

import (
	"fmt"
	"slices"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// The actions both interfaces have, on the same keys.
const (
	ActUp           kittui.ActionID = "up"
	ActDown         kittui.ActionID = "down"
	ActLeft         kittui.ActionID = "left"
	ActRight        kittui.ActionID = "right"
	ActFirst        kittui.ActionID = "first"
	ActLast         kittui.ActionID = "last"
	ActPageUp       kittui.ActionID = "pageup"
	ActPageDown     kittui.ActionID = "pagedown"
	ActEnter        kittui.ActionID = "enter"
	ActNext         kittui.ActionID = "next"
	ActPrev         kittui.ActionID = "prev"
	ActToggle       kittui.ActionID = "toggle"
	ActYes          kittui.ActionID = "yes"
	ActNo           kittui.ActionID = "no"
	ActOutline      kittui.ActionID = "help.outline"
	ActStackUpdate  kittui.ActionID = "stackupdate"
	ActDeploy       kittui.ActionID = "deploy"
	ActStackRestart kittui.ActionID = "stackrestart"
	ActRemoveAll    kittui.ActionID = "messages.removeall"
)

// MessagesPage is the page of the key table of the window of the messages, and MessagesScreen its screen in the help.
const (
	MessagesPage   = "window/messages"
	MessagesScreen = "messages"
)

// Act is an own action of the key table.
func Act(id kittui.ActionID, level kittui.KeyLevel, help kittui.TextID, keys ...string) kittui.Action {
	return kittui.Action{ID: id, Level: level, DefaultKeys: keys, Help: help}
}

// Std is the standard action id of the kit with its level and key, under a help text of qhost.
func Std(id kittui.ActionID, help kittui.TextID) kittui.Action {
	for _, a := range kittui.StandardActions() {
		if a.ID == id {
			a.Help = help
			return a
		}
	}
	panic("no standard action " + string(id))
}

// CommonActions are the actions that act everywhere: the standard ones of the kit and the moves.
func CommonActions() []kittui.Action {
	return []kittui.Action{
		Std(kittui.ActionHelp, kittui.TextKeyHelp), Std(kittui.ActionHelpF9, kittui.TextKeyHelp), Std(kittui.ActionActions, kittui.TextKeyActions), Std(kittui.ActionActionsF4, kittui.TextKeyActions), Std(kittui.ActionActionsCtrlSpace, kittui.TextKeyActions), Std(kittui.ActionCommand, kittui.TextKeyCommands),
		Std(kittui.ActionBack, kittui.TextKeyBack),
		Std(kittui.ActionForceQuit, kittui.TextKeyQuit),
		Std(kittui.ActionQuit, kittui.TextKeyQuit),
		Std(kittui.ActionReload, kittui.TextKeyReload),
		kittui.InboxAction(kittui.LevelLetter, "!"),
		Act(ActUp, kittui.LevelMove, kittui.TextKeyUp, "up"),
		Act(ActDown, kittui.LevelMove, kittui.TextKeyDown, "down"),
		Act(ActLeft, kittui.LevelMove, kittui.TextKeyLeft, "left"),
		Act(ActRight, kittui.LevelMove, kittui.TextKeyRight, "right"),
		Act(ActFirst, kittui.LevelMove, kittui.TextKeyFirst, "home"),
		Act(ActLast, kittui.LevelMove, kittui.TextKeyLast, "end"),
		Act(ActPageUp, kittui.LevelMove, kittui.TextKeyPageUp, "pgup"),
		Act(ActPageDown, kittui.LevelMove, kittui.TextKeyPageDown, "pgdown"),
		Act(ActEnter, kittui.LevelMove, kittui.TextKeyEnter, "enter"),
		Std(kittui.ActionSearch, kittui.TextKeySearch), Act(ActOutline, kittui.LevelHelp, kittui.TextHelpOutline, "o"),
	}
}

// ListKeys are the keys of a list.
func ListKeys() kittui.ListKeys {
	return kittui.ListKeys{Up: ActUp, Down: ActDown, PageUp: ActPageUp, PageDown: ActPageDown, First: ActFirst,
		Last: ActLast, Left: ActLeft, Right: ActRight, Enter: ActEnter, Search: kittui.ActionSearch, Back: kittui.ActionBack}
}

// InboxKeys are the keys of the window of the messages.
func InboxKeys() kittui.InboxKeys {
	return kittui.InboxKeys{Back: kittui.ActionBack, Up: ActUp, Down: ActDown, Enter: ActEnter, Remove: kittui.ActionDelete,
		RemoveAll: ActRemoveAll, PageUp: ActPageUp, PageDown: ActPageDown, First: ActFirst, Last: ActLast}
}

// RemoveAllAction is the key of the window of the messages that takes every one out; it acts on MessagesPage only.
func RemoveAllAction() kittui.Action {
	return Act(ActRemoveAll, kittui.LevelLetter, kittui.TextInboxRemoveAll, "A")
}

// HelpKeys are the keys of the help.
func HelpKeys() kittui.HelpKeys {
	return kittui.HelpKeys{Left: ActLeft, Right: ActRight, Up: ActUp, Down: ActDown, PageUp: ActPageUp,
		PageDown: ActPageDown, First: ActFirst, Last: ActLast, Back: kittui.ActionBack, Help: kittui.ActionHelp,
		Outline: ActOutline, Enter: ActEnter, Search: kittui.ActionSearch}
}

// Bar are the main actions of a page as FrameSpec.Bar takes them, the most important first.
func Bar(hints []kittui.Hint) []kittui.BarAction {
	out := make([]kittui.BarAction, len(hints))
	for i, h := range hints {
		out[i] = kittui.BarAction{Action: h.Action, Label: h.Label}
	}
	return out
}

// OverviewKeys are the keys of the action overview.
func OverviewKeys() kittui.ActionOverviewKeys {
	return kittui.ActionOverviewKeys{Up: ActUp, Down: ActDown, PageUp: ActPageUp, PageDown: ActPageDown, First: ActFirst,
		Last: ActLast, Enter: ActEnter, Search: kittui.ActionSearch, Back: kittui.ActionBack, Overview: kittui.ActionActions}
}

// FormKeys are the keys of a form.
func FormKeys() kittui.FormKeys {
	return kittui.FormKeys{Up: ActUp, Down: ActDown, Next: ActNext, Prev: ActPrev, PageUp: ActPageUp,
		PageDown: ActPageDown, Left: ActLeft, Right: ActRight, First: ActFirst, Last: ActLast, Enter: ActEnter,
		Toggle: ActToggle, Save: kittui.ActionSave, Back: kittui.ActionBack}
}

// ScrollHints are the hints of a text that scrolls.
func ScrollHints() []kittui.Hint {
	return []kittui.Hint{
		{Action: ActUp, Label: kittui.TextHelpScroll, Kind: kittui.HintNavigation},
		{Action: ActDown, Label: kittui.TextHelpScroll, Kind: kittui.HintNavigation},
	}
}

// KeepBack makes the way back stay in an action bar that runs short and reports whether hints name it.
func KeepBack(hints []kittui.Hint) bool {
	i := slices.IndexFunc(hints, func(h kittui.Hint) bool { return h.Action == kittui.ActionBack })
	if i >= 0 && hints[i].Kind == kittui.HintNormal {
		hints[i].Kind, hints[i].Priority = kittui.HintAlways, 0
	}
	return i >= 0
}

// ListHints is the key line of a screen that is a list of rows rows: enter opens the marked one.
func ListHints(list *kittui.List, rows int, enter kittui.TextID, common []kittui.Hint) []kittui.Hint {
	if rows == 0 {
		return common
	}
	if list.Searching() {
		return []kittui.Hint{
			{Action: ActEnter, Label: TextFilterKeep},
			{Action: kittui.ActionBack, Label: TextFilterClear},
		}
	}
	hints := []kittui.Hint{
		{Action: ActEnter, Label: enter},
		{Action: kittui.ActionSearch, Label: kittui.TextKeySearch, Priority: 1},
	}
	if list.Query() != "" {
		hints = append(hints, kittui.Hint{Action: kittui.ActionBack, Label: TextFilterClear})
	}
	return append(hints, common...)
}

// ExplainID is the text of the sentence of an action.
func ExplainID(a kittui.ActionID) kittui.TextID { return kittui.TextID("explain." + string(a)) }

// TitleScreen is the screen ID, for the help, of a dialog or form under the title text id.
func TitleScreen(id kittui.TextID) string { return "title:" + string(id) }

// HumanSize writes a size in bytes with a binary unit.
func HumanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	f, suffix := float64(n), ""
	for _, s := range []string{"KiB", "MiB", "GiB", "TiB"} {
		f /= unit
		suffix = s
		if f < unit {
			break
		}
	}
	return fmt.Sprintf("%.1f %s", f, suffix)
}

// NewKeymap is the key table of both interfaces, which also carries their flat look and
// the icons of actionIcons.
func NewKeymap(actions []kittui.Action, charset kittui.CharsetMode) (*kittui.Keymap, error) {
	actions = slices.Clone(actions)
	for i, a := range actions {
		if a.IconName == "" {
			actions[i].IconName = actionIcons[a.ID]
		}
	}
	keys, err := kittui.NewKeymap(actions, charset)
	if err != nil {
		return nil, err
	}
	return keys, keys.SetLook(kittui.FieldsFlat)
}
