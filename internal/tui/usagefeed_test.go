package tui

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/hostmetrics"
	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/usage"
)

func lineText(m *Model, id string) string {
	for _, v := range m.usage.values {
		if v.ID == id {
			return v.Text
		}
	}
	return ""
}

func feedSample() control.HostUsageResult {
	r := sample()
	r.Swap = &usage.Memory{TotalBytes: 2 << 30, UsedBytes: 1 << 30, AvailableBytes: 1 << 30}
	r.Filesystems = []usage.Filesystem{{Mount: "/", TotalBytes: 100 << 30, UsedBytes: 30 << 30}, {Mount: "/srv/example", TotalBytes: 100 << 30, UsedBytes: 95 << 30}}
	return r
}

// feedModel is a model on Stacks with the line on, the fake host service and an own source that counts its
// measurements. The line asks for the stream and measures once itself until the first measurement of the stream.
func feedModel(t *testing.T, f *fakeUsage) (m *Model, sent chan tea.Msg, calls *int) {
	t.Helper()
	m, sent = ovUsageModel(t, f)
	calls = new(int)
	m.usage.sample = func(ctx context.Context) (hostmetrics.Snapshot, error) {
		*calls++
		return fixedSample(7, 7, 7)(ctx)
	}
	m.prefs.UsageLine = true
	drain(m, m.usageCmd())
	return m, sent, calls
}

func gpuSample() control.HostUsageResult {
	r := feedSample()
	r.Network = &usage.Network{ReceivedBytesPerSecond: 2048, SentBytesPerSecond: 100}
	r.GPUs = []usage.GPU{{Name: "Example GPU", UtilizationPercent: cpu(61)}}
	return r
}

func TestOneStreamFeedsLineAndOverviewOnEveryPage(t *testing.T) {
	f := newFakeUsage()
	m, sent, calls := feedModel(t, f)
	waitFor(t, f.started, "the stream to open")
	if m.area == areaOverview || *calls != 1 || !m.usage.on {
		t.Fatalf("start: area %s, %d own measurements, on %v", m.area, *calls, m.usage.on)
	}
	f.emit <- gpuSample()
	take(t, m, sent)
	if m.usage.on {
		t.Fatal("the own chain runs next to the stream")
	}
	// The line off the overview shows every value of the stream, with network and GPU.
	for id, want := range map[string]string{"cpu": "42%", "memory": "25%", "swap": "50%", "disk": "30%", "gpu": "61%", "network": "↓2.0K ↑100B"} {
		if got := lineText(m, id); got != want {
			t.Errorf("line %s %q, want %q", id, got, want)
		}
	}
}

func TestLineAndOverviewShowTheSameValuesAfterEveryMeasurement(t *testing.T) {
	f := newFakeUsage()
	m, sent, calls := feedModel(t, f)
	waitFor(t, f.started, "the stream to open")
	f.emit <- gpuSample()
	take(t, m, sent)
	// The overview reads the same measurement, on the page where the stream is already open.
	send(m, "go:overview")
	if n, _ := f.counts(); n != 1 || m.ov.usage.cur == nil || *m.ov.usage.cur.CPUPercent != 42 {
		t.Fatalf("overview: %d streams, cur %v", n, m.ov.usage.cur)
	}
	if !strings.Contains(m.render(), "42 %") || lineText(m, "cpu") != "42%" {
		t.Fatal("overview and line differ")
	}
	next := gpuSample()
	next.CPUPercent = cpu(55)
	f.emit <- next
	take(t, m, sent)
	if lineText(m, "cpu") != "55%" || *m.ov.usage.cur.CPUPercent != 55 {
		t.Fatalf("after the next measurement: line %q, overview %v", lineText(m, "cpu"), *m.ov.usage.cur.CPUPercent)
	}
	// The stream does not follow the page, and the own chain stays off.
	send(m, "go:stacks")
	if n, _ := f.counts(); n != 1 || m.usage.on || *calls != 1 {
		t.Fatalf("on a page: %d streams, on %v, %d own measurements", n, m.usage.on, *calls)
	}
}

func TestAServiceWithoutNetworkAndGPUGivesALineWithout(t *testing.T) {
	f := newFakeUsage()
	m, sent, _ := feedModel(t, f)
	waitFor(t, f.started, "the stream to open")
	f.emit <- feedSample()
	take(t, m, sent)
	if lineText(m, "cpu") != "42%" || lineText(m, "network") != "" || lineText(m, "gpu") != "" {
		t.Fatalf("line %+v", m.usage.values)
	}
}

