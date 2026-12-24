package tui

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/hostmetrics"
	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// fixedSample is the invented measurement of the tests: calm CPU, a warning on RAM, a failure on the disk.
func fixedSample(cpu, mem, disk float64) sampler {
	return func(context.Context) (hostmetrics.Snapshot, error) {
		return hostmetrics.Snapshot{
			CPU:         hostmetrics.Load{Percent: cpu, Available: true},
			Memory:      hostmetrics.Usage{Percent: mem, Available: true},
			Filesystems: []hostmetrics.Filesystem{{Path: "/", Usage: hostmetrics.Usage{Percent: disk, Available: true}}},
			Network:     hostmetrics.Network{ReceivedPerSecond: 2048, SentPerSecond: 100, Available: true},
		}, nil
	}
}

// usageModel is a model whose line shows the fixed measurement, taken once.
func usageModel(t *testing.T, lang i18n.Lang, width, rows int) *Model {
	t.Helper()
	m := newTestModel(t, lang, demoBackend(), width, rows)
	m.usage.sample = fixedSample(12, 83, 96)
	m.prefs.UsageLine = true
	drain(m, m.usageCmd())
	return m
}

func TestGoldenUsageLine(t *testing.T) {
	for name, lang := range goldenLangs {
		for size, width := range goldenSizes {
			t.Run(name+"."+size, func(t *testing.T) {
				m := usageModel(t, lang, width, goldenRows)
				screen := m.render()
				checkScreen(t, screen, width, goldenRows)
				checkGolden(t, "usageline."+name+"."+size+".golden", screen+"\n")
			})
		}
	}
}

func TestUsageLineShowsInEveryArea(t *testing.T) {
	m := usageModel(t, i18n.English, wideWidth, goldenRows)
	seen := map[kittui.AreaID]bool{}
	for _, key := range []string{"go:overview", "go:stacks", "go:runs", "go:settings", "go:containers", "go:proposals", "go:system"} {
		send(m, "esc", "esc", key)
		seen[m.area] = true
		if lines := strings.SplitN(m.render(), "\n", 3); !strings.Contains(lines[1], "C  12%") {
			t.Errorf("area %s has no usage line under the header:\n%s", key, strings.Join(lines[:2], "\n"))
		}
	}
	if len(seen) != 7 {
		t.Fatalf("the digits reached %d areas, want 7", len(seen))
	}
}

func TestUsageLineMarksWarningAndFailure(t *testing.T) {
	m := usageModel(t, i18n.English, wideWidth, goldenRows)
	byID := map[string]kittui.UsageLevel{}
	for _, v := range m.usage.values {
		byID[v.ID] = v.Level
	}
	if byID["cpu"] != kittui.UsageNormal || byID["memory"] != kittui.UsageWarn || byID["disk"] != kittui.UsageFail {
		t.Fatalf("levels %v, want cpu normal, memory warn at 83, disk fail at 96", byID)
	}
	if !strings.Contains(m.render(), "R  83%") {
		t.Fatal("the line is not on the screen")
	}
}

func TestUsageLineShowsInitialsAtEveryWidth(t *testing.T) {
	for _, width := range []int{narrowWidth, wideWidth, 200} {
		m := usageModel(t, i18n.English, width, goldenRows)
		line := strings.Split(m.render(), "\n")[1]
		for _, want := range []string{"C  12%", "R  83%", "D  96%", "N ↓"} {
			if !strings.Contains(line, want) {
				t.Errorf("width %d: the usage line lacks %q: %q", width, want, line)
			}
		}
	}
}

func TestUsageLineUsesAsciiArrowsWithoutIcons(t *testing.T) {
	m := usageModel(t, i18n.English, wideWidth, goldenRows)
	m.prefs.Icons = uiprefs.IconsNone
	drain(m, m.sampleCmd())
	for _, v := range m.usage.values {
		if v.ID == "network" && !strings.Contains(v.Text, "v2.0K") {
			t.Fatalf("network %q, want ASCII arrows", v.Text)
		}
	}
}

func TestUsageLineStartsOneTickAndMeasuresEveryTwoSeconds(t *testing.T) {
	m := usageModel(t, i18n.English, wideWidth, goldenRows)
	r := timersOf[m]
	if len(r.waits) != 1 || r.waits[0] != liveLoadEvery {
		t.Fatalf("timers %v, want one of %v", r.waits, liveLoadEvery)
	}
	calls := 0
	m.usage.sample = func(ctx context.Context) (hostmetrics.Snapshot, error) {
		calls++
		return fixedSample(1, 1, 1)(ctx)
	}
	r.fire(t, m)
	if calls != 1 || len(r.waits) != 1 {
		t.Fatalf("%d measurements and %d timers after a tick, want 1 and 1", calls, len(r.waits))
	}
}

func TestUsageLineOffMeasuresNothingAndStaleTickStartsNoChain(t *testing.T) {
	m := usageModel(t, i18n.English, wideWidth, goldenRows)
	r := timersOf[m]
	calls := 0
	m.usage.sample = func(context.Context) (hostmetrics.Snapshot, error) { calls++; return hostmetrics.Snapshot{}, nil }
	m.prefs.UsageLine = false
	if m.usageCmd() != nil || m.usage.on || m.usage.values != nil {
		t.Fatal("the chain or the values outlive the line")
	}
	r.fire(t, m) // the tick of the run that was going
	if calls != 0 || len(r.waits) != 0 {
		t.Fatalf("%d measurements and %d timers after the line went off", calls, len(r.waits))
	}
	if strings.Contains(m.render(), "R  83%") {
		t.Fatal("the line is still drawn")
	}
	// Off and on again within one tick: the old tick must not run next to the new chain.
	m.prefs.UsageLine = true
	drain(m, m.usageCmd())
	m.prefs.UsageLine = false
	m.usageCmd()
	m.prefs.UsageLine = true
	drain(m, m.usageCmd())
	before := len(r.waits)
	r.fire(t, m)
	r.fire(t, m)
	if calls != 0 && len(r.waits) > before {
		t.Fatalf("stale ticks grew the chain: %d timers", len(r.waits))
	}
}

