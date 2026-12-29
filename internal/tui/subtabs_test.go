package tui

import (
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

func newPagesModel(t *testing.T) *Model {
	t.Helper()
	m := newTestModel(t, i18n.English, settingsBackend(), wideWidth, goldenRows)
	m.mouseOn = true
	return m
}

func TestTheSidebarLeadsThroughThePagesOfAnArea(t *testing.T) {
	m := newPagesModel(t)
	send(m, "tab:deployment/window")
	wantZone(t, m, kittui.ZoneSidebar)
	for _, step := range []struct {
		key  string
		want settingsPage
	}{{"next", pageNotify}, {"prev", pageWindow}, {"prev", pageCreds}} {
		send(m, step.key)
		if m.set.page != step.want {
			t.Fatalf("page %q, want %q", m.set.page, step.want)
		}
		wantZone(t, m, kittui.ZoneSidebar)
	}
	send(m, "tab")
	wantZone(t, m, kittui.ZoneRows)
	send(m, "down", "up")
	wantZone(t, m, kittui.ZoneRows)
	send(m, "up")
	wantZone(t, m, kittui.ZoneSidebar)
}

func TestThePageIsKeptWhileTheAreaIsLeft(t *testing.T) {
	m := newPagesModel(t)
	send(m, toCreds...)
	send(m, "tab:host/users", "go:settings")
	if m.set.page != pageCreds {
		t.Fatalf("page %q", m.set.page)
	}
	contains(t, m, "registry.docker.io")
}

// changeHostPage opens Settings > Host over the credentials and changes the switch of free proposals without saving it.
func changeHostPage(t *testing.T, m *Model) {
	t.Helper()
	send(m, toCreds...)
	readSwitch(m, demoFreeProposals(t, false))
	toHostPage(m)
	toGeneralField(t, m, fieldFreeCmds)
	send(m, "pick:prev") // off to on
}

func TestEveryPageKeepsItsActions(t *testing.T) {
	b := settingsBackend()
	m := newPagesModel(t)
	m.backend = b
	send(m, toNotify...)
	send(m, "t", "y")
	send(m, "enter")
	if got := b.actions(); len(got) != 1 || got[0] != "notifytest:ops-hook" {
		t.Fatalf("calls %v", got)
	}
}
