package stationtui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-host/internal/controlview"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// areas are the main points with the icons of the preference.
func (m *model) areas() []kittui.Area {
	icons := map[string][3]string{uiprefs.IconsUnicode: {"◆", "⌖", "⚙"}, uiprefs.IconsNerdFont: {"\uf0c2", "\uf233", "\uf013"}}[m.prefs.Icons]
	return []kittui.Area{
		{ID: areaControl, Title: controlview.TextArea, Icon: icons[1]},
		{ID: areaPlatform, Title: tuiparts.TextAreaPlatform, Icon: icons[2], Tabs: []kittui.Tab{{ID: "general", Title: textPageGeneral}}},
	}
}

func (m *model) tab() kittui.TabID {
	if m.area == areaPlatform {
		return "general"
	}
	return "control"
}

// workZone is the zone of the content of the page.
func (m *model) workZone() kittui.FocusZone {
	switch {
	case m.area == areaPlatform:
		return kittui.ZoneForm
	case m.phase == phaseOpen && m.ctl.Open():
		return kittui.ZoneDetail
	}
	return kittui.ZoneRows
}

func (m *model) zones() []kittui.FocusZone {
	return []kittui.FocusZone{kittui.ZoneSidebar, m.workZone()}
}

func (m *model) onSidebar() bool { return m.zone == kittui.ZoneSidebar }

// openArea shows an area; the focus stays on the sidebar where it is.
func (m *model) openArea(id kittui.AreaID) {
	side := m.onSidebar()
	if m.area = id; !side {
		m.zone = m.workZone()
	}
}

// pickPlace shows the place a choice of the sidebar or of the menu names and leaves the focus on the sidebar; the zero
// value is none.
func (m *model) pickPlace(c kittui.PathChoice) {
	if c.Area != "" {
		m.openArea(c.Area)
		m.zone = kittui.ZoneSidebar
	}
}

// move is a key that leads from the content back to the sidebar.
func (m *model) move(action kittui.ActionID) {
	switch action {
	case tuiparts.ActUp:
		// Up from the content goes to the cards above it first.
		if m.zone == m.workZone() && m.cards.marks.Current(nil) < 0 && m.cards.marks.Last() {
			return
		}
		m.zone = kittui.ZoneSidebar
	case kittui.ActionBack:
		m.zone = kittui.ZoneSidebar
	}
}

// openMenu puts the menu with all areas and their pages over the screen.
func (m *model) openMenu() {
	if m.pathnav.OpenOverview(m.frameSpec()) {
		m.windows.OpenPathNav(m.pathnav, func(c kittui.PathChoice) tea.Cmd {
			m.pickPlace(c)
			return nil
		})
	}
}

// navHints are the keys that move the focus here.
func (m *model) navHints() []kittui.Hint {
	nav := func(id kittui.ActionID, label kittui.TextID) kittui.Hint {
		return kittui.Hint{Action: id, Label: label, Kind: kittui.HintNavigation}
	}
	hints := []kittui.Hint{nav(tuiparts.ActNext, tuiparts.TextKeyZone)}
	if !m.onSidebar() {
		return append(hints, nav(tuiparts.ActUp, kittui.TextKeyUp))
	}
	return append(hints, nav(tuiparts.ActEnter, kittui.TextKeyEnter))
}

