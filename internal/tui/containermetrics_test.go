package tui

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// fakeMetricsBackend is the fake backend whose deploy services answer the setting of the container metrics, by
// engine; an engine without an entry is an older service that does not know the command.
type fakeMetricsBackend struct {
	*fakeBackend
	hours map[string]int64
	errs  map[string]error
}

func (f *fakeMetricsBackend) ContainerMetricsSettings(ctx context.Context) (control.ContainerMetricsSettings, error) {
	e := callTarget(ctx)
	if err := f.errs[e]; err != nil {
		return control.ContainerMetricsSettings{}, err
	}
	if h, ok := f.hours[e]; ok {
		return control.ContainerMetricsSettings{HourSeconds: h}, nil
	}
	return control.ContainerMetricsSettings{}, control.NewError(control.CodeUnknownCommand, "unknown command")
}

const day = 86400

// toMetricsField opens Host with the settings read and the cursor on the first field of the container metrics,
// which follows the four fields of the usage history.
func toMetricsField(t *testing.T, m *Model, b *fakeMetricsBackend, engines ...string) {
	t.Helper()
	m.snap.engines = engines
	m.backend = b
	toHistoryField(t, m, demoHistory(t))
	send(m, "down", "down", "down", "down")
}

func oneService() *fakeMetricsBackend {
	return &fakeMetricsBackend{fakeBackend: demoBackend(), hours: map[string]int64{"system": 90 * day}}
}

func twoServices() *fakeMetricsBackend {
	return &fakeMetricsBackend{fakeBackend: demoBackend(), hours: map[string]int64{"system": 90 * day, "rootless:alice": 30 * day}}
}

func TestGoldenSettingsContainerMetrics(t *testing.T) {
	goldenSystem(t, "settings.metrics", func(t *testing.T, m *Model) { toMetricsField(t, m, oneService(), "system") })
}

func TestGoldenSettingsContainerMetricsTwoServices(t *testing.T) {
	goldenSystem(t, "settings.metrics.two", func(t *testing.T, m *Model) {
		toMetricsField(t, m, twoServices(), "system", "rootless:alice")
	})
}

func TestGoldenSettingsContainerMetricsBroken(t *testing.T) {
	goldenSystem(t, "settings.metrics.broken", func(t *testing.T, m *Model) {
		b := oneService()
		b.errs = map[string]error{"system": control.NewError(control.CodeInternal, "the settings file /var/lib/qhost/container-metrics.json of the container metrics cannot be used (invalid). "+
			"Fix or remove the file; until then the hourly values are kept for 1825 days")}
		m.snap.engines, m.backend = []string{"system"}, b
		toHistoryField(t, m, demoHistory(t))
		send(m, "down", "down", "down") // the line is read-only, so the cursor stops on the last field before it
	})
}

func TestContainerMetricsOneServiceHasOneFieldWithoutInstance(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	toMetricsField(t, m, oneService(), "system")
	screen := flat(m.render())
	if !strings.Contains(screen, "Keep container metrics") || strings.Contains(screen, "(system)") || !strings.Contains(screen, "90d") {
		t.Fatalf("one service shows no plain field:\n%s", screen)
	}
}

func TestContainerMetricsSeveralServicesNameTheirInstance(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	toMetricsField(t, m, twoServices(), "system", "rootless:alice")
	if n := len(m.free.metrics); n != 2 {
		t.Fatalf("%d fields read", n)
	}
	send(m, "down")
	contains(t, m, "Keep container metrics", "(system)", "(rootless:alice)", "30d")
}

func TestContainerMetricsMissingForAnOldServiceOrNoService(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	old := oneService()
	old.hours = nil
	toMetricsField(t, m, old, "system")
	if strings.Contains(m.render(), "Keep container metrics") || len(m.free.metrics) != 0 {
		t.Fatalf("an old service got a field:\n%s", m.render())
	}
	m, _ = systemModel(t, i18n.English, wideWidth, 40)
	none := oneService()
	m.snap.engines = nil
	m.backend = none
	toHistoryField(t, m, demoHistory(t))
	if len(m.free.metrics) != 0 {
		t.Fatal("a field without a deploy service")
	}
}

