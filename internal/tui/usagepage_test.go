package tui

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/usage"
)

// fakeUsageSeries is the fake host service with an invented stored history; asked records every period read.
type fakeUsageSeries struct {
	*fakeHostProposals
	err   error
	asked []time.Duration
}

func (f *fakeUsageSeries) UsageHistory(_ context.Context, a control.HostUsageHistoryArgs) (control.HostUsageHistoryResult, error) {
	from, _ := time.Parse(time.RFC3339, a.From)
	to, _ := time.Parse(time.RFC3339, a.To)
	f.asked = append(f.asked, to.Sub(from))
	if f.err != nil {
		return control.HostUsageHistoryResult{}, f.err
	}
	res := control.HostUsageHistoryResult{Resolution: "minute", From: from, To: to}
	series := func(metric, mount string, total int64, scale float64) {
		s := control.HostUsageSeries{Metric: metric, Mount: mount, TotalBytes: total}
		for at := from; at.Before(to); at = at.Add(to.Sub(from) / 60) {
			v := scale * float64(at.Sub(from)) / float64(to.Sub(from))
			s.Points = append(s.Points, control.HostUsagePoint{Time: at.Unix(), Value: &v})
		}
		res.Series = append(res.Series, s)
	}
	series("cpu_percent", "", 0, 90)
	series("load_one", "", 0, 3)
	series("memory_used_bytes", "", 0, 6<<30)
	series("swap_used_bytes", "", 0, 1<<30)
	series("filesystem_used_bytes", "/", 100<<30, 40<<30)
	series("filesystem_used_bytes", "/srv", 200<<30, 90<<30)
	return res, nil
}

func liveResult() control.HostUsageResult {
	cpu := 42.0
	return control.HostUsageResult{CPUPercent: &cpu, Cores: 4, Load: &usage.Load{One: 1.5},
		Memory: &usage.Memory{TotalBytes: 8 << 30, UsedBytes: 4 << 30}, Swap: &usage.Memory{TotalBytes: 2 << 30, UsedBytes: 1 << 30},
		Filesystems: []usage.Filesystem{{Mount: "/", TotalBytes: 100 << 30, UsedBytes: 40 << 30}, {Mount: "/srv", TotalBytes: 200 << 30, UsedBytes: 90 << 30}}}
}

// toUsage opens Monitoring > Usage with the invented history and two live measurements.
func toUsage(m *Model, h *fakeUsageSeries) {
	m.hostProps = h
	m.feedUsage(liveResult())
	m.feedUsage(liveResult())
	send(m, "tab:monitoring/usage", "tab")
}

func usageFake(t *testing.T, err error) *fakeUsageSeries {
	t.Helper()
	return &fakeUsageSeries{fakeHostProposals: demoFreeProposals(t, false), err: err}
}

func TestGoldenUsagePage(t *testing.T) {
	goldenSystem(t, "usage.page", func(t *testing.T, m *Model) { toUsage(m, usageFake(t, nil)) })
}

func TestGoldenUsagePageDisk(t *testing.T) {
	goldenSystem(t, "usage.disk", func(t *testing.T, m *Model) {
		toUsage(m, usageFake(t, nil))
		m.showUsageMetric("disk")
	})
}

func TestGoldenUsagePageHistoryOff(t *testing.T) {
	goldenSystem(t, "usage.off", func(t *testing.T, m *Model) {
		toUsage(m, usageFake(t, control.NewError(control.CodeNoHistory, "off")))
	})
}

func TestUsagePageReadsEveryPeriod(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	h := usageFake(t, nil)
	toUsage(m, h)
	send(m, "W", "W", "W", "W")
	want := []time.Duration{time.Hour, 24 * time.Hour, 7 * 24 * time.Hour, time.Hour}
	if !slices.Equal(h.asked, want) {
		t.Fatalf("read %v, want %v", h.asked, want)
	}
	for _, id := range []string{"cpu", "load", "memory", "swap", "disk"} {
		m.showUsageMetric(id)
		if screen := m.render(); !strings.Contains(screen, "peak") || !strings.Contains(screen, "-1 h") {
			t.Errorf("%s has no stored history:\n%s", id, screen)
		}
	}
	for _, mount := range []string{"/", "/srv"} {
		if !strings.Contains(flat(m.render()), " "+mount+" ") {
			t.Errorf("no chart of %s:\n%s", mount, m.render())
		}
	}
}

func TestUsagePageDropsAnOvertakenAnswer(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	toUsage(m, usageFake(t, nil))
	stale := usageHistoryMsg{gen: m.sys.use.gen - 1, span: time.Hour, err: control.NewError(control.CodeNoHistory, "off")}
	stale.applyTo(m)
	if m.sys.use.err != nil || m.sys.use.res == nil {
		t.Fatal("a stale answer replaced the history")
	}
}

func TestUsagePageShowsLiveValuesWithoutHistory(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	toUsage(m, usageFake(t, control.NewError(control.CodeNoHistory, "off")))
	m.free.hist = histState{known: true}
	screen := flat(m.render())
	if !strings.Contains(screen, "History is off") || !strings.Contains(screen, "42 %") {
		t.Fatalf("no hint or no live value:\n%s", m.render())
	}
	m.mouseOn = true
	m.render()
	clickOn(t, m, "History is off")
	if !m.set.pane.open || m.set.pane.view.Section() != sectionHost {
		t.Fatalf("the hint opened no settings of the host:\n%s", m.render())
	}
}

func TestAClickOnAUsageValueOpensThePageWithIt(t *testing.T) {
	for label, metric := range map[string]string{"C ": "cpu", "R ": "memory", "D ": "disk"} {
		m := usageModel(t, i18n.English, wideWidth, goldenRows)
		m.mouseOn = true
		m.hostProps = usageFake(t, nil)
		m.render()
		clickOn(t, m, label)
		if m.page() != "monitoring/usage" || m.sys.use.shownMetric() != metric {
			t.Errorf("click on %q led to %s with %s", label, m.page(), m.sys.use.shownMetric())
		}
	}
}

// Without the usage line the page still measures, and leaving it ends that.
func TestUsagePageMeasuresWithoutTheUsageLine(t *testing.T) {
	m := usageModel(t, i18n.English, wideWidth, goldenRows)
	m.hostProps = usageFake(t, nil)
	m.prefs.UsageLine = false
	drain(m, m.usageCmd())
	if m.usage.on {
		t.Fatal("a hidden line still measures")
	}
	drain(m, m.openUsagePage("cpu"))
	drain(m, m.syncOverview())
	if !m.usage.on || len(m.sys.use.live) == 0 || len(m.usage.values) != 0 {
		t.Fatalf("on %v, %d readings, line %v", m.usage.on, len(m.sys.use.live), m.usage.values)
	}
	send(m, "go:overview")
	if m.usage.on {
		t.Fatal("the page measures after it was left")
	}
}
