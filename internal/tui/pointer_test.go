package tui

import (
	"os"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// pointerModel shows a page with the mouse on and tooltips that come at once.
func pointerModel(t *testing.T, s *savedPrefs) *Model {
	t.Helper()
	m := generalModel(t, s)
	m.profile = kittui.ProfileTrueColor // the test terminal has no colours, so nothing would highlight
	m.restyle()
	m.ptr.Tip.Delay = time.Nanosecond
	m.View()
	return m
}

func move(m *Model, x, y int) tea.Cmd {
	_, cmd := m.Update(tea.MouseMotionMsg{X: x, Y: y})
	return cmd
}

// targetCell is the first cell of the screen whose target meets match.
func targetCell(t *testing.T, m *Model, match func(kittui.MouseResult) bool) (x, y int) {
	t.Helper()
	for y := range m.height {
		for x := range m.width {
			if match(m.mouseMap.Hit(x, y)) {
				return x, y
			}
		}
	}
	t.Fatal("no such target on the screen")
	return 0, 0
}

func helpButton(r kittui.MouseResult) bool { return r.Action == actHelp || r.Action == actHelpF9 }

func TestHoverHighlightsAndTheTooltipNamesEffectAndKey(t *testing.T) {
	m := pointerModel(t, &savedPrefs{})
	before := m.View().Content
	if m.View().MouseMode != tea.MouseModeAllMotion {
		t.Fatal("the terminal reports no motion")
	}
	x, y := targetCell(t, m, helpButton)
	cmd := move(m, x, y)
	hovered := m.View().Content
	if hovered == before || ansi.Strip(hovered) != ansi.Strip(before) {
		t.Fatal("the target under the pointer is not highlighted, or its text changed")
	}
	if cmd == nil {
		t.Fatal("no time for a tooltip")
	}
	m.Update(cmd())
	if shown := ansi.Strip(m.View().Content); shown == ansi.Strip(before) || !strings.Contains(shown, "│ ? ") {
		t.Fatalf("the tooltip names no key:\n%s", shown)
	}
}

func TestAMotionWithinATargetIsNoInputAndBuildsNoScreen(t *testing.T) {
	m := pointerModel(t, &savedPrefs{})
	x, y := targetCell(t, m, helpButton)
	move(m, x, y)
	first := m.View().Content
	m.info("a note") // a screen built again would show it
	m.ptr.Update(tea.MouseMotionMsg{X: x, Y: y})
	if cmd := move(m, x+1, y); cmd != nil {
		t.Fatal("a motion within the target started something")
	}
	if m.View().Content != first {
		t.Fatal("a motion within the target built the screen again")
	}
}

func TestAMotionDoesNotPutOffForgettingSudo(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	forgot := 0
	m := pointerModel(t, &savedPrefs{})
	m.euid, m.now = func() int { return 1000 }, func() time.Time { return now }
	m.sudo.Minutes, m.sudo.Forget = 5, func() error { forgot++; return nil }
	send(m, "down")
	now = now.Add(4 * time.Minute)
	move(m, 1, 1)
	now = now.Add(time.Minute)
	_, cmd := m.Update(sudoIdleMsg{})
	drain(m, cmd)
	if forgot != 1 {
		t.Fatalf("forgot %d times, a motion of the pointer counted as input", forgot)
	}
}

func TestTooltipSwitchAndMouseOff(t *testing.T) {
	s := &savedPrefs{}
	m := pointerModel(t, s)
	send(m, toGeneral...)
	toGeneralField(t, m, "tooltips")
	send(m, "pick:next", "esc", "esc")
	if !m.tips.Off || len(s.calls) != 1 {
		t.Fatalf("off %v after %d saves", m.tips.Off, len(s.calls))
	}
	m.View()
	x, y := targetCell(t, m, helpButton)
	if cmd := move(m, x, y); cmd != nil {
		t.Fatal("a tooltip is on its way although switched off")
	}
	m.tips.Off, m.mouseOn = false, false
	m.Update(tea.WindowSizeMsg{Width: m.width, Height: m.height})
	if mode := m.View().MouseMode; mode != tea.MouseModeNone {
		t.Fatalf("mouse mode %v with the mouse off", mode)
	}
	before := m.View().Content
	if cmd := move(m, x, y); cmd != nil || m.View().Content != before {
		t.Fatal("hover or tooltip with the mouse off")
	}
}

func TestTheTooltipSwitchIsUndoneWhenItCannotBeSaved(t *testing.T) {
	s := &savedPrefs{err: os.ErrPermission}
	m := pointerModel(t, s)
	send(m, toGeneral...)
	toGeneralField(t, m, "tooltips")
	send(m, "pick:next")
	if m.tips.Off {
		t.Fatal("the tooltips are off although the file was not written")
	}
}

// Targets of qhost that are no button say what a click does.
func TestOverviewEntriesHaveATooltip(t *testing.T) {
	m := pointerModel(t, &savedPrefs{})
	send(m, "go:overview")
	m.View()
	x, y := targetCell(t, m, func(r kittui.MouseResult) bool { return r.Item != "" && r.Zone != kittui.ZoneSidebar })
	cmd := move(m, x, y)
	if cmd == nil {
		t.Fatal("no tooltip on an entry of the overview")
	}
	m.Update(cmd())
	if !strings.Contains(ansi.Strip(m.View().Content), "Open this entry  [enter]") {
		t.Fatalf("the tooltip is missing:\n%s", ansi.Strip(m.View().Content))
	}
}

func TestHoverHighlightsTheEntryOfTheOpenContextMenu(t *testing.T) {
	m, _, _, _ := stackRowMenu(t)
	m.profile = kittui.ProfileTrueColor
	m.restyle()
	before := m.View().Content
	x, y := targetCell(t, m, func(r kittui.MouseResult) bool { return r.Handled && r.Item != "" })
	move(m, x, y)
	if m.View().Content == before {
		t.Fatal("no entry of the menu is highlighted")
	}
}
