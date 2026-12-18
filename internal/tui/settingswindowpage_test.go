package tui

import (
	"strings"
	"testing"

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

func TestWindowPageHasNoFormAndPointsToTheSchedule(t *testing.T) {
	m := windowPageModel(t, toWindow...)
	contains(t, m, "Maintenance window", "03:00", "Change it on the Schedule page")
	if m.set.page != pageWindow || m.set.form != nil {
		t.Fatalf("page %q, form %+v", m.set.page, m.set.form)
	}
	if strings.Contains(m.render(), "Anchor") {
		t.Fatalf("the page shows the schedule:\n%s", m.render())
	}
}

func TestTheActionsOfTheWindowPageAct(t *testing.T) {
	m := windowPageModel(t, toWindow...)
	if !strings.Contains(m.render(), "[ n own window ]") {
		t.Fatalf("no bar on the page:\n%s", m.render())
	}
	clickOn(t, m, "[ n own window ]")
	contains(t, m, "Own window of")
	// Discarding the own window form brings the page back.
	send(m, "esc")
	if m.set.form != nil || m.set.page != pageWindow {
		t.Fatalf("form %+v, page %q", m.set.form, m.set.page)
	}
}

func TestSchedulePageShowsTheFormWithTheFocusOutside(t *testing.T) {
	m := windowPageModel(t, toSchedule[:1]...)
	contains(t, m, "Anchor", "Gap", "Days", "Duration", "Time zone", "01:00")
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

func TestAClickIntoTheScheduleFormGivesItTheFocus(t *testing.T) {
	m := windowPageModel(t, toSchedule[:1]...)
	clickOn(t, m, "Duration")
	wantZone(t, m, kittui.ZoneForm)
}

func TestLeavingTheScheduleFormWithChangesAsks(t *testing.T) {
	m := windowPageModel(t, toSchedule...)
	send(m, "x", "esc")
	contains(t, m, "Discard")
	send(m, "y")
	wantZone(t, m, kittui.ZoneSubtabs)
	if m.set.form.form.Changed() {
		t.Fatal("the discarded changes stayed")
	}
}
