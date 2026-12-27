package tui

import (
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

func newSubtabModel(t *testing.T) *Model {
	t.Helper()
	m := newTestModel(t, i18n.English, settingsBackend(), wideWidth, goldenRows)
	m.mouseOn = true
	return m
}

func TestArrowsAloneLeadThroughTheLinesAndTheContent(t *testing.T) {
	m := newSubtabModel(t)
	m.setZone(kittui.ZoneTabs)
	send(m, "go:settings") // the digit shows the area on its first page, the form
	wantZone(t, m, kittui.ZoneForm)
	send(m, "up")
	wantZone(t, m, kittui.ZoneSubtabs)
	send(m, "up")
	wantZone(t, m, kittui.ZoneTabs)
	send(m, "up")
	wantZone(t, m, kittui.ZoneTabs)
	send(m, "down")
	wantZone(t, m, kittui.ZoneSubtabs)
	// The arrows walk the sub-tabs with wrap-around, and each page is shown at once.
	for _, want := range []settingsPage{pageSchedule, pageHostNotify, pageStorage, pageAreas, pageProfiles, pageGeneral} {
		send(m, "right")
		if m.set.page != want {
			t.Fatalf("page %q, want %q", m.set.page, want)
		}
		wantZone(t, m, kittui.ZoneSubtabs)
	}
	for _, want := range []settingsPage{pageProfiles, pageAreas, pageStorage, pageHostNotify} {
		send(m, "left")
		if m.set.page != want {
			t.Fatalf("page %q after left, want %q", m.set.page, want)
		}
	}
	send(m, "down")
	wantZone(t, m, kittui.ZoneRows)
	send(m, "down", "up")
	wantZone(t, m, kittui.ZoneRows)
	send(m, "up")
	wantZone(t, m, kittui.ZoneSubtabs)
	send(m, "up")
	wantZone(t, m, kittui.ZoneTabs)
	// Left and right on the tab line still switch the area.
	send(m, "left")
	if m.tabArea() != areaDeployment {
		t.Fatalf("area %s", m.tabArea())
	}
}

func TestEnterAndTabLeadFromTheSubtabLineIntoThePage(t *testing.T) {
	for _, key := range []string{"enter", "down", "tab"} {
		m := newSubtabModel(t)
		send(m, "tab:deployment/window", "right", key)
		wantZone(t, m, kittui.ZoneRows)
		send(m, "shift+tab")
		wantZone(t, m, kittui.ZoneSubtabs)
	}
}

func TestTheSubtabIsKeptWhileTheAreaIsLeft(t *testing.T) {
	m := newSubtabModel(t)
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
	m := newSubtabModel(t)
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
	wantZone(t, m, kittui.ZoneSubtabs)
	if m.set.form == nil || m.set.form.form.Changed() {
		t.Fatal("the discarded changes are still in the form")
	}
}

func TestUnsavedHostChangesAreAskedAboutBeforeAnotherSubtab(t *testing.T) {
	m := newSubtabModel(t)
	changeHostPage(t, m)
	x, y := cellOf(t, m, "Schedule")
	clickAt(m, x, y)
	if m.modal == nil || m.set.page != pageHost {
		t.Fatalf("a click changed the page without a question: page %q", m.set.page)
	}
	send(m, "n")
	if m.set.page != pageHost || m.set.form == nil || !m.set.form.form.Changed() {
		t.Fatal("cancelling did not keep the form")
	}
	wantZone(t, m, kittui.ZoneForm)
	clickAt(m, x, y)
	send(m, "y")
	if m.set.page != pageSchedule || m.set.form == nil || m.set.form.kind != formSchedule {
		t.Fatalf("page %q", m.set.page)
	}
	wantZone(t, m, kittui.ZoneSubtabs)

	// The arrows ask the same where the sub-tab line holds the focus over a changed form.
	m = newSubtabModel(t)
	changeHostPage(t, m)
	m.setZone(kittui.ZoneSubtabs)
	send(m, "right")
	if m.modal == nil || m.set.page != pageHost {
		t.Fatalf("an arrow changed the page without a question: page %q", m.set.page)
	}
	send(m, "n")
	if m.set.page != pageHost || !m.set.form.form.Changed() {
		t.Fatal("cancelling did not keep the form")
	}
	send(m, "right", "y")
	if m.set.page != pageSchedule {
		t.Fatalf("page %q", m.set.page)
	}
}

func TestUnsavedHostChangesAreAskedAboutBeforeAnotherArea(t *testing.T) {
	m := newSubtabModel(t)
	changeHostPage(t, m)
	x, y := cellOf(t, m, "◎ Host")
	clickAt(m, x, y)
	if m.modal == nil || m.area != areaSettings {
		t.Fatalf("a click left the area without a question: area %s", m.area)
	}
	send(m, "n")
	if m.area != areaSettings || m.set.form == nil || !m.set.form.form.Changed() {
		t.Fatal("cancelling did not keep the form")
	}
	clickAt(m, x, y)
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
	m := newSubtabModel(t)
	send(m, toGeneral...)
	x, y := cellOf(t, m, "◎ Host")
	clickAt(m, x, y)
	if m.modal != nil || m.area != areaSystem || m.set.form != nil {
		t.Fatalf("area %s, modal %v", m.area, m.modal)
	}
}

func TestEveryPageOfAnotherSubtabKeepsItsActions(t *testing.T) {
	b := settingsBackend()
	m := newSubtabModel(t)
	m.backend = b
	send(m, toNotify...)
	send(m, "t", "y")
	send(m, "enter")
	if got := b.actions(); len(got) != 1 || got[0] != "notifytest:ops-hook" {
		t.Fatalf("calls %v", got)
	}
}
