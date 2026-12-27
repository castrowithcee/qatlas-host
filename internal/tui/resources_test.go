package tui

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/resourcealert"
)

// fakeResources is the fake host service with the settings and the situations of the watch for scarce resources.
type fakeResources struct {
	*fakeHostProposals
	settings control.HostResourceAlertSettings
	err      error
}

func (f *fakeResources) ResourceAlertSettings(context.Context) (control.HostResourceAlertSettings, error) {
	return f.settings, f.err
}

func (f *fakeResources) ResourceAlerts(context.Context) (control.HostResourceAlertsResult, error) {
	return control.HostResourceAlertsResult{}, f.err
}

func demoResources(t *testing.T) *fakeResources {
	t.Helper()
	return &fakeResources{fakeHostProposals: demoFreeProposals(t, false), settings: resourcealert.DefaultSettings()}
}

func toResources(m *Model, h *fakeResources) {
	m.hostProps = h
	send(m, "tab:monitoring/resources", "down")
}

func demoAlerts() []resourcealert.Alert {
	since := time.Date(2026, 3, 4, 9, 30, 0, 0, time.UTC)
	return []resourcealert.Alert{
		{Subject: resourcealert.Subject{Kind: resourcealert.KindDisk, Mount: "/srv"}, Level: resourcealert.LevelCritical, Since: since, Value: 96.5, Threshold: 95},
		{Subject: resourcealert.Subject{Kind: resourcealert.KindForecast, Mount: "/var"}, Level: resourcealert.LevelWarning, Since: since.Add(time.Hour), Value: 3.2, Threshold: 7},
		{Subject: resourcealert.Subject{Kind: resourcealert.KindLoad}, Level: resourcealert.LevelWarning, Since: since.Add(2 * time.Hour), Value: 1.7, Threshold: 1.5},
	}
}

func TestGoldenResourcesPage(t *testing.T) {
	goldenSystem(t, "resources.page", func(t *testing.T, m *Model) { toResources(m, demoResources(t)) })
}

func TestGoldenResourcesBroken(t *testing.T) {
	goldenSystem(t, "resources.broken", func(t *testing.T, m *Model) {
		h := demoResources(t)
		h.err = control.NewError(control.CodeInternal, "the settings file /var/lib/qhost/resource-alerts.json of the resource alerts cannot be used (invalid). "+
			"Fix or remove the file; until then the watch for scarce resources does not run")
		toResources(m, h)
	})
}

func TestGoldenOverviewResources(t *testing.T) {
	goldenOverviewScreens(t, "overview.resources", func(m *Model) {
		m.loc = time.UTC
		alertsMsg{alertsRead{resRead: true, resources: demoAlerts()}}.applyTo(m)
	})
}

func TestResourcesPageShowsTheSettingsInWords(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	toResources(m, demoResources(t))
	contains(t, m, "Alerts", "Disk space", "85 %", "95 %", "5m", "Memory with swap", "10m", "CPU load", "1.5x", "15m", "under 7 days", "beyond its threshold")
}

func TestResourcesChangeAsksAndRunsTheSetCommandOverSudo(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	toResources(m, demoResources(t))
	f.report = `{"disk_warning":90}`
	send(m, "enter")
	if !m.formShown() || m.set.form.kind != formResources {
		t.Fatalf("enter opens no form:\n%s", m.render())
	}
	send(m, clearAndType(2, "90")...)
	send(m, seq(keys("down", "down"), clearAndType(2, "10m"))...)
	send(m, "ctrl+s")
	if screen := flat(m.render()); !strings.Contains(screen, "$ sudo qhost host resource-alert-settings set --disk-warning=90 --disk-duration=10m0s") {
		t.Fatalf("the question lacks the command:\n%s", screen)
	}
	send(m, "y")
	want := []string{"sudo-fake", "qhost-fake", "host", "resource-alert-settings", "set", "--disk-warning=90", "--disk-duration=10m0s", "--output", "json"}
	if len(f.execs) != 1 || !slices.Equal(f.execs[0].Args, want) {
		t.Fatalf("commands %v, want %q", f.execs, want)
	}
}

