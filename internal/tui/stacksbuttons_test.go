package tui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

func TestTheStacksActionsShowTheActionsOfTheMarkedRowOnly(t *testing.T) {
	m := newActionModel(t, twoFoldersBackend())
	m.mouseOn = true
	for name, c := range map[string]struct {
		prepare func()
		want    []string
		not     []string
	}{
		"running stack":      {func() { send(m, "home", "down") }, []string{" deploy ", " update ", " pause ", " check registries "}, []string{"resume"}},
		"folder with remote": {func() { onFolder(t, m, stackDir) }, []string{" add ", " fetch now ", " deploy key ", " release "}, []string{" add remote ", " pause "}},
		"local folder":       {func() { onFolder(t, m, localDir) }, []string{" add ", " add remote ", " release "}, []string{"fetch", "deploy key"}},
		"deploy key view":    {func() { onFolder(t, m, stackDir); m.set.keyOpen = true }, []string{" set key "}, []string{" add ", "release"}},
	} {
		t.Run(name, func(t *testing.T) {
			m.set.keyOpen = false
			c.prepare()
			foot := barText(m)
			for _, w := range c.want {
				if !strings.Contains(foot, w) {
					t.Fatalf("the footer lacks %q\n%s", w, m.render())
				}
			}
			for _, w := range c.not {
				if strings.Contains(foot, w) {
					t.Fatalf("the footer shows %q\n%s", w, m.render())
				}
			}
		})
	}
}

func TestTheStacksActionsOfferResumeForAPausedStack(t *testing.T) {
	m := newActionModel(t, demoBackend())
	m.mouseOn = true
	send(m, "home")
	for i := 0; i < 10 && m.rows[mustSelected(t, m.list)].name != "photo-album"; i++ {
		send(m, "down")
	}
	foot := barText(m)
	if !strings.Contains(foot, " resume ") || strings.Contains(foot, " pause ") {
		t.Fatalf("a paused stack does not offer resume\n%s", m.render())
	}
}

func TestAClickOnAStacksButtonRunsTheKeyAndANarrowFooterKeepsTheFirst(t *testing.T) {
	m := newActionModel(t, demoBackend())
	m.mouseOn = true
	m.render()
	clickOn(t, m, " deploy ")
	if m.modal == nil {
		t.Fatalf("a click on deploy opened no question\n%s", m.render())
	}
	n := newTestModel(t, i18n.English, demoBackend(), 40, 30)
	foot := barText(n)
	if !strings.Contains(foot, " deploy ") || strings.Contains(foot, " check registries ") {
		t.Fatalf("a narrow footer keeps the first action and cuts the last\n%s", n.render())
	}
}
