package tui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

func windowPageModel(t *testing.T, keys ...string) *Model {
	t.Helper()
	m := newSettingsModel(t, settingsBackend())
	m.mouseOn = true
	send(m, keys...)
	m.render()
	return m
}

func TestWindowPageShowsTheFormWithTheFocusOutside(t *testing.T) {
	m := windowPageModel(t, toWindow[:4]...)
	contains(t, m, "Days", "Start", "Duration", "Time zone", "03:00")
	wantZone(t, m, kittui.ZoneSubtabs)
	if m.formFocused() {
		t.Fatal("the form takes keys before down or a click")
	}
	// Letters are shortcuts, not input, until the form has the focus.
	send(m, "x")
	if m.set.form.form.Changed() {
		t.Fatal("a key outside the form changed it")
	}
	send(m, "down")
	wantZone(t, m, kittui.ZoneForm)
	send(m, "x")
	if !m.set.form.form.Changed() {
		t.Fatal("typing did not reach the focused form")
	}
}

func TestAClickIntoTheWindowFormGivesItTheFocus(t *testing.T) {
	m := windowPageModel(t, toWindow[:4]...)
	clickOn(t, m, "Duration")
	wantZone(t, m, kittui.ZoneForm)
}

func TestLeavingTheWindowFormWithChangesAsks(t *testing.T) {
	m := windowPageModel(t, toWindow...)
	send(m, "x", "esc")
	contains(t, m, "Discard")
	send(m, "y")
	wantZone(t, m, kittui.ZoneSubtabs)
	if m.set.form.form.Changed() {
		t.Fatal("the discarded changes stayed")
	}
}

func TestOwnWindowAsksBeforeItDropsChangesOfTheHostWindowForm(t *testing.T) {
	m := windowPageModel(t, toWindow...)
	send(m, "x")
	m.set.form.form.SetFocused(false)
	m.setZone(kittui.ZoneSubtabs)
	send(m, "n")
	if m.modal == nil || m.set.form.kind != formWindowHost {
		t.Fatalf("no question before the own window form:\n%s", m.render())
	}
	send(m, "y")
	contains(t, m, "Own window of")
	// Discarding the own window form brings the page back.
	send(m, "esc")
	if m.set.form == nil || m.set.form.kind != formWindowHost {
		t.Fatalf("the page lost its form: %+v", m.set.form)
	}
}

func TestTheBarOfTheWindowPageActsWhileTheFormHasNoFocus(t *testing.T) {
	m := windowPageModel(t, toWindow[:4]...)
	if !strings.Contains(m.render(), "[ n own window ]") {
		t.Fatalf("no bar on the page:\n%s", m.render())
	}
	clickOn(t, m, "[ n own window ]")
	contains(t, m, "Own window of")
}

func TestWindowFormSavesWithOldAndNewValue(t *testing.T) {
	m := newTestModel(t, i18n.German, settingsBackend(), wideWidth, settingsRows)
	m.euid = func() int { return 0 }
	send(m, toWindow...)
	send(m, "tab", "backspace", "backspace", "backspace", "backspace", "backspace")
	send(m, typed("04:30")...)
	send(m, "f2")
	contains(t, m, "Beginn: 03:00 -> 04:30")
}