func TestContainerMetricsBrokenFileIsReadOnlyAndAsksNothing(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	b := oneService()
	b.errs = map[string]error{"system": control.NewError(control.CodeInternal, "the settings file /var/lib/qhost/container-metrics.json cannot be used")}
	toMetricsField(t, m, b, "system")
	if got := held(m, fieldMetrics+"system").Text; !strings.Contains(got, "/var/lib/qhost/container-metrics.json") {
		t.Fatalf("the section shows %q", got)
	}
	send(m, "ctrl+s")
	if m.modal != nil || len(f.execs) != 0 {
		t.Fatalf("saving asked or ran something: %v", f.execs)
	}
}

func TestContainerMetricsRetentionAsksAndRunsTheSetCommandOverSudo(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	toMetricsField(t, m, oneService(), "system")
	f.report = `{"raw":"48h","hours":"180d"}`
	send(m, clearAndType(3, "180d")...)
	send(m, "ctrl+s")
	contains(t, m, "Change how long the hourly container metrics are kept?")
	if len(f.execs) != 0 {
		t.Fatalf("something ran before the answer: %v", f.execs)
	}
	send(m, "y")
	want := []string{"sudo-fake", "qhost-fake", "container", "metrics-settings", "set", "--hours", "180d", "--output", "json"}
	if len(f.execs) != 1 || !slices.Equal(f.execs[0].Args, want) {
		t.Fatalf("commands %v, want %q", f.execs, want)
	}
	contains(t, m, "retention of the container metrics is saved")
}

func TestContainerMetricsOnlyTheChangedInstanceIsSetWithItsEngine(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	toMetricsField(t, m, twoServices(), "system", "rootless:alice")
	f.report = `{"hours":"7d"}`
	send(m, "down")
	send(m, clearAndType(3, "7d")...)
	send(m, "ctrl+s", "y")
	want := []string{"sudo-fake", "qhost-fake", "container", "metrics-settings", "set", "--hours", "7d", "--output", "json", "--engine", "rootless:alice"}
	if len(f.execs) != 1 || !slices.Equal(f.execs[0].Args, want) {
		t.Fatalf("commands %v, want %q", f.execs, want)
	}
}

func TestContainerMetricsRefusesTextThatIsNoDurationBeforeAsking(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	toMetricsField(t, m, oneService(), "system")
	send(m, clearAndType(3, "soon")...)
	send(m, "ctrl+s")
	if m.modal != nil || len(f.execs) != 0 || !strings.Contains(flat(m.render()), "Keep container metrics is not a duration: soon") {
		t.Fatalf("a text that is no duration was not refused in the form:\n%s", m.render())
	}
}

func TestContainerMetricsWithoutChangeAsksNothing(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	toMetricsField(t, m, twoServices(), "system", "rootless:alice")
	send(m, "ctrl+s")
	if m.modal != nil || len(f.execs) != 0 {
		t.Fatalf("saving without a change asked or ran something: %v", f.execs)
	}
}

func TestSavingSeveralThingsAsksForEachAndALaterOneSurvivesARefusal(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	toMetricsField(t, m, twoServices(), "system", "rootless:alice")
	m.prefs.Language = uiprefs.LanguageEnglish
	// both instances, and the history before them
	send(m, clearAndType(3, "60d")...)
	send(m, "down")
	send(m, clearAndType(3, "7d")...)
	send(m, "up", "up", "up", "up", "up", "pick:next") // the hour field of the history, then the on/off choice above it
	send(m, "ctrl+s")
	contains(t, m, "Change the settings of the usage history?")
	send(m, "n")
	contains(t, m, "Change how long the hourly container metrics are kept?", "--hours 60d")
	send(m, "n")
	contains(t, m, "--hours 7d", "--engine rootless:alice")
	f.report = `{"hours":"7d"}`
	send(m, "y")
	want := []string{"sudo-fake", "qhost-fake", "container", "metrics-settings", "set", "--hours", "7d", "--output", "json", "--engine", "rootless:alice"}
	if len(f.execs) != 1 || !slices.Equal(f.execs[0].Args, want) {
		t.Fatalf("commands %v, want only %q", f.execs, want)
	}
}

func TestContainerMetricsTextsExistInBothLanguages(t *testing.T) {
	for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
		m, _ := systemModel(t, lang, wideWidth, 40)
		for id := range metricsEnglish() {
			if m.text.Lookup(id) == "" {
				t.Errorf("%s: no text for %s", lang, id)
			}
		}
	}
	if len(metricsEnglish()) != len(metricsGerman()) {
		t.Errorf("%d English texts, %d German", len(metricsEnglish()), len(metricsGerman()))
	}
}
