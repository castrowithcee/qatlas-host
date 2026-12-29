package tui

import (
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// toHostPage opens Settings > Host on its first field.
func toHostPage(m *Model) { send(m, "tab:platform/host") }

// held is the value the settings show for a field.
func held(m *Model, id kittui.FieldID) kittui.FormValue { return m.set.pane.view.Values()[id] }

// hasSection reports whether the open settings have the section.
func hasSection(t *testing.T, m *Model, id kittui.SectionID) bool {
	t.Helper()
	sections, err := m.paneSections()
	if err != nil || !m.set.pane.open || shapeOf(sections) != m.set.pane.shape {
		t.Fatalf("the settings are not open or not up to date: %v", err)
	}
	return slices.ContainsFunc(sections, func(s kittui.SettingsSection) bool { return s.ID == id })
}

func TestHostIsMissingWithoutASettingOfTheHost(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	m.hostProps, m.free = nil, freeSwitch{}
	toHostPage(m)
	if hasSection(t, m, sectionHost) || m.set.pane.view.Section() != uiprefs.SectionLook {
		t.Fatalf("section %q without a setting of the host", m.set.pane.view.Section())
	}
	m.free.display = displayRead{known: true}
	if m.syncPane(); hasSection(t, m, sectionHost) {
		t.Fatal("the display name alone shows the section while no service answers")
	}
	readSwitch(m, demoFreeProposals(t, false))
	m.Update(nil)
	toHostPage(m)
	if m.set.pane.view.Section() != sectionHost {
		t.Fatalf("section %q with the switch read", m.set.pane.view.Section())
	}
	contains(t, m, "Free proposals", "Display name")
}

func TestHostGoesWithTheServiceUnlessInputWaits(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	readSwitch(m, demoFreeProposals(t, false))
	toHostPage(m)
	toGeneralField(t, m, fieldFreeCmds)
	send(m, "pick:prev")
	m.applyFreeSwitch(freeSwitchMsg{err: errServiceBusy()})
	m.Update(nil)
	if m.set.pane.view.Section() != sectionHost || held(m, fieldFreeCmds).Choice != freeChoiceOn {
		t.Fatalf("the input went with the service: section %q", m.set.pane.view.Section())
	}
	send(m, "pick:next")
	if hasSection(t, m, sectionHost) || m.set.pane.view.Section() == sectionHost {
		t.Fatalf("section %q", m.set.pane.view.Section())
	}
}
