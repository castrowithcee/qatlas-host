package tui

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/hostmetrics"
	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-host/internal/control"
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
		if line := statusLine(m); !strings.Contains(line, "C  12%") {
			t.Errorf("area %s has no usage in the status bar: %q", key, line)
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
		line := statusLine(m)
		wants := []string{"C  12%", "R  83%", "D  96%", "N ↓"}
		if width == narrowWidth {
			wants = []string{"R  83%", "D  96%"} // what is not in trouble gives way to the states
		}
		for _, want := range wants {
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
	send(m, toLook...)
	contains(t, m, "usage line", "footer", "up to two lines")
	toGeneralField(t, m, uiprefs.FieldUsageLine)
	send(m, "pick:next")                 // off
	send(m, "down", "down", "pick:prev") // footer: one line, below the status bar
	if len(s.calls) != 2 || s.calls[1].UsageLine || s.calls[1].FooterRows != 1 {
		t.Fatalf("saved %+v, want the line off and one footer row", s.calls)
	}
	if m.usage.on || m.prefs.FooterRows != 1 {
		t.Fatalf("not applied at once: chain %v, footer rows %d", m.usage.on, m.prefs.FooterRows)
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

// usageCard rests the pointer on the value id of the status bar and is the screen with what opens there.
func usageCard(t *testing.T, m *Model, id string) string {
	t.Helper()
	m.ptr.Tip.Delay = time.Nanosecond
	m.View()
	x, y := targetCell(t, m, func(r kittui.MouseResult) bool { return r.Action == actOpenUsage && r.Item == id })
	if cmd := move(m, x, y); cmd != nil {
		m.Update(cmd())
	}
	return ansi.Strip(m.View().Content)
}

func TestTheUsageCardShowsEveryValueWithItsFullName(t *testing.T) {
	own := func(lang i18n.Lang) *Model {
		m := newTestModel(t, lang, demoBackend(), wideWidth, goldenRows)
		m.usage.sample = func(ctx context.Context) (hostmetrics.Snapshot, error) {
			s, err := fixedSample(12, 25, 96)(ctx)
			s.Memory.Used, s.Memory.Total = 2<<30, 8<<30
			return s, err
		}
		m.prefs.UsageLine = true
		drain(m, m.usageCmd())
		return m
	}
	fed := func(r control.HostUsageResult) *Model {
		f := newFakeUsage()
		m, sent, _ := feedModel(t, f)
		waitFor(t, f.started, "the stream to open")
		f.emit <- r
		take(t, m, sent)
		return m
	}
	for name, tc := range map[string]struct {
		m          *Model
		ids        []string
		want, miss []string
	}{
		"own": {own(i18n.English), []string{"cpu", "memory", "disk", "network"},
			[]string{"CPU ", "Memory ", "2.0 of 8 GB", "Disk ", "Network ", "2.0 KB/s"}, []string{"GPU", "Swap"}},
		"own, German": {own(i18n.German), []string{"cpu"}, []string{"Arbeitsspeicher ", "2.0 von 8 GB", "Platte ", "Netz "}, nil},
		"service": {fed(gpuSample()), []string{"cpu", "gpu"},
			[]string{"CPU ", "Memory ", "Swap ", "1.0 of 2 GB", "Disk ", "30.0 of 100 GB", "GPU ", "61%", "Network "}, nil},
		"older service": {fed(feedSample()), []string{"cpu"}, []string{"CPU ", "Memory "}, []string{"GPU", "│   Network"}},
	} {
		t.Run(name, func(t *testing.T) {
			tc.m.mouseOn = true
			for _, id := range tc.ids {
				page := ansi.Strip(tc.m.View().Content)
				shown := usageCard(t, tc.m, id)
				if shown == page {
					t.Fatalf("no card on %s:\n%s", id, shown)
				}
				for _, want := range tc.want {
					if !strings.Contains(shown, want) {
						t.Errorf("the card on %s lacks %q:\n%s", id, want, shown)
					}
				}
				for _, miss := range tc.miss {
					if strings.Contains(shown, miss) {
						t.Errorf("the card on %s shows %q:\n%s", id, miss, shown)
					}
				}
				move(tc.m, 0, 0)
			}
			// The status bar keeps the short names, however much room it has.
			if line := statusLine(tc.m); !strings.Contains(line, "C ") || strings.Contains(line, "CPU") {
				t.Errorf("the status bar: %q", line)
			}
		})
	}
}

func TestNoUsageCardWithTooltipsOffAndAClickOpensUsage(t *testing.T) {
	m := usageModel(t, i18n.English, wideWidth, goldenRows)
	m.mouseOn, m.tips.Off = true, true
	if shown := usageCard(t, m, "cpu"); strings.Contains(shown, "Memory ") {
		t.Fatalf("a card with the tooltips off:\n%s", shown)
	}
	x, y := targetCell(t, m, func(r kittui.MouseResult) bool { return r.Item == "disk" && r.Action == actOpenUsage })
	clickAt(m, x, y)
	if m.tabArea() != areaMonitoring || m.sys.use.shownMetric() != "disk" {
		t.Fatalf("area %s, value %s", m.tabArea(), m.sys.use.shownMetric())
	}
}
