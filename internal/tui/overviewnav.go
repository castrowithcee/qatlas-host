package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// syncOverview starts what the overview reads when it becomes the area shown, and keeps the stream of the load
// in line with what shows.
func (m *Model) syncOverview() tea.Cmd {
	var cmds []tea.Cmd
	if show := m.area == areaOverview; show && !m.ov.visible {
		m.readRestorePending()
		cmds = append(cmds, m.readContainers(), m.readHostProposalsOnce(), m.readAlerts(), m.readRevert(), m.showAssess(), m.readSecurityWatch())
		m.ov.visible = true
	} else if !show {
		m.ov.visible = false
	}
	return tea.Batch(append(cmds, m.usageCmd())...)
}

// readHostProposalsOnce reads the proposals of the host service unless a read is under way.
func (m *Model) readHostProposalsOnce() tea.Cmd {
	if m.sys.prop.reading {
		return nil
	}
	return m.readHostProposals()
}

// overviewTick is the part of the periodic refresh that belongs to the overview. The containers come with the
// change of the deploy service while it pushes, the proposals of the host service never do.
func (m *Model) overviewTick() tea.Cmd {
	if m.area == areaInbox {
		return m.readHostProposalsOnce()
	}
	if m.area != areaOverview {
		return nil
	}
	m.readRestorePending()
	if m.pushing() {
		return tea.Batch(m.readHostProposalsOnce(), m.readAlerts(), m.readRevert(), m.readSecurityWatch())
	}
	return tea.Batch(m.readContainers(), m.readHostProposalsOnce(), m.readAlerts(), m.readRevert(), m.readSecurityWatch())
}

// neighbour is the item next to the selected one in the direction (dx, dy), or -1: the nearest row for a vertical
// step, the nearest cell of the same row for a horizontal one, and in both the one closest to the column.
func (s *overviewState) neighbour(dx, dy int) int {
	cur := s.items[s.idx].rect
	best, bestScore := -1, 0
	for i, it := range s.items {
		r := it.rect
		var score int
		switch {
		case dy != 0 && (r.Y-cur.Y)*dy > 0:
			score = abs(r.Y-cur.Y)*10000 + abs(r.X-cur.X)
		case dx != 0 && r.Y == cur.Y && (r.X-cur.X)*dx > 0:
			score = abs(r.X - cur.X)
		default:
			continue
		}
		if best < 0 || score < bestScore {
			best, bestScore = i, score
		}
	}
	return best
}

func abs(n int) int { return max(n, -n) }

// overviewKey is a key on the content of the overview; handled is false for a key it leaves to the screen.
func (m *Model) overviewKey(id kittui.ActionID) (tea.Cmd, bool) {
	s := &m.ov
	if len(s.items) == 0 || id == actBack {
		if id == actUp || id == actBack {
			m.leaveContent()
			return nil, true
		}
		return nil, false
	}
	step := map[kittui.ActionID][2]int{actUp: {0, -1}, actDown: {0, 1}, actLeft: {-1, 0}, actRight: {1, 0}}
	switch to, moves := step[id]; {
	case id == actEnter:
		return m.overviewOpen(), true
	case id == actFirst:
		s.pick(0)
	case id == actLast:
		s.pick(len(s.items) - 1)
	case moves:
		if i := s.neighbour(to[0], to[1]); i >= 0 {
			s.pick(i)
		} else if id == actUp {
			m.leaveContent()
		}
	default:
		return nil, false
	}
	return nil, true
}

// overviewOpen opens what the selected item stands for: the detail of its stack, else its area, which esc leaves
// for the overview again.
func (m *Model) overviewOpen() tea.Cmd {
	it := m.ov.items[m.ov.idx]
	if id, ok := strings.CutPrefix(it.key, "revert:"); ok {
		return m.revertOpen(id)
	}
	if strings.HasPrefix(it.key, heldPrefix) {
		return m.openHeldKey(it.key)
	}
	if it.key == restoreKey {
		return m.resumeRestore()
	}
	if it.stack.name != "" {
		if id, ok := m.stackOf(it.stack.engine, it.stack.name); ok {
			return m.open(id)
		}
	}
	if it.area == areaPlatform {
		return m.openSettings(sectionHost) // the display name
	}
	m.overviewPage(it)
	cmd := m.enter(it.area)
	m.ov.from = it.area
	return cmd
}

// overviewPage chooses the page of the area of it that the item stands for.
func (m *Model) overviewPage(it ovItem) {
	switch {
	case strings.HasPrefix(it.key, unfinishedKey):
		m.sys.page = pageChanges
	case it.key == rebootKey:
		m.sys.page = pageUpdates
	case strings.HasPrefix(it.key, resourcesKey):
		m.sys.page = pageResources
	case strings.HasPrefix(it.key, "card:"+usageKey):
		m.sys.page = pageUsage
		m.showUsageMetric(cardMetric(strings.TrimPrefix(it.key, "card:"+usageKey)))
	case it.key == profileKey:
		m.set.page, m.set.form = pageProfiles, nil
	}
	if it.area == areaSecurity {
		m.sec.page = secAssess
		if strings.HasPrefix(it.key, ovSuspicionKey) || it.key == ovFindingsKey {
			m.sec.page = secAnomalies
		}
	}
	if it.key == backupKey {
		m.bk.page = bkRegular
	}
}

// overviewClick opens the clicked item: no other action acts on an entry of the overview.
func (m *Model) overviewClick(res kittui.MouseResult) tea.Cmd {
	i := slices.IndexFunc(m.ov.items, func(it ovItem) bool { return it.key == res.Item })
	if i < 0 {
		return nil
	}
	m.ov.pick(i)
	m.setZone(kittui.ZoneRows)
	return m.overviewOpen()
}

// keyFromOverview presses a key and, when it is esc that led from the content of the area opened from the overview
// to the sidebar, shows the overview instead, so esc leads back to where the person came from.
func (m *Model) keyFromOverview(msg tea.KeyPressMsg) tea.Cmd {
	from := m.ov.from
	if from == "" || m.area != from {
		return m.key(msg)
	}
	id, ok := m.pageKeys().Match(msg, m.input())
	onNav := m.onSidebar()
	cmd := m.key(msg)
	if ok && id == actBack && !onNav && m.area == from && m.onSidebar() {
		return tea.Batch(cmd, m.enter(areaOverview))
	}
	return cmd
}

// overviewFooter is the key line of the overview, and of every area without one of its own.
func (m *Model) overviewFooter(common []kittui.Hint) []kittui.Hint {
	if m.area != areaOverview || m.focus() != kittui.ZoneRows || len(m.ov.items) == 0 {
		return common
	}
	back := kittui.Hint{Action: actBack, Label: kittui.TextKeyBack, Priority: 1}
	return append([]kittui.Hint{{Action: actEnter, Label: textOvKeyOpen}, back}, common...)
}
