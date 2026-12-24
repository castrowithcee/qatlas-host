package tui

import (
	"github.com/castrowithcee/qatlas-host/internal/control"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// settingsButtons are the actions of the shown Settings page that work now, most important first, as
// settingsAction runs them; the choice of the instance comes last. The General page has none.
func (m *Model) settingsButtons() []kittui.Hint {
	var out []kittui.Hint
	// The keys that change an instance wait until one is chosen.
	ready := !chooses(m.set.page) || m.instanceChosen()
	switch m.set.page {
	case pageCreds:
		out = m.credsButtons(ready)
	case pageWindow:
		out = m.windowButtons(ready)
	case pageNotify, pageHostNotify:
		out = append(append(m.notifyButtons(ready), m.followHints()...), m.vaultHints()...)
	case pageHooks:
		out = m.hooksButtons()
	case pageStorage:
		out = m.storageHints()
	case pageProfiles:
		out = m.profileHints()
	case pageLimits:
		out = m.limitsButtons()
	}
	if chooses(m.set.page) && m.instances() != nil {
		out = append(out, pageButton(actInstance, textKeyInstance))
	}
	return out
}

func (m *Model) credsButtons(ready bool) []kittui.Hint {
	if !ready {
		return nil
	}
	out := []kittui.Hint{pageButton(actAdd, textKeyAdd)}
	if _, ok := m.selectedCredential(); ok {
		out = append(out, dangerButton(actRemove, textKeyRemove))
	}
	return out
}

func (m *Model) windowButtons(ready bool) []kittui.Hint {
	if !ready {
		return nil
	}
	out := []kittui.Hint{pageButton(actAdd, textKeyWindowOwn)}
	if w, ok := m.windowOf(m.windowTarget()); ok && w.err == nil && w.res.Origin == control.WindowOriginOwn {
		out = append(out, pageButton(actRemove, textKeyWindowReset))
	}
	return out
}

func (m *Model) notifyButtons(ready bool) []kittui.Hint {
	if !ready {
		return nil
	}
	out := []kittui.Hint{pageButton(actAdd, textKeyAdd)}
	if _, ok := m.selectedChannel(); ok {
		out = append(out, pageButton(actEdit, textKeyEdit), pageButton(actTest, textKeyTest),
			dangerButton(actRemove, textKeyRemove))
	}
	return out
}

// hooksButtons is the setup while there is none; the form of the address needs no action once the receiver is set up.
func (m *Model) hooksButtons() []kittui.Hint {
	if !m.set.hooks.loaded || m.set.hooks.err != nil || m.set.hookInfo.SetUp {
		return nil
	}
	return []kittui.Hint{pageButton(actAdd, textKeyHookSetup)}
}
