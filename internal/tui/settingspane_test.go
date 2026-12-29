package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// paneModel stands on the second host channel with the settings open at section over it.
func paneModel(t *testing.T, section kittui.SectionID) (*Model, *fakeRoot) {
	t.Helper()
	m, f := sudoDetailModel(t, i18n.English, settingsBackend(), wideWidth, 40)
	m.prefs, m.savePrefs = generalModel(t, nil).prefs, func(uiprefs.Prefs) error { return nil }
	readSwitch(m, demoFreeProposals(t, false))
	send(m, "tab:platform/hostnotifications", "tab", "down")
	drain(m, m.openSettings(section))
	m.render()
	if got := m.set.pane.view.Section(); got != section {
		t.Fatalf("section %q", got)
	}
	return m, f
}

func TestASettingOfTheDeviceAppliesAtOnceWithoutASave(t *testing.T) {
	m, _ := paneModel(t, uiprefs.SectionLook)
	theme := m.theme
	send(m, "pick:next")
	if screen := m.render(); m.theme == theme || strings.Contains(screen, "[ save ]") || strings.Contains(screen, "unsaved") {
		t.Fatalf("theme %q after %q:\n%s", m.theme, theme, screen)
	}
	send(m, "esc", "esc") // the list of the themes, then the window
	if m.set.pane.open || m.modal != nil {
		t.Fatal("closing asks about what is in force")
	}
}

func TestAWaitingChangeShowsTheButtonAndIsAskedAboutOnClosing(t *testing.T) {
	m, f := paneModel(t, sectionHost)
	row, _ := m.set.activeList().Selected()
	toGeneralField(t, m, fieldFreeCmds)
	send(m, "pick:prev")
	contains(t, m, "[ save ]", "1 unsaved change")
	send(m, "esc")
	contains(t, m, "Leave without saving?")
	send(m, "n")
	if !m.set.pane.open || held(m, fieldFreeCmds).Choice != freeChoiceOn {
		t.Fatalf("staying lost the input:\n%s", m.render())
	}
	send(m, "esc", "y")
	if m.set.pane.open || len(f.execs) != 0 {
		t.Fatalf("the settings are open, or something ran: %v", f.execs)
	}
	wantZone(t, m, kittui.ZoneRows)
	if now, _ := m.set.activeList().Selected(); m.set.page != pageHostNotify || row == "" || now != row {
		t.Fatalf("page %q, selection %q, was %q", m.set.page, now, row)
	}
	drain(m, m.openSettings(sectionHost))
	if held(m, fieldFreeCmds).Choice != freeChoiceOff {
		t.Fatal("the dropped input came back")
	}
}

func TestARefusedSudoAndADeclinedQuestionKeepTheInput(t *testing.T) {
	for name, answer := range map[string]string{"refused": "y", "declined": "n"} {
		t.Run(name, func(t *testing.T) {
			m, f := paneModel(t, sectionSchedule)
			f.runErr = &hostRunError{err: exitError(t, 1), stderr: "sudo: a password is required\n"}
			send(m, seq(retype("02:30"), keys("ctrl+s", answer))...)
			if !m.set.pane.open || held(m, fieldAnchor).Text != "02:30" || !m.set.pane.view.Changed() || m.set.sched.Places[0].Start != "01:00" {
				t.Fatalf("the input is gone:\n%s", m.render())
			}
			contains(t, m, "1 unsaved change")
			// The next try asks for the same change.
			f.runErr, f.report = nil, reportSchedule
			send(m, "ctrl+s")
			contains(t, m, "Anchor: 01:00 -> 02:30")
			send(m, "y")
			if m.set.pane.view.Changed() || held(m, fieldAnchor).Text != "02:30" {
				t.Fatalf("the saved change still waits:\n%s", m.render())
			}
		})
	}
}

func TestSavingOneOfTwoSectionsKeepsTheOther(t *testing.T) {
	m, f := paneModel(t, sectionHost)
	toGeneralField(t, m, fieldFreeCmds)
	send(m, "pick:prev")
	toGeneralField(t, m, fieldAnchor)
	send(m, retype("02:30")...)
	f.report = `{"enabled":true}`
	send(m, "ctrl+s", "y")
	contains(t, m, "Anchor: 01:00 -> 02:30")
	send(m, "n")
	if !m.free.enabled || held(m, fieldFreeCmds).Choice != freeChoiceOn || held(m, fieldAnchor).Text != "02:30" {
		t.Fatalf("the values are lost:\n%s", m.render())
	}
	contains(t, m, "1 unsaved change")
}

