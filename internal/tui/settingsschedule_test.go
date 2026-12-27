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

// toGap leaves the form focused on the gap field, after the anchor.
var toGap = seq(toSchedule, keys("tab"))

func TestSchedulePageShowsTheThreePlacesOfTheSchedule(t *testing.T) {
	for _, tt := range []struct {
		lang i18n.Lang
		want []string
	}{
		{i18n.English, []string{"Schedule of the host: anchor 01:00, gap 2h, time zone UTC", "Backup: 01:00, sun, not set up yet",
			"Deployment: 03:00, sun, duration: 2h", "Updates of the host: 05:00, sun, not set up yet", "Anchor", "Gap"}},
		{i18n.German, []string{"Zeitplan des Hosts: Anker 01:00, Abstand 2h, Zeitzone UTC", "Backup: 01:00, so, noch nicht eingerichtet",
			"Deployment: 03:00, so, Dauer: 2h", "Updates des Hosts: 05:00, so, noch nicht eingerichtet"}},
	} {
		m := newTestModel(t, tt.lang, settingsBackend(), wideWidth, 40)
		send(m, toSchedule...)
		screen := m.render()
		for _, want := range tt.want {
			if !strings.Contains(screen, want) {
				t.Errorf("%v: the page lacks %q:\n%s", tt.lang, want, screen)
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
	contains(t, m, "Schedule of the host: anchor 02:30, gap 90m", "Deployment: 04:00")
}

func TestScheduleFormWithoutAChangeIsRefused(t *testing.T) {
	b := settingsBackend()
	m := newTestModel(t, i18n.English, b, wideWidth, 40)
	m.euid = func() int { return 0 }
	send(m, seq(toSchedule, keys("ctrl+s"))...)
	contains(t, m, "Nothing differs")
	if m.modal != nil || len(scheduleCalls[b]) != 0 {
		t.Fatal("an unchanged schedule was asked")
	}
}

func TestScheduleFormSavesWithOldAndNewValue(t *testing.T) {
	m := newTestModel(t, i18n.German, settingsBackend(), wideWidth, settingsRows)
	m.euid = func() int { return 0 }
	send(m, seq(toSchedule, retype("04:30"), keys("ctrl+s"))...)
	contains(t, m, "Anker: 01:00 -> 04:30")
}

func TestSchedulePageWithoutAReadableScheduleShowsTheReasonAndNoForm(t *testing.T) {
	b := settingsBackend()
	b.setSchedule(ScheduleInfo{Problem: "permission denied"})
	m := newTestModel(t, i18n.English, b, wideWidth, 40)
	send(m, toSchedule...)
	contains(t, m, "The schedule cannot be read: permission denied")
	if m.set.form != nil || strings.Contains(m.render(), "Anchor") {
		t.Fatalf("the page offers a form:\n%s", m.render())
	}
}

func TestHiddenDeploymentKeepsTheSchedulePageAndHidesTheWindowPage(t *testing.T) {
	d := instanceDeploy()
	d.hidden = true
	m, _ := deployModel(t, i18n.English, d, 1000, wideWidth, goldenRows, true)
	if m.pageHidden(pageSchedule) || !m.pageHidden(pageWindow) {
		t.Fatalf("schedule hidden %v, window hidden %v", m.pageHidden(pageSchedule), m.pageHidden(pageWindow))
	}
	m.enter(areaSettings)
	m.selectTab(kittui.TabID(pageSchedule))
	screen := m.render()
	if !strings.Contains(screen, "Schedule") || strings.Contains(screen, "Maintenance window") {
		t.Fatalf("the Settings tabs of a hidden Deployment:\n%s", screen)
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
