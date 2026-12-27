package stationtui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/controlview"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// menuLeftOut are the hints that act on the station, on the page as a whole or on the focus, not on an entry.
var menuLeftOut = []kittui.ActionID{kittui.ActionBack, kittui.ActionSearch, tuiparts.ActNext, tuiparts.ActPrev,
	kittui.ActionNew, kittui.ActionReload, controlview.ActCtlDevice, actRekey, actPassphrase,
	kittui.ActionLock, kittui.ActionUpdate, actHost, kittui.ActionMenu, kittui.ActionCommand, kittui.ActionHelp, kittui.ActionQuit}

// menuActions are what can be done with the marked entry now: the hints of the page that act on it.
func (m *model) menuActions() []kittui.Hint {
	return slices.DeleteFunc(unique(m.footerHints()), func(h kittui.Hint) bool {
		return h.Kind == kittui.HintNavigation || slices.Contains(menuLeftOut, h.Action)
	})
}

// menuMark marks the entry r asks the menu of, in the list of the station or of the start page.
func (m *model) menuMark(r kittui.MouseResult) bool {
	if m.area != areaControl {
		return false
	}
	ok := false
	if m.phase == phaseOpen {
		ok = m.ctl.MenuEntry(r)
	} else {
		_, ok = m.start.MenuEntry(r)
	}
	if ok {
		m.zone = kittui.ZoneRows
	}
	return ok
}

// openContextMenu marks the entry under the pointer and opens its menu, whose choice runs as the key of it.
func (m *model) openContextMenu(r kittui.MouseResult) tea.Cmd {
	if !m.menuMark(r) {
		return nil
	}
	err := m.windows.OpenContextMenu(kittui.ContextMenuSpec{X: r.X, Y: r.Y,
		Keys:    kittui.ContextMenuKeys{Up: tuiparts.ActUp, Down: tuiparts.ActDown, Enter: tuiparts.ActEnter, Back: kittui.ActionBack},
		Actions: m.menuActions(),
		Acts: func(id kittui.ActionID) bool {
			return m.menuMark(r) && slices.ContainsFunc(m.menuActions(), func(h kittui.Hint) bool { return h.Action == id })
		}}, m.pageKeys(), m.runHint)
	m.failed(err)
	return nil
}

// menuOpen reports whether a context menu stands over the page, whose list keeps its focus under it.
func (m *model) menuOpen() bool {
	_, ok := m.windows.Top().(*kittui.ContextMenu)
	return ok
}
