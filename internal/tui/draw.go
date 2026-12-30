package tui

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

func (m *Model) frameSpec() kittui.FrameSpec {
	spec := kittui.FrameSpec{
		Width: m.width, Height: m.height, Product: tuiparts.ProductName, Icon: logoFor(m.prefs.Icons), Status: m.marks(),
		Areas: m.frameAreas(), Nav: kittui.NavSidebar, Sidebar: m.sidebar, ActiveArea: m.tabArea(), ActiveTab: m.activeTab(), ActiveSection: m.activeSection(), Focus: m.focus(), Input: m.input(),
		Version: m.headerVersion(), Bar: tuiparts.Bar(m.pageButtons()), Footer: append(m.footerHints(), m.helpHint()),
		Usage: m.usage.values, UsageAction: m.usageBarAction(), FooterRows: m.prefs.FooterRows, StatusTop: m.prefs.StatusTop,
	}
	if m.doctorConfirming() {
		spec.Footer = nil // the question shows its own keys
	}
	return spec
}

// render draws the whole screen in the size of the terminal.
func (m *Model) render() string {
	m.mouseMap, m.mouseParts, m.shown = nil, nil, nil
	if m.width <= 0 || m.height <= 0 {
		return ""
	}
	if m.width < minWidth || m.height < minHeight {
		return m.styles.Paint(m.resizeView(), m.width, m.height)
	}
	m.styles = m.icons.WithIcons(m.styles, m.prefs)
	var room kittui.Rect
	spec := onPage(m, func() kittui.FrameSpec {
		spec := m.frameSpec()
		room = m.frame().Workspace(m.styles, spec)
		spec.Workspace = m.workspace(room.Width, room.Height)
		return spec
	})
	view, targets, windows := m.drawScreen(spec)
	switch {
	case windows:
	case m.modal != nil:
		// Nothing of the screen beneath takes a click while a sheet is open.
		targets = m.sheetTargets(targets, room)
	default:
		// The parts lie on top of the frame; the map puts elements above zones whatever their order.
		pt, parts := m.partTargets(room)
		targets, m.mouseParts = append(targets, pt...), parts
	}
	m.setMouse(targets)
	view, m.shown = m.icons.Place(m.prefs, m.styles, m.styles.Paint(view, m.width, m.height), m.width, m.height)
	return view
}
