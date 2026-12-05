package tui

import (
	"context"
	"testing"

	"github.com/castrowithcee/qatlas-kit/hostmetrics"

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

func TestTheStreamFeedsLineAndOverviewAndTheLineRests(t *testing.T) {
	f := newFakeUsage()
	m, sent := ovUsageModel(t, f)
	calls := 0
	m.usage.sample = func(ctx context.Context) (hostmetrics.Snapshot, error) {
		calls++
		return fixedSample(7, 7, 7)(ctx)
	}
	m.prefs.UsageLine = true
	drain(m, m.usageCmd())
	if calls != 1 || !m.usage.on {
		t.Fatalf("own chain: %d measurements, on %v", calls, m.usage.on)
	}
	r := timersOf[m]
	send(m, "1")
	waitFor(t, f.started, "the stream to open")
	if m.usage.on {
		t.Fatal("the own chain runs next to the stream")
	}
	f.emit <- feedSample()
	take(t, m, sent)
	for id, want := range map[string]string{"cpu": "42%", "memory": "25%", "swap": "50%", "disk": "30%"} {
		if got := lineText(m, id); got != want {
			t.Errorf("line %s %q, want %q", id, got, want)
		}
	}
	if lineText(m, "network") != "" {
		t.Error("the line keeps a network value the stream does not give")
	}
	// The tick of the earlier own chain is dropped.
	r.fire(t, m)
	if calls != 1 || len(r.waits) != 0 {
		t.Fatalf("%d measurements, %d timers while the stream feeds", calls, len(r.waits))
	}
	// Leaving the overview resumes the own chain.
	send(m, "2")
	waitFor(t, f.stopped, "the stream to close")
	if !m.usage.on || calls != 2 || lineText(m, "network") == "" {
		t.Fatalf("after leaving: on %v, %d measurements", m.usage.on, calls)
	}
}

func TestABrokenStreamHandsTheLineBackItsOwnChain(t *testing.T) {
	f := newFakeUsage()
	m, sent := ovUsageModel(t, f)
	calls := 0
	m.usage.sample = func(ctx context.Context) (hostmetrics.Snapshot, error) {
		calls++
		return fixedSample(7, 7, 7)(ctx)
	}
	m.prefs.UsageLine = true
	drain(m, m.usageCmd())
	f.streamErr = control.NewError(control.CodeBusy, "refused")
	f.read = sample()
	send(m, "1")
	take(t, m, sent) // the end of the stream
	if !m.usage.on || calls != 2 {
		t.Fatalf("after the break: on %v, %d measurements", m.usage.on, calls)
	}
	// A new try of the stream at the refresh is not the case in single mode, so the line keeps measuring.
	r := timersOf[m]
	r.fire(t, m) // the tick of the first run is stale
	r.fire(t, m)
	if calls != 3 {
		t.Fatalf("%d measurements after a tick", calls)
	}
}

func TestAStreamThatEndsLaterResumesTheLineAndTheRetryStopsItAgain(t *testing.T) {
	f := newFakeUsage()
	m, sent := ovUsageModel(t, f)
	calls := 0
	m.usage.sample = func(ctx context.Context) (hostmetrics.Snapshot, error) {
		calls++
		return fixedSample(7, 7, 7)(ctx)
	}
	m.prefs.UsageLine = true
	send(m, "1")
	waitFor(t, f.started, "the stream to open")
	f.mu.Lock()
	f.streamErr = control.NewError("other", "gone")
	f.mu.Unlock()
	// End the open stream: close it from the service side by cancelling nothing, so deliver the end by hand.
	_, cmd := m.Update(usageMsg{gen: m.ov.usage.gen, err: control.NewError("other", "gone"), done: true})
	drain(m, cmd)
	if !m.usage.on || calls != 1 {
		t.Fatalf("after the end: on %v, %d measurements", m.usage.on, calls)
	}
	drain(m, m.usageTick())
	drain(m, m.usageCmd()) // onTick runs it right after usageTick
	waitFor(t, f.started, "the retry")
	if m.usage.on {
		t.Fatal("the line measures next to the retried stream")
	}
	_ = sent
}

func TestNoLineNoMeasurementWhileTheOverviewShows(t *testing.T) {
	f := newFakeUsage()
	m, sent := ovUsageModel(t, f)
	calls := 0
	m.usage.sample = func(context.Context) (hostmetrics.Snapshot, error) { calls++; return hostmetrics.Snapshot{}, nil }
	m.prefs.UsageLine = false
	send(m, "1")
	waitFor(t, f.started, "the stream to open")
	f.emit <- feedSample()
	take(t, m, sent)
	send(m, "2")
	waitFor(t, f.stopped, "the stream to close")
	if calls != 0 || m.usage.on || m.usage.values != nil || len(timersOf[m].waits) != 0 {
		t.Fatalf("%d measurements, on %v, values %v", calls, m.usage.on, m.usage.values)
	}
}

func TestTheStreamOpensWithTheSharedTick(t *testing.T) {
	if int(liveLoadEvery.Seconds()) < control.HostUsageStreamMinSeconds || liveLoadEvery%1e9 != 0 {
		t.Fatalf("tick %v is not whole seconds within the stream limits", liveLoadEvery)
	}
}
