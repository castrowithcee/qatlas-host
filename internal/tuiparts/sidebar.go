package tuiparts

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// Navigations are the navigation forms an interface offers: the sidebar alone.
func Navigations() []string { return []string{uiprefs.NavigationSidebar} }

// RewritePrefs lets a file of an earlier version load without a warning in every interface that reads it: it drops the
// stored navigation, and a start in the settings, which are a window now, becomes the default start.
func RewritePrefs(raw map[string]any) {
	delete(raw, "navigation")
	if start := raw["start"]; start == "settings" || start == "platform" {
		delete(raw, "start")
	}
}

// SidebarAction collapses the sidebar and expands it, on every page. The key b the kit suggests belongs to actions of
// qhost, so it has the sign of the line beside the sidebar.
func SidebarAction() kittui.Action {
	a := kittui.SuggestedActions(map[kittui.ActionID][]string{kittui.ActionSidebar: nil})[0]
	a.DefaultKeys = []string{"|"}
	return a
}

// NewSidebar is the sidebar with the width and the state p holds; remember hears of a change of either.
func NewSidebar(p uiprefs.Prefs, remember func(width int, collapsed bool), keys *kittui.Keymap) (*kittui.Sidebar, error) {
	return kittui.NewSidebar(kittui.SidebarSpec{Width: p.SidebarWidth, Collapsed: p.SidebarCollapsed, Remember: remember,
		Keys: kittui.SidebarKeys{Up: ActUp, Down: ActDown, PageUp: ActPageUp, PageDown: ActPageDown, First: ActFirst, Last: ActLast,
			Left: ActLeft, Right: ActRight, Enter: ActEnter, Back: kittui.ActionBack, Toggle: kittui.ActionSidebar}}, keys)
}

// SidebarHints are the hints of a sidebar that lies over the content and takes every key.
func SidebarHints() []kittui.Hint {
	return []kittui.Hint{{Action: ActEnter, Label: kittui.TextKeyEnter}, {Action: kittui.ActionBack, Label: kittui.TextKeyBack, Kind: kittui.HintAlways}}
}
