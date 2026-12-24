package controlview

import (
	"cmp"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/movepreview"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// The stacks of the source are ticked first, then the target is chosen among the other hosts.

// openMoveSelect opens the choice of the stacks of the open host.
func (m *View) openMoveSelect() tea.Cmd {
	h, ok := m.openHostEntry()
	if !ok || m.mover() == nil {
		return nil
	}
	m.showSelect(&moveUI{source: h.Name})
	return nil
}

func (m *View) showSelect(u *moveUI) {
	m.showMove(u, movePageSelect)
	m.buildMoveList()
	// The ticks of before are there again after a step back.
	var ids []kittui.ItemID
	for _, s := range u.ticked {
		ids = append(ids, kittui.ItemID(stackChoiceID(control.StationStack{Name: s.Stack, Engine: s.SourceEngine})))
	}
	if u.list != nil {
		_ = u.list.SetTicked(ids)
	}
}

// hostNamed is the coupled host this station knows as name.
func (m *View) hostNamed(name string) (control.HostEntry, bool) {
	for _, h := range m.entries {
		if h.Name == name {
			return h, true
		}
	}
	return control.HostEntry{}, false
}

// hostRefusal says why h cannot take part in a move, empty when it can.
func (m *View) hostRefusal(h control.HostEntry) string {
	version := ""
	if h.Version.Available {
		version = h.Version.Value
	}
	reason, needs := movepreview.Eligible(h.Role, version)
	return m.hostReason(control.ControlMoveHost{Host: h.Name, Version: version, Reason: reason, NeedsVersion: needs})
}

// refusalCell is hostRefusal short enough for a cell of the list of targets; enter on the row says it in full.
func (m *View) refusalCell(h control.HostEntry) string {
	version := ""
	if h.Version.Available {
		version = h.Version.Value
	}
	switch reason, needs := movepreview.Eligible(h.Role, version); reason {
	case control.MoveHostReadOnly:
		return m.Text().Lookup(textMoveCellReadRole)
	case control.MoveHostTooOld:
		return m.Text().Lookup(textMoveCellTooOld, kittui.Escape(needs))
	}
	return ""
}

// hostReason is a ControlMoveHost.Reason in words, empty for a host that can take part.
func (m *View) hostReason(h control.ControlMoveHost) string {
	t := m.Text()
	switch h.Reason {
	case "":
		return ""
	case control.MoveHostReadOnly:
		return t.Lookup(textMoveReadRole)
	case control.MoveHostTooOld:
		return t.Lookup(textMoveTooOld, kittui.Escape(cmp.Or(h.Version, t.Lookup(textMoveEarlier))), kittui.Escape(h.NeedsVersion))
	case control.MoveHostUnreachable:
		return t.Lookup(textMoveNoAnswerHost, kittui.Escape(cmp.Or(h.Detail, h.Reason)))
	}
	return kittui.Escape(cmp.Or(h.Detail, h.Reason))
}

func (m *View) fillSelect(u *moveUI) error {
	l, err := m.moveList([]kittui.Column{{Title: textColMoveStack}, {Title: textColCtlState},
		{Title: textColMoveEngine, Optional: true}, {Title: textColCtlVersion, Optional: true, Dimmed: true, Flex: true}}, true, textMoveNoStacks)
	if err != nil {
		return err
	}
	u.list, u.stacks = l, map[kittui.ItemID]control.StationStack{}
	h, ok := m.hostNamed(u.source)
	if !ok || !h.Stacks.Available {
		return nil
	}
	var items []kittui.ListItem
	for _, s := range h.Stacks.Value.Stacks {
		id := kittui.ItemID(stackChoiceID(s))
		word, _ := m.stackWord(s.State)
		u.stacks[id] = s
		items = append(items, kittui.ListItem{ID: id, Cells: []string{kittui.Escape(s.Name), word, kittui.Escape(engineTag(s.Engine)), m.stackVersions(s)}})
	}
	return l.SetItems(items)
}

// tickedStacks are the ticked stacks in the order of the list; the target takes each into the engine of the source.
func (u *moveUI) tickedStacks() []control.ControlMoveStack {
	var out []control.ControlMoveStack
	if u.list == nil {
		return nil
	}
	for _, id := range u.list.Ticked() {
		if s, ok := u.stacks[id]; ok {
			out = append(out, control.ControlMoveStack{Stack: s.Name, SourceEngine: s.Engine, TargetEngine: s.Engine})
		}
	}
	return out
}

// chooseTarget goes on from the ticked stacks to the target.
func (m *View) chooseTarget() tea.Cmd {
	u := m.mv
	h, ok := m.hostNamed(u.source)
	ticked := u.tickedStacks()
	switch {
	case !ok:
		m.Warn(m.Text().Lookup(textCtlGone))
	case m.hostRefusal(h) != "":
		m.Warn(m.hostRefusal(h))
	case len(ticked) == 0:
		m.Warn(m.Text().Lookup(textMoveTickOne))
	case len(ticked) > control.MaxMoveStacks:
		m.Warn(m.Text().Lookup(textMoveTooMany, control.MaxMoveStacks))
	default:
		u.ticked = ticked
		m.showTarget(u)
	}
	return nil
}

func (m *View) showTarget(u *moveUI) {
	m.showMove(u, movePageTarget)
	m.buildMoveList()
}

func (m *View) fillTargets(u *moveUI) error {
	t := m.Text()
	ready := t.Lookup(textMoveReady)
	l, err := m.moveList([]kittui.Column{{Title: textColCtlHost}, {Title: textColMoveTakes, Flex: true, Tone: func(cell string) kittui.TextStyle {
		if cell == ready {
			return kittui.StyleOK
		}
		return kittui.StyleWarn
	}}, {Title: textColCtlState, Optional: true}, {Title: textColCtlVersion, Optional: true, Dimmed: true}}, false, textMoveNoTargets)
	if err != nil {
		return err
	}
	u.list, u.hosts = l, map[kittui.ItemID]control.HostEntry{}
	var others []control.HostEntry
	var names []string
	for _, h := range m.entries {
		if h.Name != u.source {
			others, names = append(others, h), append(names, h.Name)
		}
	}
	items := make([]kittui.ListItem, len(others))
	for i, id := range tuiparts.UniqueIDs(names) {
		h := others[i]
		takes, version := m.refusalCell(h), t.Lookup(textNoValue)
		if h.Version.Available {
			version = kittui.Escape(h.Version.Value)
		}
		u.hosts[id] = h
		items[i] = kittui.ListItem{ID: id, Cells: []string{controlHostLabel(h), cmp.Or(takes, ready), m.controlWord(h), version}}
	}
	return l.SetItems(items)
}

// moveHead are the lines above the list of a page.
func (m *View) moveHead(width int) []string {
	t, u := m.Text(), m.mv
	switch u.page {
	case movePageSelect:
		out := m.moveTitle(t.Lookup(textMoveSelectTitle, kittui.Escape(u.source)), width)
		if h, ok := m.hostNamed(u.source); ok && m.hostRefusal(h) != "" {
			return append(m.say(out, detailMargin, kittui.StyleWarn, m.hostRefusal(h), width), "")
		}
		n := len(u.tickedStacks())
		out = m.say(out, detailMargin, kittui.StyleHint, t.Lookup(textMoveSelectNote), width)
		if n > 0 {
			out = m.say(out, detailMargin, kittui.StyleWarn, t.Lookup(textMoveTicked, n), width)
		}
		return append(out, "")
	case movePageTarget:
		out := m.moveTitle(t.Lookup(textMoveTargetTitle, len(u.ticked), kittui.Escape(u.source)), width)
		return append(m.say(out, detailMargin, kittui.StyleHint, t.Lookup(textMoveTargetNote), width), "")
	case pageProfileHosts, pageProfilePick:
		return m.profileHead(width)
	}
	return m.movesHead(width)
}