// everywhere are the hints of every page, with the way back off the navigation.
func (m *model) everywhere() []kittui.Hint {
	var hints []kittui.Hint
	if !m.onSidebar() {
		hints = append(hints, kittui.Hint{Action: kittui.ActionBack, Label: kittui.TextKeyBack})
	}
	if m.phase != phaseAbsent {
		hints = append(hints, kittui.Hint{Action: kittui.ActionLock, Label: kittui.TextKeyLock, Priority: 4})
	}
	if m.updateOffered() {
		hints = append(hints, kittui.Hint{Action: kittui.ActionUpdate, Label: textKeyUpdate, Priority: 4})
	}
	if m.OffersHost {
		hints = append(hints, kittui.Hint{Action: actHost, Label: textKeyHost, Priority: 4})
	}
	return append(hints, kittui.Hint{Action: kittui.ActionMenu, Label: kittui.TextKeyMenu, Priority: 4},
		kittui.Hint{Action: kittui.ActionCommand, Label: kittui.TextKeyCommands, Priority: 4},
		kittui.Hint{Action: kittui.ActionHelp, Label: kittui.TextKeyHelp, Kind: kittui.HintAlways},
		kittui.Hint{Action: kittui.ActionQuit, Label: kittui.TextKeyQuit, Kind: kittui.HintAlways})
}

// stationHints are what can be done with the open station itself.
func stationHints() []kittui.Hint {
	return []kittui.Hint{{Action: kittui.ActionNew, Label: controlview.TextKeyPair, Priority: 1},
		{Action: kittui.ActionReload, Label: kittui.TextKeyReload, Priority: 2}, controlview.DeviceHint(),
		{Action: actRekey, Label: controlview.TextKeyRekey, Priority: 3}, {Action: actPassphrase, Label: textKeyPassphrase, Priority: 3}}
}

// mainActions are the actions of the shown page that stand first in the action bar.
func (m *model) mainActions() []kittui.Hint {
	switch {
	case m.area != areaControl || m.phase != phaseOpen || m.ctl.Input() == kittui.InputText:
		return nil
	case m.ctl.Covered():
		return m.ctl.Hints()
	}
	return stationHints()[:1]
}

func (m *model) footerHints() []kittui.Hint {
	switch {
	case m.sidebar.Open(m.width):
		return tuiparts.SidebarHints()
	case m.zone == kittui.ZoneForm:
		return append(m.general.Hints(), m.everywhere()...)
	case m.area == areaPlatform:
		return append(m.navHints(), m.everywhere()...)
	case m.phase != phaseOpen && m.zone == kittui.ZoneRows:
		return append(append([]kittui.Hint{{Action: tuiparts.ActEnter, Label: kittui.TextKeyEnter}}, m.navHints()...), m.everywhere()...)
	case m.phase != phaseOpen:
		return append(m.navHints(), m.everywhere()...)
	case m.onSidebar():
		return slices.Concat(stationHints(), m.navHints(), m.everywhere())
	case m.ctl.Open():
		return slices.Concat(m.ctl.Footer([]kittui.Hint{{Action: kittui.ActionReload, Label: kittui.TextKeyReload}}), m.ctl.Hints(), m.navHints()[:1], m.everywhere())
	case m.ctl.Input() == kittui.InputText:
		return m.ctl.Footer(nil)
	}
	return slices.Concat(m.ctl.Hints(), m.ctl.Footer(stationHints()), m.navHints(), m.everywhere())
}

func (m *model) frame() *kittui.Frame { return kittui.NewFrame(m.pageKeys(), m.text) }

func (m *model) frameSpec() kittui.FrameSpec {
	icons := map[string]string{uiprefs.IconsUnicode: "◆", uiprefs.IconsNerdFont: "\uf0c2"}
	spec := kittui.FrameSpec{Width: m.width, Height: m.height, FooterRows: m.prefs.FooterRows, StatusBar: m.prefs.StatusBar, Product: tuiparts.ProductName, Icon: icons[m.prefs.Icons],
		Areas: m.areas(), ActiveArea: m.area, ActiveTab: m.tab(), Nav: kittui.NavSidebar, Sidebar: m.sidebar, Focus: m.zone, Input: m.input(),
		Version: m.headerVersion(), Toast: m.msgs.Toast(), Now: m.now(),
		Bar: tuiparts.Bar(m.mainActions()), Footer: unique(m.cardHints(m.footerHints()))}
	if mark, ok := m.msgs.Inbox.Mark(m.text); ok {
		spec.Status = append(spec.Status, mark)
	}
	if m.busy != "" {
		word := m.text.Lookup(m.busy)
		spec.Status = append(spec.Status, kittui.StatusMark{Kind: kittui.StatusBusy, Text: word, Short: []string{word}})
	}
	return spec
}

