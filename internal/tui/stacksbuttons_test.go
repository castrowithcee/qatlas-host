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
		"running stack":      {func() { send(m, "home", "down") }, []string{" Deploy ", " Update ", " Pause ", " Check registries "}, []string{"Resume"}},
		"Folder with remote": {func() { onFolder(t, m, stackDir) }, []string{" Add ", " Fetch now ", " Deploy key ", " Release "}, []string{" Add remote ", " Pause "}},
		"Local folder":       {func() { onFolder(t, m, localDir) }, []string{" Add ", " Add remote ", " Release "}, []string{"Fetch", "Deploy key"}},
		"Deploy key view":    {func() { onFolder(t, m, stackDir); m.set.keyOpen = true }, []string{" Set key "}, []string{" Add ", "Release"}},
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
	if !strings.Contains(foot, " Resume ") || strings.Contains(foot, " Pause ") {
		t.Fatalf("a paused stack does not offer resume\n%s", m.render())
	}
}

func TestAClickOnAStacksButtonRunsTheKeyAndANarrowBarKeepsEvery(t *testing.T) {
	m := newActionModel(t, demoBackend())
	m.mouseOn = true
	m.render()
	clickOn(t, m, " Deploy ")
	if m.modal == nil {
		t.Fatalf("a click on deploy opened no question\n%s", m.render())
	}
	n := newTestModel(t, i18n.English, demoBackend(), 40, 30)
	foot := barText(n)
	if !strings.Contains(foot, " Deploy ") || !strings.Contains(foot, "Check registries") {
		t.Fatalf("a narrow bar lost an action\n%s", n.render())
	}
}