func TestAnAnswerInTheBackgroundKeepsWhatIsTyped(t *testing.T) {
	m, _ := paneModel(t, sectionSchedule)
	send(m, retype("02:30")...)
	info := defaultSchedule()
	info.Gap = "3h"
	m.Update(scheduleMsg{info})
	if held(m, fieldAnchor).Text != "02:30" || held(m, fieldGap).Text != "3h" || m.set.pane.view.Focused() != fieldAnchor {
		t.Fatalf("anchor %q, gap %q, focus %q", held(m, fieldAnchor).Text, held(m, fieldGap).Text, m.set.pane.view.Focused())
	}
	contains(t, m, "1 unsaved change")
}

func TestTheSearchFindsAValueOfEverySection(t *testing.T) {
	for query, want := range map[string]string{"theme": "theme", "start view": "start view", "free prop": "Free proposals", "time zone": "Time zone", "cannot be changed": "Deployment"} {
		m, _ := paneModel(t, uiprefs.SectionLook)
		send(m, "/")
		send(m, typed(query)...)
		window := flat(m.render())
		if !strings.Contains(window, want) || strings.Contains(window, "Nothing found") {
			t.Errorf("%q does not find %q:\n%s", query, want, m.render())
		}
	}
}

func TestClosingLeadsBackToEveryPageWithItsFocus(t *testing.T) {
	for name, page := range map[string][]string{"overview": {"go:overview"}, "stacks": {"go:stacks", "down"}, "detail": {"go:stacks", "enter"}, "sidebar": {"go:runs", "esc"},
		"page form": {"tab:deployment/webhooks", "tab"}} {
		t.Run(name, func(t *testing.T) {
			m := newTestModel(t, i18n.English, settingsBackend(), wideWidth, 40)
			send(m, page...)
			before, zone, form := m.render(), m.focus(), m.set.form
			drain(m, m.openSettings(sectionSchedule))
			m.Update(nil)
			send(m, "down", "esc")
			if m.render() != before || m.focus() != zone || m.set.form != form {
				t.Fatalf("zone %s, was %s:\n%s\nwas\n%s", m.focus(), zone, m.render(), before)
			}
		})
	}
}

// A form opened from the settings, as one that asks for a password, has its own window over them.
func TestAFormOverTheSettingsLeadsBackToThem(t *testing.T) {
	m, _ := paneModel(t, sectionSchedule)
	send(m, retype("02:30")...)
	m.openForm(m.newSettingsForm(formCred, textPageNotify, []kittui.FormField{textField("name", textFieldAnchor, textHintAnchor, "")}))
	send(m, "x")
	if got := m.set.form.form.Values()["name"].Text; got != "x" || held(m, fieldAnchor).Text != "02:30" {
		t.Fatalf("the form holds %q:\n%s", got, m.render())
	}
	m.Update(tea.PasteMsg{Content: "yz"})
	if got := m.set.form.form.Values()["name"].Text; got != "xyz" {
		t.Fatalf("after the paste %q", got)
	}
	send(m, "esc", "y")
	if m.set.form != nil || !m.set.pane.open || held(m, fieldAnchor).Text != "02:30" {
		t.Fatalf("the settings are not back:\n%s", m.render())
	}
	send(m, "esc", "y")
	wantZone(t, m, kittui.ZoneRows)
}

func TestTheHelpAndTheActionsOpenOverTheSettings(t *testing.T) {
	m, _ := paneModel(t, sectionAreas)
	for _, key := range []string{"f9", "ctrl+space"} {
		send(m, key)
		if m.paneTop() == any(m.set.pane.view) {
			t.Fatalf("%s opened nothing", key)
		}
		send(m, "esc")
		if m.paneTop() != any(m.set.pane.view) {
			t.Fatalf("%s: the settings are not back", key)
		}
	}
}

func TestGoldenSettingsPane(t *testing.T) {
	// Host and Areas have theirs beside their tests.
	for name, section := range map[string]kittui.SectionID{"look": uiprefs.SectionLook, "general": uiprefs.SectionGeneral, "schedule": sectionSchedule} {
		goldenSystem(t, "settings."+name, func(_ *testing.T, m *Model) {
			drain(m, m.openSettings(section))
			m.Update(nil)
		})
	}
}
