package tui

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// retype replaces the text of the focused field.
func retype(value string) []string {
	return seq(keys("backspace", "backspace", "backspace", "backspace", "backspace"), typed(value))
}

// reportSchedule is what 'schedule set' prints after the anchor moved to 02:30.
var reportSchedule = scheduleRowsJSON(ScheduleInfo{Gap: "2h", Zone: "UTC", Places: []SchedulePlace{
	{Name: placeBackup, Start: "02:30", Days: []string{"sun"}}, {Name: placeDeployment, Start: "04:30", Days: []string{"sun"}, Duration: "2h", Set: true},
	{Name: placeHostUpdates, Start: "06:30", Days: []string{"sun"}}}})

// toGap leaves the focus on the gap field, after the anchor.
var toGap = seq(toSchedule, keys("tab"))

func TestScheduleShowsTheThreePlacesOfTheSchedule(t *testing.T) {
	for _, tt := range []struct {
		lang i18n.Lang
		want []string
	}{
		{i18n.English, []string{"Anchor", "Gap", "UTC", "Backup", "01:00, sun, not set up yet",
			"03:00, sun, duration: 2h", "Updates of the host", "05:00, sun, not set up yet"}},
		{i18n.German, []string{"Anker", "Abstand", "UTC", "Backup", "01:00, so, noch nicht eingerichtet",
			"03:00, so, Dauer: 2h", "Updates des Hosts", "05:00, so, noch nicht eingerichtet"}},
	} {
		m := newTestModel(t, tt.lang, settingsBackend(), wideWidth, 40)
		send(m, toSchedule...)
		screen := m.render()
		m.set.pane.view.Wheel(100) // the last places stand below the window
		screen += m.render()
		for _, place := range []string{placeBackup, placeDeployment, placeHostUpdates} {
			screen += held(m, kittui.FieldID(fieldPlace+place)).Text + "\n"
		}
		for _, want := range tt.want {
			if !strings.Contains(screen, want) {
				t.Errorf("%v: the section lacks %q:\n%s", tt.lang, want, screen)
			}
		}
	}
}

func TestChangingTheScheduleGoesThroughTheBackendWithTheChangedPartsOnly(t *testing.T) {
	b := settingsBackend()
	m := newTestModel(t, i18n.English, b, wideWidth, 40)
	m.euid = func() int { return 0 }
	send(m, seq(toSchedule, retype("02:30"), keys("tab"), retype("90m"), keys("tab"), retype("mon, thu"), keys("tab"), retype("1h"),
		keys("tab"), retype("local"), keys("ctrl+s"))...)
	contains(t, m, "Anchor: 01:00 -> 02:30", "Gap: 2h -> 90m", "Days: sun -> mon,thu", "Duration: 2h -> 1h", "Time zone: UTC -> local")
	send(m, "y")
	want := ScheduleSetArgs{Anchor: "02:30", Gap: "90m", Days: []string{"mon", "thu"}, Duration: "1h", Zone: "local"}
	if got := scheduleCalls[b]; len(got) != 1 || !reflect.DeepEqual(got[0], want) || len(b.hostWindows) != 0 {
		t.Fatalf("schedule calls %+v, window calls %+v", got, b.hostWindows)
	}
	contains(t, m, "The maintenance window is changed")
	send(m, "enter")
	contains(t, m, "02:30", "1h30m", "04:00, mon,thu")
	if m.set.pane.view.Changed() {
		t.Fatal("the saved schedule still waits")
	}
}

// The host names the days and the durations in its own spelling; what was typed in another one is saved all the same.
func TestASavedScheduleWaitsNoMoreInAnotherSpelling(t *testing.T) {
	b := settingsBackend()
	m := newTestModel(t, i18n.English, b, wideWidth, 40)
	m.euid = func() int { return 0 }
	daily := seq(keys("tab"), retype("120m"), keys("tab"), backspaces(30), typed("daily"))
	send(m, seq(toSchedule, retype("02:30"), daily, keys("ctrl+s"))...)
	contains(t, m, "Days: sun -> daily")
	send(m, "y")
	if m.set.pane.view.Changed() || held(m, fieldDays).Text != "mon,tue,wed,thu,fri,sat,sun" {
		t.Fatalf("the saved schedule still waits:\n%s", m.render())
	}
	// The same value once more is no change of the host.
	send(m, seq(keys("esc"), toSchedule, daily, keys("ctrl+s"))...)
	if m.modal != nil || len(scheduleCalls[b]) != 1 || m.set.pane.view.Changed() {
		t.Fatalf("the value in force was asked again:\n%s", m.render())
	}
	send(m, "esc")
	if m.set.pane.open {
		t.Fatalf("the settings stay open:\n%s", m.render())
	}
}

func TestScheduleWithoutAChangeAsksNothing(t *testing.T) {
	b := settingsBackend()
	m := newTestModel(t, i18n.English, b, wideWidth, 40)
	m.euid = func() int { return 0 }
	send(m, seq(toSchedule, keys("ctrl+s"))...)
	if m.modal != nil || len(scheduleCalls[b]) != 0 {
		t.Fatal("an unchanged schedule was asked")
	}
}

func TestScheduleSavesWithOldAndNewValue(t *testing.T) {
	m := newTestModel(t, i18n.German, settingsBackend(), wideWidth, settingsRows)
	m.euid = func() int { return 0 }
	send(m, seq(toSchedule, retype("04:30"), keys("ctrl+s"))...)
	contains(t, m, "Anker: 01:00 -> 04:30")
}

func TestScheduleThatCannotBeReadShowsTheReasonAndNoField(t *testing.T) {
	b := settingsBackend()
	b.setSchedule(ScheduleInfo{Problem: "permission denied"})
	m := newTestModel(t, i18n.English, b, wideWidth, 40)
	send(m, toSchedule...)
	if got := held(m, fieldSchedNone).Text; got != "The schedule cannot be read: permission denied." {
		t.Fatalf("the section shows %q", got)
	}
	if strings.Contains(m.render(), "Anchor") {
		t.Fatalf("the section offers a field:\n%s", m.render())
	}
}

func TestHiddenDeploymentKeepsTheScheduleAndHidesTheWindowPage(t *testing.T) {
	d := instanceDeploy()
	d.hidden = true
	m, _ := deployModel(t, i18n.English, d, 1000, wideWidth, goldenRows, true)
	if !m.pageHidden(pageWindow) {
		t.Fatal("the page of the window is not hidden")
	}
	send(m, toSchedule...)
	screen := m.render()
	if !strings.Contains(screen, "Schedule") || strings.Contains(screen, "Maintenance window") {
		t.Fatalf("the sections of a hidden Deployment:\n%s", screen)
	}
}

func TestScheduleChangeWithoutRootRunsTheCommand(t *testing.T) {
	b := settingsBackend()
	m, f := sudoDetailModel(t, i18n.English, b, wideWidth, 40)
	f.report = scheduleRowsJSON(ScheduleInfo{Gap: "2h", Zone: "UTC", Places: []SchedulePlace{
		{Name: placeBackup, Start: "02:30", Days: []string{"daily"}}, {Name: placeDeployment, Start: "04:30", Days: []string{"daily"}, Duration: "2h", Set: true},
		{Name: placeHostUpdates, Start: "06:30", Days: []string{"daily"}}}})
	send(m, seq(toSchedule, retype("02:30"), keys("ctrl+s"))...)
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
