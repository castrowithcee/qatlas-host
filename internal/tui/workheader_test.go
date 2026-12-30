package tui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// demoRun is the run the demo backend names as active for web-shop, 42 seconds before testNow.
const demoRun = "20261030T150000Z-0000000b"

// quietBackend is the demo backend with nothing under way.
func quietBackend() *fakeBackend {
	b := demoBackend()
	setActive(b, "web-shop", "")
	return b
}

// busyBackend has three works under way: a run of mail-relay, the one of web-shop and the maintenance window.
func busyBackend() *fakeBackend {
	b := demoBackend()
	setActive(b, "mail-relay", "20261030T145900Z-00000011")
	b.status.Window.Open, b.status.Window.Running, b.status.Window.LastRun = true, true, testNow.Add(-5*time.Minute)
	return b
}

// endRun lets the run of the stack end; the fake hands out its own stacks, which the model holds since the last read.
func endRun(b *fakeBackend, stack string) {
	b.status.Engine.Stacks = slices.Clone(b.status.Engine.Stacks)
	setActive(b, stack, "")
}

// statusLine is the last line of the screen, the status bar.
func statusLine(m *Model) string {
	screen := m.render()
	return screen[strings.LastIndex(screen, "\n")+1:]
}

// header is the first line of the screen.
func header(m *Model) string {
	head, _, _ := strings.Cut(m.render(), "\n")
	return head
}

func TestRunningWorkTakesNoRoomAtRest(t *testing.T) {
	m := newTestModel(t, i18n.English, quietBackend(), wideWidth, goldenRows)
	send(m, "down", "R")
	if marks := m.workMarks(); len(marks) != 0 || timersOf[m].pulses != 0 {
		t.Fatalf("at rest: marks %v, pulses %d", marks, timersOf[m].pulses)
	}
	send(m, "f3")
	if m.modal != nil || toldResult(m) != "Nothing is running." {
		t.Fatalf("the list opened at rest: %q", toldResult(m))
	}
}

func TestRunningWorkShowsEveryRunAndTheWindowCounted(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, goldenRows)
	if h := statusLine(m); !strings.Contains(h, "⠋ Run web-shop 0:42") {
		t.Fatalf("status bar %q", h)
	}
	m = newTestModel(t, i18n.English, busyBackend(), wideWidth, goldenRows)
	if h := statusLine(m); !strings.Contains(h, "Run mail-relay 1:42 +2") {
		t.Fatalf("status bar %q", h)
	}
	send(m, "f3")
	contains(t, m, "3 running", "Run mail-relay 1:42", "Run web-shop 0:42", "Maintenance window 5:00")
	if strings.Contains(m.render(), "show progress") {
		t.Fatal("the list offers a progress view without an update of the interface")
	}
	send(m, "esc")
	if m.modal != nil {
		t.Fatal("esc kept the list")
	}
	// The pulse steps the wait indicator and the running time.
	m.now = func() time.Time { return testNow.Add(time.Second) }
	m.Update(pulseMsg{})
	if h := statusLine(m); !strings.Contains(h, "⠙ Run mail-relay 1:43 +2") {
		t.Fatalf("status bar after a pulse %q", h)
	}
}

func TestAClickOnTheRunningWorkOpensTheList(t *testing.T) {
	m, _ := newMouseModel(t)
	x, y := cellOf(t, m, "Run web-shop")
	clickAt(m, x, y)
	if m.modal == nil || !strings.Contains(m.render(), "1 running") {
		t.Fatalf("the click did not open the list:\n%s", m.render())
	}
}

func TestPulseReadsEveryFiveSecondsOnlyWhileWorkRuns(t *testing.T) {
	b := demoBackend()
	m := newTestModel(t, i18n.English, b, wideWidth, goldenRows)
	r := timersOf[m]
	send(m, "down", "up")
	if r.pulses != 1 {
		t.Fatalf("%d pulses armed, want one", r.pulses)
	}
	status := b.called("status")
	m.Update(pulseMsg{})
	if m.loading || r.pulses != 2 {
		t.Fatalf("a pulse within five seconds read (%v) or armed no next one (%d)", m.loading, r.pulses)
	}
	// A pulse while one is under way arms no second.
	send(m, "down")
	if r.pulses != 2 {
		t.Fatalf("%d pulses", r.pulses)
	}
	m.now = func() time.Time { return testNow.Add(fastRefresh) }
	_, cmd := m.Update(pulseMsg{})
	if !m.loading {
		t.Fatal("no read after five seconds of running work")
	}
	endRun(b, "web-shop")
	drain(m, cmd)
	if b.called("status") != status+1 {
		t.Fatalf("status read %d times", b.called("status")-status)
	}
	// The run ended: its end is shown, but nothing is read any more.
	m.now = func() time.Time { return testNow.Add(2 * fastRefresh) }
	m.Update(pulseMsg{})
	if m.loading {
		t.Fatal("read with nothing running")
	}
	m.now = func() time.Time { return testNow.Add(fastRefresh + endShown) }
	pulses := r.pulses
	m.Update(pulseMsg{})
	if len(m.hw.ends) != 0 || r.pulses != pulses || len(m.workMarks()) != 0 {
		t.Fatalf("at rest again: ends %v, pulses %d", m.hw.ends, r.pulses-pulses)
	}
}

