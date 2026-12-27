package stationtui

import (
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tuitest"
)

func TestHoverMovesNoMoreThanTheHighlight(t *testing.T) {
	p := screens(t)[slices.IndexFunc(screens(t), func(s tuitest.Screen) bool { return s.ID == "control" })].Open(t, english)
	m := p.Model().(*model)
	m.profile = kittui.ProfileTrueColor // the test terminal has no colours, so nothing would highlight
	m.restyle()
	p.Send(tea.WindowSizeMsg{Width: english.Width, Height: english.Height})
	view := func() string { return m.View().Content }
	before := view()
	if m.View().MouseMode != tea.MouseModeAllMotion {
		t.Fatal("the terminal reports no motion")
	}
	row := 0
	for y := range english.Height {
		row = y
		m.Update(tea.MouseMotionMsg{X: 6, Y: y})
		if view() != before {
			break
		}
	}
	if view() == before || ansi.Strip(view()) != ansi.Strip(before) {
		t.Fatal("nothing is highlighted under the pointer, or its text changed")
	}
	hovered := view()
	m.screen = "built again"
	if _, cmd := m.Update(tea.MouseMotionMsg{X: 7, Y: row}); cmd != nil || view() != hovered || m.screen != "built again" {
		t.Fatal("a motion within the target built the screen again")
	}
	m.prefs.MouseEnabled = false
	m.Update(tea.WindowSizeMsg{Width: english.Width, Height: english.Height})
	off := view()
	m.Update(tea.MouseMotionMsg{X: 6, Y: 5})
	if m.View().MouseMode != tea.MouseModeNone || view() != off {
		t.Fatal("hover with the mouse off")
	}
}
