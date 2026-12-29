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

func TestTheSidebarLeadsThroughEveryPageOfSettings(t *testing.T) {
	m := newPagesModel(t)
	send(m, "go:settings") // the area opens on its first page, the form
	wantZone(t, m, kittui.ZoneForm)
	send(m, "up")
	wantZone(t, m, kittui.ZoneSidebar)
	for _, want := range []settingsPage{pageSchedule, pageHostNotify, pageStorage, pageAreas, pageProfiles} {
		send(m, "next")
		if m.set.page != want {
			t.Fatalf("page %q, want %q", m.set.page, want)
		}
		wantZone(t, m, kittui.ZoneSidebar)
	}
	for _, want := range []settingsPage{pageAreas, pageStorage, pageHostNotify} {
		send(m, "prev")
		if m.set.page != want {
			t.Fatalf("page %q above, want %q", m.set.page, want)
		}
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
	send(m, "go:stacks", "go:settings")
	if m.set.page != pageCreds {
		t.Fatalf("page %q", m.set.page)
	}
	contains(t, m, "registry.docker.io")
}

// changeHostPage opens Settings > Host and changes the switch of free proposals without saving it.
func changeHostPage(t *testing.T, m *Model) {
	t.Helper()
	send(m, "go:settings")
	readSwitch(m, demoFreeProposals(t, false))
	toHostPage(m)
	toGeneralField(t, m, fieldFreeCmds)
	send(m, "pick:prev") // off to on
}

func TestUnsavedHostChangesAreAskedAboutBeforeTheFocusLeavesTheForm(t *testing.T) {
	m := newPagesModel(t)
	changeHostPage(t, m)
	if !m.set.form.form.Changed() {
		t.Fatal("the form is unchanged")
	}
	for _, key := range []string{"up", "esc"} {
		// up goes through the fields above the changed one before it leaves the form.
		for range 5 {
			if m.modal == nil {
				send(m, key)
			}
		}
		if m.modal == nil {
			t.Fatalf("%s left a changed form without a question", key)
		}
		send(m, "n")
		wantZone(t, m, kittui.ZoneForm)
		if !m.set.form.form.Changed() {
			t.Fatal("cancelling dropped the changes")
		}
	}
	send(m, "up", "y")
	wantZone(t, m, kittui.ZoneSidebar)
	if m.set.form == nil || m.set.form.form.Changed() {
		t.Fatal("the discarded changes are still in the form")
	}
}

func TestUnsavedHostChangesAreAskedAboutBeforeAnotherPage(t *testing.T) {
	m := newPagesModel(t)
	changeHostPage(t, m)
	clickSidebar(t, m, "Schedule")
	if m.modal == nil || m.set.page != pageHost {
		t.Fatalf("a click changed the page without a question: page %q", m.set.page)
	}
	send(m, "n")
	if m.set.page != pageHost || m.set.form == nil || !m.set.form.form.Changed() {
		t.Fatal("cancelling did not keep the form")
	}
	wantZone(t, m, kittui.ZoneForm)
	clickSidebar(t, m, "Schedule")
	send(m, "y")
	if m.set.page != pageSchedule || m.set.form == nil || m.set.form.kind != formSchedule {
		t.Fatalf("page %q", m.set.page)
	}
	wantZone(t, m, kittui.ZoneSidebar)

	// The keys ask the same where the sidebar holds the focus beside a changed form.
	m = newPagesModel(t)
	changeHostPage(t, m)
	m.setZone(kittui.ZoneSidebar)
	send(m, "next")
	if m.modal == nil || m.set.page != pageHost {
		t.Fatalf("a key changed the page without a question: page %q", m.set.page)
	}
	send(m, "n")
	if m.set.page != pageHost || !m.set.form.form.Changed() {
		t.Fatal("cancelling did not keep the form")
	}
	send(m, "enter", "y")
	if m.set.page != pageSchedule {
		t.Fatalf("page %q", m.set.page)
	}
}

func TestUnsavedHostChangesAreAskedAboutBeforeAnotherArea(t *testing.T) {
	m := newPagesModel(t)
	changeHostPage(t, m)
	clickSidebar(t, m, "◎ Host")
	if m.modal == nil || m.area != areaSettings {
		t.Fatalf("a click left the area without a question: area %s", m.area)
	}
	send(m, "n")
	if m.area != areaSettings || m.set.form == nil || !m.set.form.form.Changed() {
		t.Fatal("cancelling did not keep the form")
	}
	clickSidebar(t, m, "◎ Host")
	send(m, "y")
	if m.area != areaSystem {
		t.Fatalf("area %s", m.area)
	}
	// The Host form does not show in the other areas.
	if m.set.form != nil {
		t.Fatal("the Host form stayed open outside its area")
	}
}

func TestAnUnchangedGeneralFormIsLeftWithoutAQuestion(t *testing.T) {
	m := newPagesModel(t)
	send(m, toGeneral...)
	clickSidebar(t, m, "◎ Host")
	if m.modal != nil || m.area != areaSystem || m.set.form != nil {
		t.Fatalf("area %s, modal %v", m.area, m.modal)
	}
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
