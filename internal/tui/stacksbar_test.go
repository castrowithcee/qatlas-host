package tui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// screenParts is the screen without its last three lines, where the footer stands.
func screenParts(m *Model) (bar, footer string) {
	lines := strings.Split(m.render(), "\n")
	n := len(lines) - 3
	return strings.Join(lines[:n], "\n"), strings.Join(lines[n:], "\n")
}

func TestTheStacksBarShowsTheActionsOfTheMarkedRowOnly(t *testing.T) {
	m := newActionModel(t, twoFoldersBackend())
	m.mouseOn = true
	for name, c := range map[string]struct {
		prepare func()
		want    []string
		not     []string
	}{
		"running stack":      {func() { send(m, "home", "down") }, []string{"[ a deploy ]", "[ u update ]", "[ p pause ]", "[ G check registries ]"}, []string{"resume"}},
		"folder with remote": {func() { onFolder(t, m, stackDir) }, []string{"[ n add ]", "[ F fetch now ]", "[ e deploy key ]", "[ d release ]"}, []string{"add remote ]", "deploy ]"}},
		"local folder":       {func() { onFolder(t, m, localDir) }, []string{"[ n add ]", "[ A add remote ]", "[ d release ]"}, []string{"fetch", "deploy key"}},
		"deploy key view":    {func() { onFolder(t, m, stackDir); m.set.keyOpen = true }, []string{"[ e set key ]"}, []string{"add ]", "release"}},
	} {
		t.Run(name, func(t *testing.T) {
			m.set.keyOpen = false
			c.prepare()
			bar, footer := screenParts(m)
			for _, w := range c.want {
				if !strings.Contains(bar, w) {
					t.Fatalf("the bar lacks %q\n%s", w, m.render())
				}
				if strings.Contains(footer, w[2:len(w)-2]) {
					t.Fatalf("the footer repeats %q\n%s", w, m.render())
				}
			}
			for _, w := range c.not {
				if strings.Contains(bar, w) {
					t.Fatalf("the bar shows %q\n%s", w, m.render())
				}
			}
		})
	}
}

func TestTheStacksBarOffersResumeForAPausedStack(t *testing.T) {
	m := newActionModel(t, demoBackend())
	m.mouseOn = true
	send(m, "home")
	for i := 0; i < 10 && m.rows[mustSelected(t, m.list)].name != "photo-album"; i++ {
		send(m, "down")
	}
	bar, _ := screenParts(m)
	if !strings.Contains(bar, "[ g resume ]") || strings.Contains(bar, "pause ]") {
		t.Fatalf("a paused stack does not offer resume\n%s", m.render())
	}
}

func TestAClickOnAStacksBarButtonRunsTheKeyAndANarrowBarCutsFromTheLeft(t *testing.T) {
	m := newActionModel(t, demoBackend())
	m.mouseOn = true
	m.render()
	clickOn(t, m, "[ a deploy ]")
	if m.modal == nil {
		t.Fatalf("a click on deploy opened no question\n%s", m.render())
	}
	n := newTestModel(t, i18n.English, demoBackend(), 40, 30)
	bar, _ := screenParts(n)
	if !strings.Contains(bar, "[ a deploy ]") || strings.Contains(bar, "check registries ]") {
		t.Fatalf("a narrow bar keeps the first action and cuts the last\n%s", n.render())
	}
}
