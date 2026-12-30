package tui

import (
	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// helpPart is what the open help or action overview offers the screen.
type helpPart interface {
	kittui.Modal
	Input() kittui.InputFocus
	Paste(text string) bool
}

// helpPart is the open one of the help and the action overview.
func (m *Model) helpPart() helpPart {
	if m.actionOv != nil {
		return m.actionOv
	}
	return m.help
}

func overviewKeys() kittui.ActionOverviewKeys { return tuiparts.OverviewKeys() }

func (m *Model) openActionOverview() {
	keys := m.pageKeys()
	spec := kittui.ActionOverviewSpec{Keys: overviewKeys(), CloseOutside: true, Hints: m.footerHints()}
	if v := m.msgs.window; v != nil {
		spec.Hints, spec.Screen, spec.Everywhere = v.Hints(), windowRows(v.Hints()), []kittui.ActionID{actHelp}
	} else {
		spec.Screen, spec.Everywhere = m.overviewLists(keys)
		if m.modal == nil {
			spec.Context = kittui.Context{Area: m.tabArea(), Tab: m.activeTab(), Zone: m.focus(), Focus: m.input()}
			spec.Commands = m.settledCommands(spec.Context)
		}
	}
	o, err := kittui.NewActionOverview(spec, keys, m.text)
	if err != nil {
		m.fail(err.Error())
		return
	}
	m.actionOv, m.helpOpen = o, true
}

// helpAnswer runs what the open help or action overview answered. The line of the help to the action overview yields
// its action, which opens the overview. A row of the overview runs as its key does on the screen: msg is the key
// press that chose it, nil for a click.
func (m *Model) helpAnswer(act kittui.ActionID, msg *tea.KeyPressMsg) tea.Cmd {
	if m.actionOv != nil {
		if c, ok := m.actionOv.Command(); ok {
			m.helpOpen, m.actionOv = false, nil
			return m.runCommand(c)
		}
	}
	if act == "" {
		return nil
	}
	overview, chosen := m.actionOv != nil, m.actionOv != nil && m.actionOv.Chosen()
	m.helpOpen, m.actionOv = false, nil
	switch {
	case !overview && act == kittui.ActionActions:
		m.openActionOverview()
	case chosen:
		if msg != nil && m.pageKeys().Is(*msg, act, kittui.InputNavigation) {
			return m.press(*msg)
		}
		return m.actionClick(act)
	}
	return nil
}

// windowRows are the rows of the action overview of a window, whose hints name what acts in it.
func windowRows(hints []kittui.Hint) (rows []kittui.ActionOverviewRow) {
	for _, h := range hints {
		if h.Kind != kittui.HintNavigation && h.Action != actBack {
			rows = append(rows, kittui.ActionOverviewRow{Action: h.Action, Name: h.Label})
		}
	}
	return rows
}