// unique keeps the first hint of every action, and the way back at every width.
func unique(hints []kittui.Hint) []kittui.Hint {
	var out []kittui.Hint
	for _, h := range hints {
		if !slices.ContainsFunc(out, func(o kittui.Hint) bool { return o.Action == h.Action }) {
			out = append(out, h)
		}
	}
	tuiparts.KeepBack(out)
	return out
}

// workspace draws the page into the room and leaves its targets in m.body.
func (m *model) workspace(room kittui.Rect) string {
	m.body, m.wheel = nil, nil
	m.cards.marks.Reset(0)
	inside := !m.onSidebar() && (!m.windows.Active() || m.menuOpen())
	m.start.SetFocused(inside)
	m.ctl.SetFocused(inside)
	m.general.SetFocused(inside)
	switch {
	case m.area == areaPlatform:
		view, targets := m.general.View(m.styles, room.Width, room.Height)
		m.body, m.wheel = targets, m.general.Wheel
		return view
	case m.phase == phaseOpen:
		return m.ctl.Draw(room.Width, room.Height)
	}
	return m.drawStart(room.Width, room.Height)
}

// refresh draws the screen once and keeps its targets. Under an open window only that window takes a click.
func (m *model) refresh() {
	if m.width < minWidth || m.height < minHeight {
		lines := []string{m.styles.Render(kittui.StyleTitle, m.text.Lookup(kittui.TextResizeTitle)), m.text.Lookup(kittui.TextResizeNeed, minWidth, minHeight),
			m.text.Lookup(kittui.TextResizeHave, m.width, m.height)}
		for i, l := range lines {
			lines[i] = kittui.Clip(l, m.width)
		}
		m.screen, m.mouse = joined(m.height, lines), nil
		m.ptr.Frame(m.styles, m.screen, nil, kittui.TooltipSpec{})
		return
	}
	m.styles = tuiparts.WithIcons(m.styles, &m.icons, m.prefs)
	frame := m.frame()
	spec := m.frameSpec()
	room := frame.Workspace(spec)
	spec.Workspace = m.workspace(room)
	view, targets := m.windows.Draw(m.styles, frame, spec)
	if m.windows.Active() {
		// A dialog in the workspace names its scroll keys in the footer only once it was drawn.
		view, targets = m.windows.Draw(m.styles, frame, spec)
	} else {
		targets = append(targets, kittui.OffsetTargets(m.body, room.X, room.Y)...)
	}
	m.screen = tuiparts.PlaceIcons(m.icons, m.styles, m.styles.Paint(view, m.width, m.height), m.width)
	m.clicks.NoRightClick = !m.prefs.RightClick
	m.mouse = kittui.NewMouseMap(targets, m.prefs.MouseEnabled && m.input() != kittui.InputKeyCapture, &m.clicks)
	m.ptr.Tip.Off = m.Tooltips.Off
	m.ptr.Frame(m.styles, m.screen, m.mouse, kittui.TooltipSpec{Keys: m.pageKeys(), Input: m.input(), Text: m.text, Width: m.width, Height: m.height})
}

func (m *model) View() tea.View {
	v := tea.NewView(m.ptr.Screen())
	v.AltScreen = true
	if m.prefs.MouseEnabled {
		v.MouseMode = m.ptr.Hover.MouseMode()
	}
	return v
}

// joined are blocks of lines cut to height.
func joined(height int, blocks ...[]string) string {
	lines := slices.Concat(blocks...)
	return strings.Join(lines[:min(len(lines), max(height, 0))], "\n")
}
