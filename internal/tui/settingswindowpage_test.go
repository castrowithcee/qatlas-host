package tui

import (
	"strings"
	"testing"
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
	contains(t, m, "03:00", "Change it in Settings > Schedule")
	if m.set.page != pageWindow || m.set.form != nil {
		t.Fatalf("page %q, form %+v", m.set.page, m.set.form)
	}
	if strings.Contains(m.render(), "Anchor") {
		t.Fatalf("the page shows the schedule:\n%s", m.render())
	}
}

func TestTheActionsOfTheWindowPageAct(t *testing.T) {
	m := windowPageModel(t, toWindow...)
	if !strings.Contains(shown(m), " own window ") {
		t.Fatalf("no bar on the page:\n%s", m.render())
	}
	clickOn(t, m, " own window ")
	contains(t, m, "Own window of")
	// Discarding the own window form brings the page back.
	send(m, "esc")
	if m.set.form != nil || m.set.page != pageWindow {
		t.Fatalf("form %+v, page %q", m.set.form, m.set.page)
	}
}
