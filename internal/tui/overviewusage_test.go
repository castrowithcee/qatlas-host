package tui

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/usage"
)

// fakeUsage is a host service: a stream that gives what the test emits, or fails at once with streamErr.
type fakeUsage struct {
	mu        sync.Mutex
	streamErr error
	readErr   error
	read      control.HostUsageResult
	streams   int
	reads     int
	emit      chan control.HostUsageResult
	started   chan struct{}
	stopped   chan struct{}
}

func newFakeUsage() *fakeUsage {
	return &fakeUsage{emit: make(chan control.HostUsageResult), started: make(chan struct{}, 8), stopped: make(chan struct{}, 8)}
}

func (f *fakeUsage) UsageStream(ctx context.Context, each func(control.HostUsageResult) error) error {
	f.mu.Lock()
	f.streams++
	err := f.streamErr
	f.mu.Unlock()
	f.started <- struct{}{}
	defer func() { f.stopped <- struct{}{} }()
	if err != nil {
		return err
	}
	for {
		select {
		case r := <-f.emit:
			if err := each(r); err != nil {
				return err
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (f *fakeUsage) Usage(context.Context) (control.HostUsageResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads++
	return f.read, f.readErr
}

func (f *fakeUsage) counts() (streams, reads int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.streams, f.reads
}

func waitFor(t *testing.T, ch <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
	}
}

// ovUsageModel is the demo model at Stacks with the fake host service; what the stream sends arrives on the
// returned channel and is applied with take.
func ovUsageModel(t *testing.T, f *fakeUsage) (*Model, chan tea.Msg) {
	t.Helper()
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, goldenRows)
	sent := make(chan tea.Msg, 8)
	m.usageSrc, m.send = f, func(msg tea.Msg) { sent <- msg }
	return m, sent
}

func take(t *testing.T, m *Model, sent chan tea.Msg) {
	t.Helper()
	select {
	case msg := <-sent:
		_, cmd := m.Update(msg)
		drain(m, cmd)
	case <-time.After(5 * time.Second):
		t.Fatal("no message from the stream")
	}
}

func cpu(p float64) *float64 { return &p }

func sample() control.HostUsageResult {
	return control.HostUsageResult{CPUPercent: cpu(42), Cores: 4, Load: &usage.Load{One: 1, Five: 0.5, Fifteen: 0.25},
		Memory:      &usage.Memory{TotalBytes: 8 << 30, UsedBytes: 2 << 30, AvailableBytes: 6 << 30},
		Filesystems: []usage.Filesystem{{Mount: "/srv/example", TotalBytes: 100 << 30, UsedBytes: 95 << 30, FreeBytes: 5 << 30}}}
}

func TestOverviewIsTheStartAreaUnlessAnotherIsSaved(t *testing.T) {
	for start, want := range map[string]kittui.AreaID{"": areaOverview, "deployment": areaStacks, "platform": areaSettings, "host": areaSystem} {
		m, err := newModel(config{backend: demoBackend(), lang: i18n.English, start: toArea(start)})
		if err != nil {
			t.Fatal(err)
		}
		if m.area != want {
			t.Errorf("start %q: area %s, want %s", start, m.area, want)
		}
	}
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, goldenRows)
	send(m, "go:overview")
	if m.area != areaOverview {
		t.Fatalf("overview: area %s", m.area)
	}
	send(m, "go:stacks")
	if m.area != areaStacks {
		t.Fatalf("stacks: area %s", m.area)
	}
}

func toArea(s string) kittui.AreaID { return kittui.AreaID(s) }

func TestTheStreamRunsOnlyWhileTheOverviewIsShown(t *testing.T) {
	f := newFakeUsage()
	m, sent := ovUsageModel(t, f)
	if n, _ := f.counts(); n != 0 {
		t.Fatalf("%d streams opened outside the overview", n)
	}
	send(m, "go:overview")
	waitFor(t, f.started, "the stream to open")
	f.emit <- sample()
	take(t, m, sent)
	screen := m.render()
	for _, want := range []string{"CPU", "42 %", "Load", "4 cores", "Memory", "2.0/8.0 GiB", "25 %", "Swap", "/srv/example", "95 %"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the screen lacks %q:\n%s", want, screen)
		}
	}
	send(m, "go:stacks")
	waitFor(t, f.stopped, "the stream to close")
	send(m, "go:overview")
	waitFor(t, f.started, "the stream to open again")
	// Leaving the interface closes it as well.
	press(m, "q")
	waitFor(t, f.stopped, "the stream to close on quit")
	if n, r := f.counts(); n != 2 || r != 0 {
		t.Fatalf("%d streams and %d single reads", n, r)
	}
}

