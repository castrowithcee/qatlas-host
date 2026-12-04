package tui

import (
	"context"
	"math"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// fakeLinesHost is a host service that also reads the history.
type fakeLinesHost struct {
	*fakeUsage
	hmu   sync.Mutex
	res   control.HostUsageHistoryResult
	err   error
	calls int
}

func (f *fakeLinesHost) UsageHistory(context.Context) (control.HostUsageHistoryResult, error) {
	f.hmu.Lock()
	defer f.hmu.Unlock()
	f.calls++
	return f.res, f.err
}

func (f *fakeLinesHost) count() int {
	f.hmu.Lock()
	defer f.hmu.Unlock()
	return f.calls
}

// clockMinute is the minute of the invented clock of these tests.
const clockMinute = int64(981_000_000 / 60)

func atMinute(n int64) time.Time { return time.Unix((clockMinute+n)*60+7, 0) }

func point(minute int64, mean float64) control.HostUsagePoint {
	return control.HostUsagePoint{Time: (clockMinute + minute) * 60, Mean: &mean}
}

func cpuLines(points ...control.HostUsagePoint) control.HostUsageHistoryResult {
	return control.HostUsageHistoryResult{Resolution: "minute", Series: []control.HostUsageSeries{{Metric: "cpu_percent", Points: points}}}
}

func linesModel(t *testing.T, f *fakeLinesHost) (*Model, chan struct{}) {
	t.Helper()
	m, _ := ovUsageModel(t, f.fakeUsage)
	m.usageSrc = f
	m.now = func() time.Time { return atMinute(0) }
	return m, f.started
}

func TestSparkAveragesAMinuteLeavesGapsAndKeepsAnHour(t *testing.T) {
	var s spark
	s.add(10, 10)
	s.add(10, 20)
	s.add(13, 40)
	if len(s.vals) != 4 || s.vals[0] != 15 || !math.IsNaN(s.vals[1]) || !math.IsNaN(s.vals[2]) || s.vals[3] != 40 {
		t.Fatalf("vals %v", s.vals)
	}
	s.add(12, 99) // an older minute changes nothing
	if s.vals[3] != 40 {
		t.Fatalf("vals %v", s.vals)
	}
	for i := int64(14); i < 200; i++ {
		s.add(i, 1)
	}
	if len(s.vals) != sparkMinutes || s.first != 200-sparkMinutes {
		t.Fatalf("%d values from %d", len(s.vals), s.first)
	}
}

func TestTheHistoryIsAskedOncePerVisit(t *testing.T) {
	f := &fakeLinesHost{fakeUsage: newFakeUsage(), res: cpuLines(point(-2, 10))}
	m, started := linesModel(t, f)
	send(m, "1")
	waitFor(t, started, "the stream to open")
	f.emit <- sample()
	drain(m, m.usageTick())
	send(m, "R")
	drain(m, m.overviewTick())
	if n := f.count(); n != 1 {
		t.Fatalf("%d reads of the history in one visit", n)
	}
	send(m, "2")
	waitFor(t, f.stopped, "the stream to close")
	send(m, "1")
	waitFor(t, started, "the stream to open again")
	if n := f.count(); n != 2 {
		t.Fatalf("%d reads after the second visit", n)
	}
}

func TestTheLineFillsFromTheHistoryAndContinuesPerMinute(t *testing.T) {
	f := &fakeLinesHost{fakeUsage: newFakeUsage(), res: cpuLines(point(-4, 0), point(-3, 100), point(-1, 50))}
	m, started := linesModel(t, f)
	send(m, "1")
	waitFor(t, started, "the stream to open")
	s := m.ov.usage.lines.series["cpu_percent"]
	if s == nil || len(s.vals) != 4 || !math.IsNaN(s.vals[2]) {
		t.Fatalf("history not applied: %+v", s)
	}
	// Two measurements of one minute give their mean, the next minute a new point.
	for _, v := range []struct {
		minute int64
		cpu    float64
	}{{0, 20}, {0, 40}, {1, 80}} {
		m.now = func() time.Time { return atMinute(v.minute) }
		r := sample()
		r.CPUPercent = &v.cpu
		m.ov.usage.lines.record(r, m.now())
	}
	want := []float64{0, 100, math.NaN(), 50, 30, 80}
	got := m.ov.usage.lines.series["cpu_percent"].vals
	if len(got) != len(want) {
		t.Fatalf("vals %v", got)
	}
	for i := range want {
		if got[i] != want[i] && !(math.IsNaN(got[i]) && math.IsNaN(want[i])) {
			t.Fatalf("vals %v, want %v", got, want)
		}
	}
	// The gap stays blank on the screen.
	r := sample()
	m.ov.usage.cur = &r
	screen := m.render()
	line := m.styles.Sparkline(got, 0, 100, 6)
	if !strings.Contains(screen, strings.TrimRight(line, " ")) {
		t.Fatalf("no line %q on the screen:\n%s", line, screen)
	}
	if !strings.Contains(line, " ") {
		t.Fatalf("the gap draws no blank: %q", line)
	}
}

func TestWithoutHistoryAWordTakesTheLineAndNoErrorShows(t *testing.T) {
	for name, f := range map[string]*fakeLinesHost{
		"off":        {fakeUsage: newFakeUsage(), err: control.NewError(control.CodeNoHistory, "the history is off")},
		"unreadable": {fakeUsage: newFakeUsage(), err: context.DeadlineExceeded},
	} {
		t.Run(name, func(t *testing.T) {
			m, started := linesModel(t, f)
			send(m, "1")
			waitFor(t, started, "the stream to open")
			r := sample()
			m.ov.usage.cur = &r
			screen := m.render()
			if !strings.Contains(screen, "No history") || strings.Contains(screen, "rror") || strings.Contains(screen, "history is off") {
				t.Fatalf("screen:\n%s", screen)
			}
			// The line builds up from the live values alone.
			m.ov.usage.lines.record(r, m.now())
			if len(m.ov.usage.lines.series["cpu_percent"].vals) != 1 {
				t.Fatal("no live value kept")
			}
		})
	}
	m, _ := ovUsageModel(t, newFakeUsage()) // a source that cannot read the history
	send(m, "1")
	r := sample()
	m.ov.usage.cur = &r
	if !m.ov.usage.lines.off || !strings.Contains(m.render(), "No history") {
		t.Fatal("a source without history shows no word")
	}
}

func TestNarrowRoomShowsTheLastMinutesAndASmallTerminalDropsTheLineBeforeTheBar(t *testing.T) {
	// The first half hour is low and the second is high, so the cells that are high tell how many minutes show.
	vals := make([]float64, 60)
	for i := 30; i < 60; i++ {
		vals[i] = 100
	}
	// 2+3+2+24+2+4+2 = 39 cells come before the line.
	for _, tc := range []struct {
		name    string
		charset kittui.CharsetMode
		perCell int // minutes a cell draws
	}{{"unicode", kittui.CharsetUnicode, 2}, {"ascii", kittui.CharsetASCII, 1}} {
		t.Run(tc.name, func(t *testing.T) {
			m := newTestModelIn(t, i18n.English, demoBackend(), wideWidth, goldenRows, tc.charset)
			cell := func(v float64) string { return m.styles.Sparkline(slices.Repeat([]float64{v}, tc.perCell), 0, 100, 1) }
			low, high := cell(0), cell(100)
			m.ov.usage.lines.series = map[string]*spark{"cpu_percent": {first: clockMinute, vals: vals, n: 1}}
			row := usageRow{label: "CPU", frac: 0.42, bar: true, text: "42 %", key: "cpu_percent", hi: 100}
			cells := sparkMinutes / tc.perCell
			// The line spans the 60 minutes: 30 cells in Unicode, 60 in ASCII, and no more room is used.
			for _, width := range []int{39 + cells, 39 + cells + 20} {
				wide := afterText(m.usageRows([]usageRow{row}, width)[0])
				if strings.Count(wide, high) != cells/2 || strings.Count(wide, low) != cells/2 {
					t.Fatalf("width %d: %q", width, wide)
				}
			}
			// Narrower, the line shows the last minutes only.
			narrow := afterText(m.usageRows([]usageRow{row}, 39+10)[0])
			if strings.Contains(narrow, low) || strings.Count(narrow, high) != 10 {
				t.Fatalf("narrow: %q", narrow)
			}
			bar := m.styles.Bar(0.42, 0, 24)
			for _, width := range []int{39 + sparkMinWidth - 1, 39} {
				got := m.usageRows([]usageRow{row}, width)[0]
				if strings.Contains(afterText(got), high) || !strings.Contains(got, bar) {
					t.Fatalf("width %d keeps the line or loses the bar: %q", width, got)
				}
			}
			if got := afterText(m.usageRows([]usageRow{row}, 39+sparkMinWidth)[0]); !strings.Contains(got, high) {
				t.Fatalf("the smallest line is missing: %q", got)
			}
		})
	}
}

// afterText is the part of a row after its value, where the line stands.
func afterText(row string) string { return row[strings.Index(row, "42 %")+4:] }

func TestGoldenOverviewUsageHistory(t *testing.T) {
	goldenOverview(t, "overview.usage.history", func(u *ovUsageState) {
		s := sample()
		u.cur = &s
		u.lines = lineState{series: map[string]*spark{}}
		for i := int64(0); i < 60; i++ {
			if i%17 == 5 {
				continue
			}
			u.lines.put("cpu_percent", clockMinute+i, float64(i)*100/59)
			u.lines.put("load_one", clockMinute+i, float64(i%8)/2)
			u.lines.put("memory_used_bytes", clockMinute+i, float64(2<<30)+float64(i)*(1<<24))
			u.lines.put(lineKey(metricFilesystem, "/srv/example"), clockMinute+i, float64(80<<30)+float64(i)*(1<<28))
		}
	})
}

func TestGoldenOverviewUsageNoHistory(t *testing.T) {
	goldenOverview(t, "overview.usage.nohistory", func(u *ovUsageState) {
		s := sample()
		u.cur, u.lines = &s, lineState{off: true}
	})
}
