package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// retype replaces the text of the focused field.
func retype(value string) []string {
	return seq(keys("backspace", "backspace", "backspace", "backspace", "backspace"), typed(value))
}

// toAnchor leaves the form focused on the anchor field: after days, start, duration and zone.
var toAnchor = seq(toWindow, keys("tab", "tab", "tab", "tab"))

func TestWindowPageShowsTheThreePlacesOfTheSchedule(t *testing.T) {
	for _, tt := range []struct {
		lang i18n.Lang
		want []string
	}{
		{i18n.English, []string{"Schedule of the host: anchor 01:00, gap 2h", "Backup: 01:00, sun, not set up yet",
			"Deployment: 03:00, sun, duration: 2h", "Updates of the host: 05:00, sun, not set up yet", "Anchor", "Gap"}},
		{i18n.German, []string{"Zeitplan des Hosts: Anker 01:00, Abstand 2h", "Backup: 01:00, so, noch nicht eingerichtet",
			"Deployment: 03:00, so, Dauer: 2h", "Updates des Hosts: 05:00, so, noch nicht eingerichtet"}},
	} {
		m := newTestModel(t, tt.lang, settingsBackend(), wideWidth, 40)
		send(m, toWindow...)
		screen := m.render()
		for _, want := range tt.want {
			if !strings.Contains(screen, want) {
				t.Errorf("%v: the page lacks %q:\n%s", tt.lang, want, screen)
			}
		}
	}
}

func TestChangingTheAnchorAndTheGapGoesThroughTheBackend(t *testing.T) {
	b := settingsBackend()
	m := newTestModel(t, i18n.English, b, wideWidth, 40)
	m.euid = func() int { return 0 }
	send(m, seq(toAnchor, retype("02:30"), keys("tab"), retype("90m"), keys("f2"))...)
	contains(t, m, "Anchor: 01:00 -> 02:30", "Gap: 2h -> 90m")
	send(m, "y")
	if got := scheduleCalls[b]; len(got) != 1 || got[0].Anchor != "02:30" || got[0].Gap != "90m" || len(b.hostWindows) != 0 {
		t.Fatalf("schedule calls %+v, window calls %+v", got, b.hostWindows)
	}
	send(m, "enter")
	contains(t, m, "Schedule of the host: anchor 02:30, gap 90m", "Deployment: 04:00")
}

func TestChangingTheDeploymentStartKeepsTheWindowWay(t *testing.T) {
	b := settingsBackend()
	m := newTestModel(t, i18n.English, b, wideWidth, 40)
	m.euid = func() int { return 0 }
	send(m, seq(toWindow, keys("tab"), retype("04:30"), keys("f2", "y"))...)
	if len(b.hostWindows) != 1 || b.hostWindows[0].Start != "04:30" || len(scheduleCalls[b]) != 0 {
		t.Fatalf("window calls %+v, schedule calls %+v", b.hostWindows, scheduleCalls[b])
	}
}

func TestAnchorAndDeploymentStartTogetherAreRefused(t *testing.T) {
	b := settingsBackend()
	m := newTestModel(t, i18n.English, b, wideWidth, 40)
	m.euid = func() int { return 0 }
	send(m, seq(toWindow, keys("tab"), retype("04:30"), keys("tab", "tab", "tab"), retype("02:00"), keys("f2"))...)
	contains(t, m, "not both")
	if m.modal != nil || len(scheduleCalls[b]) != 0 || len(b.hostWindows) != 0 {
		t.Fatal("a change was asked for")
	}
}

func TestWindowPageWithoutAReadableScheduleShowsTheReasonAndTheWindow(t *testing.T) {
	b := settingsBackend()
	b.setSchedule(ScheduleInfo{Problem: "permission denied"})
	m := newTestModel(t, i18n.English, b, wideWidth, 40)
	send(m, toWindow...)
	contains(t, m, "The schedule cannot be read: permission denied", "Days", "Start", "03:00")
	if strings.Contains(m.render(), "Anchor") {
		t.Fatalf("the form offers the anchor:\n%s", m.render())
	}
}

func TestScheduleChangeWithoutRootRunsTheCommand(t *testing.T) {
	b := settingsBackend()
	m, f := sudoDetailModel(t, i18n.English, b, wideWidth, 40)
	f.report = scheduleRowsJSON(ScheduleInfo{Gap: "2h", Zone: "UTC", Places: []SchedulePlace{
		{Name: placeBackup, Start: "02:30", Days: []string{"daily"}}, {Name: placeDeployment, Start: "04:30", Days: []string{"daily"}, Duration: "2h", Set: true},
		{Name: placeHostUpdates, Start: "06:30", Days: []string{"daily"}}}})
	send(m, seq(toAnchor, retype("02:30"), keys("f2"))...)
	want := []string{"schedule", "set", "--anchor", "02:30", "--output", "json"}
	if !shows(m.render(), "sudo qhost "+strings.Join(want, " ")) {
		t.Fatalf("the question lacks the command:\n%s", m.render())
	}
	send(m, "y")
	if got := commandsOf(f); len(got) != 1 || !slices.Equal(got[0], want) {
		t.Fatalf("commands %v, want %v", got, want)
	}
	if len(scheduleCalls[b]) != 0 {
		t.Fatal("the service was called directly")
	}
}