func TestAServiceWithoutTheStreamOrWithItsLimitIsReadEveryRefresh(t *testing.T) {
	for name, code := range map[string]string{"older service": control.CodeUnknownCommand, "stream limit": control.CodeBusy} {
		t.Run(name, func(t *testing.T) {
			f := newFakeUsage()
			f.streamErr, f.read = control.NewError(code, "refused"), sample()
			m, sent := ovUsageModel(t, f)
			m.Update(tea.WindowSizeMsg{Width: wideWidth, Height: goldenRows + 2}) // room for the reason below the tiles
			send(m, "go:overview")
			take(t, m, sent) // the end of the stream: the single read follows at once
			if _, r := f.counts(); r != 1 {
				t.Fatalf("%d single reads after the stream ended", r)
			}
			screen := m.render()
			if !strings.Contains(screen, "42 %") || !strings.Contains(screen, "Read every 30 s") {
				t.Fatalf("no values or no reason:\n%s", screen)
			}
			drain(m, m.usageTick())
			// A service without the stream is only read; one at its limit is asked for the stream again.
			if code == control.CodeBusy {
				waitFor(t, f.started, "the first stream")
				waitFor(t, f.started, "the second try")
			}
			n, r := f.counts()
			if code == control.CodeUnknownCommand && (n != 1 || r != 2) || code == control.CodeBusy && n != 2 {
				t.Fatalf("after a refresh: %d streams, %d single reads", n, r)
			}
		})
	}
}

func TestMissingValuesAreEmptyAndAnUnreachableServiceIsShown(t *testing.T) {
	f := newFakeUsage()
	m, sent := ovUsageModel(t, f)
	send(m, "go:overview")
	waitFor(t, f.started, "the stream to open")
	f.emit <- control.HostUsageResult{Memory: sample().Memory}
	take(t, m, sent)
	screen := m.render()
	if !strings.Contains(screen, "Swap") || strings.Contains(screen, "rror") || strings.Contains(screen, "Read every") {
		t.Fatalf("a missing swap is no plain empty line:\n%s", screen)
	}

	down := newFakeUsage()
	down.streamErr = errors.New("connection refused")
	m, sent = ovUsageModel(t, down)
	send(m, "go:overview")
	take(t, m, sent)
	if screen := m.render(); !strings.Contains(screen, "cannot be reached") {
		t.Fatalf("no sign that the host service is down:\n%s", screen)
	}
	// The next refresh tries the stream again.
	drain(m, m.usageTick())
	waitFor(t, down.started, "the second try")
}

// goldenOverview draws the overview with the given state of the load section.
func goldenOverview(t *testing.T, prefix string, set func(*ovUsageState)) {
	t.Helper()
	for name, lang := range goldenLangs {
		for size, width := range goldenSizes {
			t.Run(name+"."+size, func(t *testing.T) {
				m := newTestModel(t, lang, demoBackend(), width, goldenRows)
				send(m, "go:overview")
				m.ov.usage.shown = true
				set(&m.ov.usage)
				screen := m.render()
				checkScreen(t, screen, width, goldenRows)
				checkGolden(t, prefix+"."+name+"."+size+".golden", screen+"\n")
			})
		}
	}
}

func TestGoldenOverviewUsage(t *testing.T) {
	goldenOverview(t, "overview.usage", func(u *ovUsageState) { s := sample(); u.cur = &s })
}

func TestGoldenOverviewUsageFallback(t *testing.T) {
	goldenOverview(t, "overview.usage.fallback", func(u *ovUsageState) {
		s := sample()
		s.Swap = &usage.Memory{TotalBytes: 2 << 30, UsedBytes: 1 << 30, AvailableBytes: 1 << 30}
		u.cur, u.reason = &s, textUsageNoStream
	})
}

func TestGoldenOverviewUsageUnreachable(t *testing.T) {
	goldenOverview(t, "overview.usage.down", func(u *ovUsageState) { u.err = errors.New("connection refused") })
}