func TestPulseReadsNothingWhileEveryServiceWaits(t *testing.T) {
	m, _ := waitModel(t)
	m.now = func() time.Time { return testNow.Add(time.Minute) }
	m.Update(pulseMsg{})
	if m.loading {
		t.Fatal("the pulse read although every service waits")
	}
}

func TestAnEndedRunShowsItsResultBriefly(t *testing.T) {
	b := demoBackend()
	m := newTestModel(t, i18n.English, b, wideWidth, goldenRows)
	endRun(b, "web-shop")
	b.runs.Runs[0].Result = "rolled-back"
	load(t, m)
	if h := statusLine(m); !strings.Contains(h, "Run web-shop: failed") || strings.Contains(h, "⠋") {
		t.Fatalf("status bar %q", h)
	}
	m.now = func() time.Time { return testNow.Add(endShown) }
	m.Update(pulseMsg{})
	if h := statusLine(m); strings.Contains(h, "web-shop") {
		t.Fatalf("the end stays: %q", h)
	}
	// Without a record the run just ended; the window too.
	b = busyBackend()
	m = newTestModel(t, i18n.English, b, wideWidth, goldenRows)
	endRun(b, "mail-relay")
	b.status.Window = &control.WindowResult{}
	load(t, m)
	send(m, "f3")
	contains(t, m, "Run web-shop 0:42", "Maintenance window: ended", "Run mail-relay: ended")
}

func TestOwnActionShowsInTheHeaderAndItsEnd(t *testing.T) {
	b := demoBackend()
	m := newActionModel(t, b)
	selectStack(t, m, "demo-stack")
	send(m, "a", "y")
	if h := statusLine(m); !strings.Contains(h, "Deploy demo-stack: succeeded") {
		t.Fatalf("status bar %q", h)
	}
	m = newTestModel(t, i18n.English, b, wideWidth, progressRows)
	held := startUpdate(t, m, b, "demo-stack")
	load(t, m)
	// The run the update made is the action of the interface, no run of its own.
	if h := statusLine(m); !strings.Contains(h, "Update demo-stack 0:00 +1") {
		t.Fatalf("status bar %q", h)
	}
	send(m, "esc", "go:runs", "f3")
	contains(t, m, "Update demo-stack 0:00", "Run web-shop", "Show progress")
	send(m, "l")
	if m.shownProgress() == nil {
		t.Fatalf("the list did not lead into the progress view:\n%s", m.render())
	}
	endRun(b, "demo-stack")
	answerHeld(t, m, &held)
	load(t, m)
	if h := statusLine(m); !strings.Contains(h, "Update demo-stack: succeeded") || strings.Contains(h, "Run demo-stack") {
		t.Fatalf("status bar %q", h)
	}
}

func TestClockText(t *testing.T) {
	for d, want := range map[time.Duration]string{-time.Second: "0:00", 42 * time.Second: "0:42",
		12*time.Minute + 5*time.Second: "12:05", time.Hour + 2*time.Minute + 3*time.Second: "1:02:03"} {
		if got := clockText(d); got != want {
			t.Errorf("clockText(%v) = %q, want %q", d, got, want)
		}
	}
}

func TestRunningWorkNamesWhatTheWindowWaitsFor(t *testing.T) {
	for _, c := range []struct {
		lang    i18n.Lang
		waiting string
		want    string
	}{
		{i18n.English, "backup", "Maintenance window waits for a backup 5:00"},
		{i18n.English, "window", "Maintenance window waits for another window 5:00"},
		{i18n.English, "something-new", "Maintenance window waits for another heavy task 5:00"},
		{i18n.German, "host-update", "Wartungsfenster wartet auf ein Host-Update 5:00"},
		{i18n.English, "report", "Maintenance window waits for the security report 5:00"},
		{i18n.German, "report", "Wartungsfenster wartet auf den Sicherheitsbericht 5:00"},
	} {
		b := busyBackend()
		b.status.Window.WaitingFor = c.waiting
		m := newTestModel(t, c.lang, b, wideWidth, goldenRows)
		send(m, "f3")
		contains(t, m, c.want)
	}
}