func TestWithoutAServiceTheLineMeasuresItself(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, goldenRows)
	calls := 0
	m.usage.sample = func(ctx context.Context) (hostmetrics.Snapshot, error) { calls++; return fixedSample(7, 7, 7)(ctx) }
	m.prefs.UsageLine = true
	drain(m, m.usageCmd())
	send(m, "go:overview")
	timersOf[m].fire(t, m)
	if calls < 2 || !m.usage.on || lineText(m, "network") == "" || m.ov.usage.shown {
		t.Fatalf("%d own measurements, on %v, network %q, stream wanted %v", calls, m.usage.on, lineText(m, "network"), m.ov.usage.shown)
	}
}

// A refused or broken stream hands the line its own chain; the next refresh tries the stream again and the first
// measurement of that stream takes the chain away.
func TestARefusedOrBrokenStreamHandsTheLineItsOwnChainAndTheReturnTakesItBack(t *testing.T) {
	for name, err := range map[string]error{
		"refused":      control.NewError(control.CodeBusy, "refused"),
		"not admitted": control.NewError("forbidden", "administrators only"),
		"unreachable":  errors.New("connection refused"),
	} {
		t.Run(name, func(t *testing.T) {
			f := newFakeUsage()
			f.streamErr, f.read = err, sample()
			m, sent, calls := feedModel(t, f)
			take(t, m, sent) // the end of the stream
			if !m.usage.on || *calls != 1 || lineText(m, "network") == "" {
				t.Fatalf("after the end: on %v, %d own measurements", m.usage.on, *calls)
			}
			// The service comes back: the refresh opens the stream again and its first measurement ends the chain.
			f.mu.Lock()
			f.streamErr = nil
			f.mu.Unlock()
			drain(m, m.usageCmd())
			drain(m, m.usageTick())
			waitFor(t, f.started, "the second try")
			f.emit <- gpuSample()
			take(t, m, sent)
			if m.usage.on || lineText(m, "gpu") != "61%" {
				t.Fatalf("after the return: on %v, gpu %q", m.usage.on, lineText(m, "gpu"))
			}
			before := *calls
			timersOf[m].fire(t, m) // a tick of the own chain is stale now
			if *calls != before {
				t.Fatalf("the own chain measured next to the stream: %d, was %d", *calls, before)
			}
		})
	}
}

func TestAStreamThatBreaksLaterHandsTheLineItsOwnChain(t *testing.T) {
	f := newFakeUsage()
	m, sent, calls := feedModel(t, f)
	waitFor(t, f.started, "the stream to open")
	f.emit <- gpuSample()
	take(t, m, sent)
	_, cmd := m.Update(usageMsg{gen: m.ov.usage.gen, err: errors.New("gone"), done: true})
	drain(m, cmd)
	if !m.usage.on || *calls != 2 {
		t.Fatalf("after the break: on %v, %d own measurements", m.usage.on, *calls)
	}
}

func TestNoLineAndNoOverviewMeasureNothingAndOpenNoStream(t *testing.T) {
	f := newFakeUsage()
	m, _, calls := feedModel(t, f)
	waitFor(t, f.started, "the stream to open")
	m.prefs.UsageLine = false
	drain(m, m.usageCmd())
	waitFor(t, f.stopped, "the stream to close")
	drain(m, m.usageCmd())
	drain(m, m.usageTick())
	before := *calls
	timersOf[m].fire(t, m)
	if n, _ := f.counts(); n != 1 || *calls != before || m.usage.on || m.usage.values != nil || m.ov.usage.cancel != nil {
		t.Fatalf("%d streams, %d own measurements, on %v, values %v", n, *calls, m.usage.on, m.usage.values)
	}
	// The overview alone opens the stream and leaving it closes the stream again.
	send(m, "go:overview")
	waitFor(t, f.started, "the stream for the overview")
	send(m, "go:stacks")
	waitFor(t, f.stopped, "the stream to close")
	if *calls != before || m.usage.on {
		t.Fatal("the own source measured without a line")
	}
}

func TestTheStreamOpensWithTheSharedTick(t *testing.T) {
	if int(liveLoadEvery.Seconds()) < control.HostUsageStreamMinSeconds || liveLoadEvery%1e9 != 0 {
		t.Fatalf("tick %v is not whole seconds within the stream limits", liveLoadEvery)
	}
}
