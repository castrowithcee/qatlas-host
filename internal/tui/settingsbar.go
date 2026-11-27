package tui

import (
	"github.com/castrowithcee/qatlas-host/internal/control"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// settingsBarActions are the actions of the shown Settings page that work now, most important first, as
// settingsAction runs them; the choice of the instance comes last. The General page has none.
func (m *Model) settingsBarActions() []kittui.BarAction {
	s := m.set
	var bar []kittui.BarAction
	add := func(a kittui.ActionID, label kittui.TextID, kind kittui.ButtonKind) {
		bar = append(bar, kittui.BarAction{Action: a, Label: label, Kind: kind})
	}
	// The keys that change an instance wait until one is chosen.
	ready := !chooses(s.page) || m.instanceChosen()
	switch s.page {
	case pageCreds:
		if ready {
			add(actAdd, textKeyAdd, kittui.ButtonNormal)
			if _, ok := m.selectedCredential(); ok {
				add(actRemove, textKeyRemove, kittui.ButtonDanger)
			}
		}
	case pageWindow:
		add(actEdit, textKeyWindowHost, kittui.ButtonNormal)
		if ready {
			add(actAdd, textKeyWindowOwn, kittui.ButtonNormal)
			if w, ok := m.windowOf(m.windowTarget()); ok && w.err == nil && w.res.Origin == control.WindowOriginOwn {
				add(actRemove, textKeyWindowReset, kittui.ButtonNormal)
			}
		}
	case pageNotify:
		if ready {
			add(actAdd, textKeyAdd, kittui.ButtonNormal)
			if _, ok := m.selectedChannel(); ok {
				add(actTest, textKeyTest, kittui.ButtonNormal)
				add(actRemove, textKeyRemove, kittui.ButtonDanger)
			}
		}
	case pageHooks:
		switch {
		case !s.hooks.loaded || s.hooks.err != nil:
		case s.hookInfo.SetUp:
			add(actEdit, textKeyHookListen, kittui.ButtonNormal)
		default:
			add(actAdd, textKeyHookSetup, kittui.ButtonNormal)
		}
	}
	if chooses(s.page) && m.instances() != nil {
		add(actInstance, textKeyInstance, kittui.ButtonNormal)
	}
	return bar
}