func TestResourcesForecastSwitchAndHorizon(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	toResources(m, demoResources(t))
	f.report = `{"forecast":false}`
	send(m, "down", "down", "down", "down", "enter", "pick:next")
	send(m, seq(keys("down"), clearAndType(1, "14"))...)
	send(m, "ctrl+s", "y")
	want := []string{"sudo-fake", "qhost-fake", "host", "resource-alert-settings", "set", "--forecast=false", "--forecast-days=14", "--output", "json"}
	if len(f.execs) != 1 || !slices.Equal(f.execs[0].Args, want) {
		t.Fatalf("commands %v, want %q", f.execs, want)
	}
}

func TestResourcesWithoutChangeAsksNothing(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	toResources(m, demoResources(t))
	send(m, "enter", "ctrl+s")
	if m.modal != nil || len(f.reqs) != 0 || m.formShown() {
		t.Fatalf("saving without a change asked or ran something: %v", f.reqs)
	}
}

func TestResourcesRefuseANumberThatIsNone(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	toResources(m, demoResources(t))
	send(m, "enter")
	send(m, clearAndType(2, "lots")...)
	send(m, "ctrl+s")
	if m.modal != nil || len(f.reqs) != 0 || !strings.Contains(flat(m.render()), "Warning at is not valid: lots") {
		t.Fatalf("a text that is no number was not refused in the form:\n%s", m.render())
	}
}

func TestOverviewNamesTheMostSevereResourceSituation(t *testing.T) {
	m := overviewModel(t, i18n.English, wideWidth, overviewRows)
	m.loc = time.UTC
	if hints := m.hostHints(); len(hints) != 0 {
		t.Fatalf("hints without a situation: %+v", hints)
	}
	alertsMsg{alertsRead{resRead: true, resources: demoAlerts()}}.applyTo(m)
	hints := m.hostHints()
	if len(hints) != 3 || hints[0].key != resourcesKey+":0" {
		t.Fatalf("hints: %+v", hints)
	}
	if want := "Disk space /srv at 96.5 % (limit 95 %), since 03-04 09:30"; hints[0].label != "critical" || !strings.Contains(hints[0].word, want) {
		t.Errorf("line %q %q lacks %q", hints[0].label, hints[0].word, want)
	}
	if want := "disk /var full in 3.2 days (limit 7), since 03-04 10:30"; !strings.Contains(hints[1].word, want) {
		t.Errorf("line %q lacks %q", hints[1].word, want)
	}
	if want := "CPU load at 1.7x (limit 1.5x), since 03-04 11:30"; !strings.Contains(hints[2].word, want) {
		t.Errorf("line %q lacks %q", hints[2].word, want)
	}
	more := append(demoAlerts(), resourcealert.Alert{Subject: resourcealert.Subject{Kind: resourcealert.KindMemory}, Level: resourcealert.LevelWarning,
		Since: time.Date(2026, 3, 4, 12, 0, 0, 0, time.UTC), Value: 91, Threshold: 90})
	alertsMsg{alertsRead{resRead: true, resources: more}}.applyTo(m)
	if hints = m.hostHints(); len(hints) != 3 || !strings.HasSuffix(hints[2].word, "and 1 more") {
		t.Fatalf("the rest is not counted: %+v", hints)
	}
	alertsMsg{alertsRead{resRead: true}}.applyTo(m)
	if hints = m.hostHints(); len(hints) != 0 {
		t.Fatalf("an ended situation is still named: %+v", hints)
	}
}

func TestOverviewLineOfResourcesOpensTheAlertsPage(t *testing.T) {
	m := overviewModel(t, i18n.English, wideWidth, overviewRows)
	m.loc = time.UTC
	alertsMsg{alertsRead{resRead: true, resources: demoAlerts()}}.applyTo(m)
	m.render()
	i := slices.IndexFunc(m.ov.items, func(it ovItem) bool { return it.key == resourcesKey+":0" })
	if i < 0 {
		t.Fatalf("no line for the situations:\n%s", m.render())
	}
	m.ov.pick(i)
	m.overviewOpen()
	if m.area != areaSystem || m.sys.page != pageResources || m.areaOf(m.area) != areaMonitoring {
		t.Fatalf("the line opens %s, page %s", m.area, m.sys.page)
	}
}
