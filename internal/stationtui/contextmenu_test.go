package stationtui

import (
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tuitest"
)

// listScreens are the pages of TestScreens that show a list with an entry.
var listScreens = []string{"start", "start/locked", "control", "control/group", "control/moves", "control/moveselect", "control/movetarget",
	"control/profilehosts", "control/profilepick"}

// rightClickRows right-clicks down the screen until a context menu opens, and reports whether one did.
func rightClickRows(p *tuitest.Program) (x, y int, opened bool) {
	x = kittui.SidebarDefaultWidth + 6 // in the content, right of the sidebar
	for y := 0; y < english.Height; y++ {
		p.Send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseRight})
		if p.Model().(*model).menuOpen() {
			return x, y, true
		}
	}
	return 0, 0, false
}

func TestContextMenuOnEveryList(t *testing.T) {
	seen := 0
	for _, s := range screens(t) {
		if s.Window {
			continue
		}
		t.Run(s.ID, func(t *testing.T) {
			_, _, opened := rightClickRows(s.Open(t, english))
			want := slices.Contains(listScreens, s.ID)
			if want {
				seen++
			}
			if opened != want {
				t.Fatalf("menu opened %v, want %v", opened, want)
			}
		})
	}
	if seen != len(listScreens) {
		t.Fatalf("%d of %d screens with a list are screens of TestScreens", seen, len(listScreens))
	}
}

func controlPage(t *testing.T) (p *tuitest.Program, x, y int) {
	t.Helper()
	i := slices.IndexFunc(screens(t), func(s tuitest.Screen) bool { return s.ID == "control" })
	p = screens(t)[i].Open(t, english)
	x, y, opened := rightClickRows(p)
	if !opened {
		t.Fatal("no menu")
	}
	return p, x, y
}

func TestContextMenuRunsTheActionOfTheEntry(t *testing.T) {
	p, _, _ := controlPage(t)
	m := p.Model().(*model)
	menu := m.windows.Top().(*kittui.ContextMenu)
	for _, id := range menu.Actions() {
		if slices.Contains(menuLeftOut, id) {
			t.Errorf("%s acts on no host", id)
		}
	}
	p.Press("enter")
	if m.menuOpen() || !m.ctl.Open() {
		t.Fatalf("enter did not open the host:\n%s", m.screen)
	}
}

func TestContextMenuSwitches(t *testing.T) {
	p, x, y := controlPage(t)
	m := p.Model().(*model)
	p.Press("esc")
	alt := tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft, Mod: tea.ModAlt}
	right := tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseRight}
	m.prefs.RightClick = false
	p.Send(tea.WindowSizeMsg{Width: english.Width, Height: english.Height})
	p.Send(right)
	if m.menuOpen() {
		t.Fatal("the right button opened the menu while it is switched off")
	}
	p.Send(alt)
	if !m.menuOpen() {
		t.Fatal("alt with a click opened no menu")
	}
	p.Press("esc")
	m.prefs.RightClick, m.prefs.MouseEnabled = true, false
	p.Send(tea.WindowSizeMsg{Width: english.Width, Height: english.Height})
	p.Send(right)
	p.Send(alt)
	if m.menuOpen() {
		t.Fatal("a menu opened with the mouse off")
	}
}