func TestUsageLineWithoutSourceStartsNothing(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, goldenRows)
	m.prefs.UsageLine = true
	if m.usageCmd() != nil || m.usage.on {
		t.Fatal("a chain started without a source")
	}
}

func TestUsageCommandSwitchesAndSaves(t *testing.T) {
	s := &savedPrefs{}
	m := usageModel(t, i18n.English, wideWidth, goldenRows)
	m.savePrefs = s.save
	runCommand(m, "usage")
	if m.prefs.UsageLine || m.usage.on || len(s.calls) != 1 || s.calls[0].UsageLine {
		t.Fatalf("off: prefs %v on %v saves %+v", m.prefs.UsageLine, m.usage.on, s.calls)
	}
	runCommand(m, "usage")
	if !m.prefs.UsageLine || !m.usage.on || len(s.calls) != 2 || !s.calls[1].UsageLine {
		t.Fatalf("on: prefs %v on %v saves %+v", m.prefs.UsageLine, m.usage.on, s.calls)
	}
}

func TestUsageCommandWithoutPlaceToSaveChangesNothing(t *testing.T) {
	m := usageModel(t, i18n.English, wideWidth, goldenRows)
	m.savePrefs = nil
	runCommand(m, "usage")
	if !m.prefs.UsageLine || !m.usage.on {
		t.Fatal("the line switched although nothing was saved")
	}
}

func TestGeneralSavesUsageLineAndFooterRows(t *testing.T) {
	s := &savedPrefs{}
	m := generalModel(t, s)
	m.usage.sample = fixedSample(1, 1, 1)
	m.prefs.UsageLine = true
	drain(m, m.usageCmd())
	send(m, toGeneral...)
	contains(t, m, "usage line", "footer", "up to two lines")
	toGeneralField(t, m, uiprefs.FieldUsageLine)
	send(m, "right")         // off
	send(m, "down", "right") // footer: one line
	send(m, save...)
	if len(s.calls) != 1 || s.calls[0].UsageLine || s.calls[0].FooterRows != 1 {
		t.Fatalf("saved %+v, want the line off and one footer row", s.calls)
	}
	if m.usage.on || m.prefs.FooterRows != 1 {
		t.Fatalf("not applied at once: chain %v, footer rows %d", m.usage.on, m.prefs.FooterRows)
	}
}

func TestFooterWithTwoRowsKeepsHintsTheOneRowDrops(t *testing.T) {
	// The second line opens only while the workspace keeps kittui.FooterMinWorkspace rows.
	one := newTestModel(t, i18n.English, demoBackend(), narrowWidth, 30)
	two := newTestModel(t, i18n.English, demoBackend(), narrowWidth, 30)
	one.prefs.FooterRows, two.prefs.FooterRows = 1, 2
	lines := func(m *Model) []string { return strings.Split(strings.TrimRight(m.render(), "\n"), "\n") }
	a, b := lines(one), lines(two)
	if len(a) != len(b) {
		t.Fatalf("the screen height changed: %d and %d", len(a), len(b))
	}
	words := func(ls []string) int { return len(strings.Fields(strings.Join(ls[len(ls)-2:], " "))) }
	if words(b) <= words(a) {
		t.Fatalf("two footer rows show no more hints:\n%s\n\n%s", strings.Join(a[len(a)-2:], "\n"), strings.Join(b[len(b)-2:], "\n"))
	}
}

func TestPreferencesHoldTheUsageLineAndFooterAcrossARestart(t *testing.T) {
	schema, err := PrefsSchema()
	if err != nil {
		t.Fatal(err)
	}
	if p := uiprefs.Default(schema); !p.UsageLine || p.FooterRows != 2 {
		t.Fatalf("defaults %+v, want the line on and two footer rows", p)
	}
	path := t.TempDir() + "/ui.yaml"
	p := uiprefs.Default(schema)
	p.UsageLine, p.FooterRows = false, 1
	if err := uiprefs.Save(path, p, schema); err != nil {
		t.Fatal(err)
	}
	got, warnings := uiprefs.Load(path, schema)
	if len(warnings) != 0 || got.UsageLine || got.FooterRows != 1 {
		t.Fatalf("read back %+v with %v", got, warnings)
	}
}

// A preferences file keeps the chosen number of footer lines; one that names none gets two.
func TestAPreferencesFileOfAnEarlierVersionKeepsItsFooterRows(t *testing.T) {
	schema, err := PrefsSchema()
	if err != nil {
		t.Fatal(err)
	}
	for content, want := range map[string]int{"mouse: true\n": 2, "footer: 1\n": 1, "footer: 2\n": 2} {
		path := t.TempDir() + "/ui.yaml"
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if got, warnings := uiprefs.Load(path, schema); len(warnings) != 0 || got.FooterRows != want {
			t.Errorf("%q: %d footer rows, want %d (%v)", content, got.FooterRows, want, warnings)
		}
	}
}
