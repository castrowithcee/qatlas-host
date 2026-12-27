package tui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tuitest"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// menuExceptions are the screens with a list whose entries have no action, so no menu opens there, with the reason.
var menuExceptions = map[string]string{
	"deployment/changes/progress": "the groups of a commit only show how each went, no action acts on one",
}

func rightClick(m *Model, x, y int) {
	m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseRight})
	m.render()
}

func TestContextMenuOnEveryList(t *testing.T) {
	screenRunSetup(t)
	env := tuitest.Env{Width: 120, Height: 40, Language: i18n.English}
	listed := 0
	// The Control area is shown only while it is switched on.
	cases := append(screenCases(), screenCase{id: "control/control", open: controlOpen(demoMoveHosts)})
	for _, c := range cases {
		t.Run(c.id, func(t *testing.T) {
			m := c.openModel(t, env)
			for _, p := range m.mouseParts {
				if p.list == nil && p.files == nil {
					continue
				}
				i := slices.IndexFunc(p.targets, func(tg kittui.Target) bool { return tg.Menu })
				if i < 0 {
					if p.list != nil {
						if id, ok := p.list.Selected(); ok {
							t.Errorf("the list with entry %q has no context menu", id)
						}
					}
					continue
				}
				listed++
				t.Log("list")
				tg := p.targets[i]
				rightClick(m, p.rect.X+tg.Rect.X+1, p.rect.Y+tg.Rect.Y)
				_, excepted := menuExceptions[c.id]
				if (m.win.menu != nil) == excepted {
					t.Errorf("menu open %v, excepted %v", m.win.menu != nil, excepted)
				}
				break
			}
		})
	}
	if listed == 0 {
		t.Fatal("no screen with a list was checked")
	}
}

// A list without an entry in the screen cases is not reached by the test above, so every list and file browser the
// interfaces build asks for the menu where it is built.
func TestEveryListAsksForTheContextMenu(t *testing.T) {
	var files []string
	for _, dir := range []string{".", "../controlview", "../stationtui"} {
		found, err := filepath.Glob(dir + "/*.go")
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, found...)
	}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, spec := range []string{"kittui.ListSpec{", "kittui.FileBrowserSpec{"} {
			if strings.Count(string(src), spec) != strings.Count(string(src), spec+"Menu: true") {
				t.Errorf("%s builds a %s without Menu: true", file, spec)
			}
		}
	}
}

// stackRowMenu is a model on the Stacks list with the menu of a stack open, the pointer on its row.
func stackRowMenu(t *testing.T) (m *Model, b *fakeBackend, x, y int) {
	t.Helper()
	m, b = newMouseModel(t)
	x, y = cellOf(t, m, "mail-relay")
	rightClick(m, x, y)
	if m.win.menu == nil {
		t.Fatalf("no menu:\n%s", m.render())
	}
	return m, b, x, y
}

func TestContextMenuRunsAnActionAsItsKeyDoes(t *testing.T) {
	m, _, _, _ := stackRowMenu(t)
	listed := m.win.menu.Actions()
	if len(listed) == 0 {
		t.Fatal("the menu lists nothing")
	}
	screen, _ := m.overviewLists(m.pageKeys())
	for _, id := range listed {
		if !slices.ContainsFunc(screen, func(r kittui.ActionOverviewRow) bool { return r.Action == id }) {
			t.Errorf("%s is not in the action overview", id)
		}
	}
	for _, id := range listed {
		viaMenu, viaMenuBackend, _, _ := stackRowMenu(t)
		viaKey, viaKeyBackend := newMouseModel(t)
		x, y := cellOf(t, viaKey, "mail-relay")
		clickAt(viaKey, x, y)
		key, ok := viaMenu.keyOf(id)
		if !ok {
			t.Fatalf("%s has no key", id)
		}
		_, cmd := viaMenu.Update(key)
		drain(viaMenu, cmd)
		_, cmd = viaKey.Update(key)
		drain(viaKey, cmd)
		if viaMenu.win.menu != nil {
			t.Fatalf("%s: the menu stayed open", id)
		}
		if got, want := viaMenu.render(), viaKey.render(); got != want {
			t.Errorf("%s: by the menu\n%s\nby the key\n%s", id, got, want)
		}
		if got, want := viaMenuBackend.actions(), viaKeyBackend.actions(); !slices.Equal(got, want) {
			t.Errorf("%s: calls %v, want %v", id, got, want)
		}
	}
}

func TestContextMenuClosesWithBackAndAClickBesideIt(t *testing.T) {
	m, _, _, _ := stackRowMenu(t)
	press(m, "esc")
	if m.win.menu != nil || m.area != areaStacks {
		t.Fatalf("esc: menu %v, area %s", m.win.menu, m.area)
	}
	m, _, _, _ = stackRowMenu(t)
	clickAt(m, 0, 0)
	if m.win.menu != nil || m.modal != nil {
		t.Fatal("a click beside the menu did not only close it")
	}
}

func TestContextMenuMouseSwitches(t *testing.T) {
	alt := func(m *Model, x, y int) {
		m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft, Mod: tea.ModAlt})
		m.render()
	}
	for _, tt := range []struct {
		name  string
		set   func(*Model)
		click func(*Model, int, int)
		want  bool
	}{
		{"right", func(*Model) {}, rightClick, true},
		{"alt", func(*Model) {}, alt, true},
		{"right switched off", func(m *Model) { m.prefs.RightClick = false }, rightClick, false},
		{"alt with right switched off", func(m *Model) { m.prefs.RightClick = false }, alt, true},
		{"right with the mouse off", func(m *Model) { m.mouseOn = false }, rightClick, false},
		{"alt with the mouse off", func(m *Model) { m.mouseOn = false }, alt, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m, _ := newMouseModel(t)
			x, y := cellOf(t, m, "mail-relay")
			tt.set(m)
			m.render()
			tt.click(m, x, y)
			if got := m.win.menu != nil; got != tt.want {
				t.Fatalf("menu open %v, want %v", got, tt.want)
			}
		})
	}
}

// A file written before the switch of the right button loads without a warning and offers it on.
func TestAFileWithoutTheRightClickSettingLoadsWithItOn(t *testing.T) {
	schema, err := PrefsSchema()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "tui.yaml")
	if err := os.WriteFile(path, []byte("theme: terminal\nmouse: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	prefs, warnings := uiprefs.Load(path, schema)
	if len(warnings) != 0 || !prefs.RightClick {
		t.Fatalf("right click %v with %q", prefs.RightClick, warnings)
	}
}
