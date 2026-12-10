package tui

import (
	"cmp"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// areaDetail is the view of one stack, not an area of the tab line: it opens from an area and returns to it, and
// the tab line marks that area meanwhile. Its ID is the screen ID of its help pages.
const areaDetail kittui.AreaID = "detail"

// detailOpenKeys are the actions that open the detail of a stack beyond enter in Stacks, and the one that opens
// a blocked port in the detail.
func detailOpenKeys() []kittui.Action {
	return []kittui.Action{act(actStackDetail, kittui.LevelLetter, textKeyStackDetail, "a"), act(actOpenPort, kittui.LevelLetter, textKeyOpenPort, "P")}
}

// open shows the detail of the stack id, which esc leaves for the area shown now.
func (m *Model) open(id kittui.ItemID) tea.Cmd {
	if id == "" {
		return nil
	}
	if m.area != areaDetail {
		m.detailFrom = m.area
	}
	m.chosen, m.detail.tab = id, tabOverview
	return m.enter(areaDetail)
}

// detailOrigin is the area the detail was opened from.
func (m *Model) detailOrigin() kittui.AreaID { return cmp.Or(m.detailFrom, areaStacks) }

// tabArea is the area the tab line marks: the area of the screen, for the detail that of the screen it was opened
// from.
func (m *Model) tabArea() kittui.AreaID { return m.areaOf(m.area) }

// stackDetailTarget is the stack whose detail the key of actStackDetail opens: in Containers the stack of the
// open container or of the marked container or group, in Runs the stack of the marked run.
func (m *Model) stackDetailTarget() (kittui.ItemID, bool) {
	switch {
	case m.clogShown() || m.modal != nil || m.formShown():
		return "", false
	case m.area == areaContainers:
		g, ok := m.markedGroup()
		if !ok || g.Kind != control.ContainerKindOwn || g.ReadOnly {
			return "", false
		}
		engine := g.Engine
		if len(m.ct.secs) > 0 {
			engine = ctGroupEngine(g)
		}
		return m.stackOf(engine, g.Name)
	case m.area == areaRuns && !m.log.open:
		r, ok := m.selectedRun()
		if !ok {
			return "", false
		}
		return m.stackOf(r.engine, r.stack)
	}
	return "", false
}

// stackOf is the row of the stack name in engine. An empty engine on either side matches any engine, as a
// backend over one service names none; of several such rows the one of the engine itself counts, else none.
func (m *Model) stackOf(engine, name string) (kittui.ItemID, bool) {
	var found []kittui.ItemID
	for id, r := range m.rows {
		switch {
		case r.name != name:
		case r.engine == engine:
			return id, true
		case engine == "" || r.engine == "":
			found = append(found, id)
		}
	}
	if len(found) == 1 {
		return found[0], true
	}
	return "", false
}

// stackDetailKey opens the detail of the stack the marked container or run belongs to; handled is false where
// there is none.
func (m *Model) stackDetailKey() (tea.Cmd, bool) {
	id, ok := m.stackDetailTarget()
	if !ok {
		return nil, false
	}
	return m.open(id), true
}

// stackDetailHints offers the key of actStackDetail where it opens a stack.
func (m *Model) stackDetailHints() []kittui.Hint {
	if _, ok := m.stackDetailTarget(); !ok {
		return nil
	}
	return []kittui.Hint{{Action: actStackDetail, Label: textKeyStackDetail, Priority: 3}}
}
