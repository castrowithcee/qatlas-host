package tui

import (
	"slices"
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// areaOverview is the first area of the tab line and the start screen. It is built of sections, each in a file
// of its own: the load of the host in overviewusage.go, the cards, services, hints and runs in overviewparts.go.
// It reads the data the other areas read, starts no action, and enter on a line only opens where the line belongs.
const areaOverview kittui.AreaID = "overview"

// overviewState holds what the sections of the overview keep between drawings.
type overviewState struct {
	usage ovUsageState
	// visible is set while the overview is the area shown, so the readings it needs start once per visit.
	visible bool
	// key and idx name the selected item; items are those of the last drawing, which the keys move over.
	key   string
	idx   int
	items []ovItem
	// from is the area opened from a card or line; esc leads back from there. Every other change of area clears it.
	from kittui.AreaID
}

// independentView draws the areas that do not wait for the list of stacks.
func (m *Model) independentView(width, height int) (string, bool) {
	switch m.area {
	case areaSystem:
		return m.systemView(width, height), true
	case areaSecurity:
		return m.securityView(width, height), true
	case areaOverview:
		return m.overviewView(width, height), true
	case areaInbox:
		return m.inboxView(width, height), true
	case areaNetwork:
		return m.networkView(width, height), true
	case areaBackups:
		return m.backupsView(width, height), true
	case areaSoftware:
		return m.softwareView(width, height), true
	case areaControl:
		return m.ctl.Draw(width, height), true
	case areaChanges:
		return m.changesPageView(width, height), true
	}
	return "", false
}

// resolve keeps the selection on its item, or on the place it had when the item is gone.
func (s *overviewState) resolve() {
	if len(s.items) == 0 {
		return
	}
	i := slices.IndexFunc(s.items, func(it ovItem) bool { return it.key == s.key })
	if i < 0 {
		i = min(s.idx, len(s.items)-1)
	}
	s.pick(i)
}

func (s *overviewState) pick(i int) { s.key, s.idx = s.items[i].key, i }

// overviewView draws the sections one below the other in width by height cells and registers their items for
// the mouse. The selection shows only while the content has the focus.
func (m *Model) overviewView(width, height int) string {
	d := m.overviewData()
	b := m.overviewLayout(d, width, height, "")
	m.ov.items = b.items
	m.ov.resolve()
	if m.focus() == kittui.ZoneRows && len(b.items) > 0 {
		b = m.overviewLayout(d, width, height, m.ov.key)
	}
	targets := make([]kittui.Target, len(b.items))
	for i, it := range b.items {
		targets[i] = kittui.Target{Rect: it.rect, Zone: kittui.ZoneRows, Item: it.key, Tip: m.keyTip(textTipOpen, actEnter)}
	}
	m.parts = append(m.parts, mousePart{rect: kittui.Rect{Width: width, Height: len(b.lines)}, targets: targets, click: m.overviewClick})
	return strings.Join(b.lines, "\n")
}
