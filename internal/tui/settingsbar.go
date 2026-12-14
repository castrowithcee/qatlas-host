package tui

import (
	"github.com/castrowithcee/qatlas-host/internal/control"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// settingsBarActions are the actions of the shown Settings page that work now, most important first, as
// settingsAction runs them; the choice of the instance comes last. The General page has none.
func (m *Model) settingsBarActions() []kittui.BarAction {
	var bar []kittui.BarAction
	// The keys that change an instance wait until one is chosen.
	ready := !chooses(m.set.page) || m.instanceChosen()
	switch m.set.page {
	case pageCreds:
		bar = m.credsBar(ready)
	case pageWindow:
		bar = m.windowBar(ready)
	case pageNotify, pageHostNotify:
		bar = append(append(m.notifyBar(ready), m.followBar()...), m.vaultBar()...)
	case pageHooks:
		bar = m.hooksBar()
	case pageStorage:
		bar = m.storageBar()
	case pageProfiles:
		bar = m.profileBar()
	}
	if chooses(m.set.page) && m.instances() != nil {
		bar = append(bar, barAction(actInstance, textKeyInstance, kittui.ButtonNormal))
	}
	return bar
}

func barAction(a kittui.ActionID, label kittui.TextID, kind kittui.ButtonKind) kittui.BarAction {
	return kittui.BarAction{Action: a, Label: label, Kind: kind}
}

func (m *Model) credsBar(ready bool) []kittui.BarAction {
	if !ready {
		return nil
	}
	bar := []kittui.BarAction{barAction(actAdd, textKeyAdd, kittui.ButtonNormal)}
	if _, ok := m.selectedCredential(); ok {
		bar = append(bar, barAction(actRemove, textKeyRemove, kittui.ButtonDanger))
	}
	return bar
}

func (m *Model) windowBar(ready bool) []kittui.BarAction {
	if !ready {
		return nil
	}
	bar := []kittui.BarAction{barAction(actAdd, textKeyWindowOwn, kittui.ButtonNormal)}
	if w, ok := m.windowOf(m.windowTarget()); ok && w.err == nil && w.res.Origin == control.WindowOriginOwn {
		bar = append(bar, barAction(actRemove, textKeyWindowReset, kittui.ButtonNormal))
	}
	return bar
}

func (m *Model) notifyBar(ready bool) []kittui.BarAction {
	if !ready {
		return nil
	}
	bar := []kittui.BarAction{barAction(actAdd, textKeyAdd, kittui.ButtonNormal)}
	if _, ok := m.selectedChannel(); ok {
		bar = append(bar, barAction(actEdit, textKeyEdit, kittui.ButtonNormal), barAction(actTest, textKeyTest, kittui.ButtonNormal),
			barAction(actRemove, textKeyRemove, kittui.ButtonDanger))
	}
	return bar
}

// hooksBar is the setup while there is none; the form of the address needs no button once the receiver is set up.
func (m *Model) hooksBar() []kittui.BarAction {
	if !m.set.hooks.loaded || m.set.hooks.err != nil || m.set.hookInfo.SetUp {
		return nil
	}
	return []kittui.BarAction{barAction(actAdd, textKeyHookSetup, kittui.ButtonNormal)}
}
