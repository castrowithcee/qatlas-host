package tui

import (
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// toHostPage opens Settings > Host with the focus in its form.
func toHostPage(m *Model) {
	send(m, "tab:platform/host")
	if m.focus() != kittui.ZoneForm {
		send(m, "down")
	}
}

func TestHostPageIsMissingWithoutASettingOfTheHost(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	m.free = freeSwitch{}
	send(m, "go:settings", "tab:platform/host")
	if !m.pageHidden(pageHost) || m.set.page != pageGeneral {
		t.Fatalf("page %q without a setting of the host", m.set.page)
	}
	m.free.display = displayRead{known: true}
	if !m.pageHidden(pageHost) {
		t.Fatal("the display name alone shows the page while no service answers")
	}
	readSwitch(m, demoFreeProposals(t, false))
	toHostPage(m)
	if m.set.page != pageHost {
		t.Fatalf("page %q with the switch read", m.set.page)
	}
	contains(t, m, "Name", "Proposals", "Display name")
}

func TestHostPageThatLosesItsSettingsGivesWayToGeneral(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	readSwitch(m, demoFreeProposals(t, false))
	toHostPage(m)
	m.applyFreeSwitch(freeSwitchMsg{err: errServiceBusy()})
	if m.set.page != pageGeneral || m.set.form == nil || m.set.form.kind != formGeneral {
		t.Fatalf("page %q", m.set.page)
	}
}

// A declined change does not stand in the form as if it were saved.
func TestHostShowsWhatTheHostHoldsAfterADeclinedQuestion(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	readSwitch(m, demoFreeProposals(t, false))
	toHostPage(m)
	toGeneralField(t, m, fieldFreeCmds)
	send(m, "pick:prev", "ctrl+s")
	if m.modal == nil || m.set.form.form.Changed() {
		t.Fatalf("no question, or the form still counts as changed:\n%s", m.render())
	}
	send(m, "n")
	if len(f.execs) != 0 || m.set.form.form.Values()[fieldFreeCmds].Choice != freeChoiceOff || m.set.form.form.Focused() != fieldFreeCmds {
		t.Fatalf("after n:\n%s", m.render())
	}
}

// A start view saved before stays valid, and Settings still opens on General.
func TestSettingsStillOpenOnGeneral(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	readSwitch(m, demoFreeProposals(t, false))
	m.startArea(areaPlatform)
	if m.set.page != pageGeneral {
		t.Fatalf("page %q", m.set.page)
	}
	schema, err := PrefsSchema()
	if err != nil {
		t.Fatal(err)
	}
	fields, err := uiprefs.Settings{Schema: schema}.Fields(uiprefs.Prefs{Start: string(areaPlatform)})
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range fields {
		if field.ID == uiprefs.FieldStart && string(field.Value.Choice) != string(areaPlatform) {
			t.Fatalf("start %q", field.Value.Choice)
		}
	}
}
