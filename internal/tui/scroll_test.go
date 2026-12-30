package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// offsetOf is the first shown line of the text that keeps its position in at.
func offsetOf(m *Model, at **kittui.ScrollArea) int { return m.scrollArea(at).Offset() }

// barShown reports whether the screen shows the thumb of a scroll bar.
func barShown(m *Model) bool {
	return strings.Contains(ansi.Strip(m.render()), m.styles.Glyph(kittui.GlyphScrollThumb))
}

func TestDraggingTheScrollBarScrollsTheDetail(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, wheelRows)
	m.mouseOn = true
	send(m, "enter", "end")
	m.render()
	end := offsetOf(m, &m.detail.scroll)
	send(m, "home")
	x, y := wideWidth-1, m.frame().Workspace(m.styles, m.frameSpec()).Y
	for _, msg := range []tea.Msg{
		tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft},
		tea.MouseMotionMsg{X: x, Y: wheelRows, Button: tea.MouseLeft},
		tea.MouseReleaseMsg{X: x, Y: wheelRows, Button: tea.MouseLeft},
	} {
		_, cmd := m.Update(msg)
		drain(m, cmd)
		m.render()
	}
	if top := offsetOf(m, &m.detail.scroll); top != end || end == 0 {
		t.Fatalf("dragged to %d, the end is %d", top, end)
	}
}

func TestATextThatJustFitsHasNoScrollBar(t *testing.T) {
	open := func(height int) *Model {
		m := newTestModel(t, i18n.English, demoBackend(), wideWidth, height)
		send(m, "enter")
		return m
	}
	height := wheelRows
	for ; barShown(open(height)); height++ {
		if height > 500 {
			t.Fatal("the detail never fits")
		}
	}
	m := open(height)
	screen := m.render()
	send(m, "pgdown", "end") // down would mark a version
	if m.render() != screen || offsetOf(m, &m.detail.scroll) != 0 {
		t.Fatalf("a text that fits scrolls:\n%s", m.render())
	}
	if m = open(height - 1); !barShown(m) {
		t.Fatalf("one line less has no scroll bar:\n%s", m.render())
	}
}

func TestTheFoldTakesAClickAfterScrolling(t *testing.T) {
	m := proposalOpen(t, kindsBackend(), true, kindSettingsRow)
	m.mouseOn = true
	m.Update(tea.WindowSizeMsg{Width: wideWidth, Height: 16})
	m.render()
	for offsetOf(m, &m.pv.scroll) == 0 || !strings.Contains(m.render(), "Proposed, full content") {
		before := m.render()
		if send(m, "down"); m.render() == before {
			t.Fatalf("the fold is never in sight of a scrolled view:\n%s", before)
		}
	}
	clickOn(t, m, "Proposed, full content")
	send(m, "end")
	contains(t, m, "stack: demo")
}
