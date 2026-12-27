package tui

import (
	"errors"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

// sudoClock is a model that runs as an unprivileged user, whose sudo is a counter and whose clock and timer the test
// moves; nothing real runs.
type sudoClock struct {
	m     *Model
	now   time.Time
	waits []time.Duration
	calls int
	live  bool
	set   []int
}

func newSudoClock(t *testing.T, minutes int) *sudoClock {
	t.Helper()
	c := &sudoClock{now: time.Date(2030, 1, 2, 9, 0, 0, 0, time.UTC)}
	c.m = newTestModel(t, i18n.English, demoBackend(), wideWidth, 30)
	c.m.euid = func() int { return 1000 }
	c.m.now = func() time.Time { return c.now }
	c.m.after = func(d time.Duration, fn func(time.Time) tea.Msg) tea.Cmd {
		c.waits = append(c.waits, d)
		// The wake-up reaches the model only through fire, so a drain of other commands never loops on it.
		return func() tea.Msg {
			if !c.live {
				return nil
			}
			return fn(c.now)
		}
	}
	c.m.sudo = sudoState{SudoForget: SudoForget{Minutes: minutes, Forget: func() error { c.calls++; return nil },
		SetMinutes: func(n int) { c.set = append(c.set, n) }}}
	return c
}

// fire advances the clock by d and delivers the wake-up the model asked for; it returns the command of the answer.
func (c *sudoClock) fire(cmd tea.Cmd, d time.Duration) tea.Cmd {
	c.now = c.now.Add(d)
	c.live = true
	msg := cmd()
	c.live = false
	_, next := c.m.Update(msg)
	return next
}

func TestSudoIsForgottenAfterTheIdleTimeAndNothingShows(t *testing.T) {
	c := newSudoClock(t, 5)
	notice, result, failure := toldNotice(c.m), toldResult(c.m), toldFailure(c.m)
	cmd := c.m.sudoArm()
	if len(c.waits) != 1 || c.waits[0] != 5*time.Minute {
		t.Fatalf("waits %v", c.waits)
	}
	forget := c.fire(cmd, 5*time.Minute)
	if c.calls != 0 || forget == nil {
		t.Fatalf("calls %d before the command ran", c.calls)
	}
	if msg := forget(); msg != nil || c.calls != 1 {
		t.Fatalf("msg %v, calls %d", msg, c.calls)
	}
	if toldNotice(c.m) != notice || toldResult(c.m) != result || toldFailure(c.m) != failure {
		t.Fatal("the interface says something after forgetting")
	}
	// A quiet interface calls sudo once: later messages arm nothing until the next input.
	c.m.Update(tickMsg{})
	if len(c.waits) != 1 {
		t.Fatalf("a timer after forgetting: %v", c.waits)
	}
}

func TestInputRestartsTheIdleTime(t *testing.T) {
	c := newSudoClock(t, 5)
	cmd := c.m.sudoArm()
	c.now = c.now.Add(3 * time.Minute)
	c.m.Update(keyMsg("down"))
	if len(c.waits) != 1 {
		t.Fatalf("input armed a second timer: %v", c.waits)
	}
	rest := c.fire(cmd, 2*time.Minute) // five minutes after the arming, two after the key
	if c.calls != 0 || len(c.waits) != 2 || c.waits[1] != 3*time.Minute {
		t.Fatalf("calls %d, waits %v", c.calls, c.waits)
	}
	if forget := c.fire(rest, 3*time.Minute); forget == nil {
		t.Fatal("no forgetting after the rest of the idle time")
	} else {
		forget()
	}
	if c.calls != 1 {
		t.Fatalf("calls %d", c.calls)
	}
}

func TestInputAfterForgettingArmsTheTimerAgain(t *testing.T) {
	c := newSudoClock(t, 1)
	c.fire(c.m.sudoArm(), time.Minute)()
	c.m.Update(keyMsg("down"))
	if len(c.waits) != 2 || c.waits[1] != time.Minute {
		t.Fatalf("waits %v", c.waits)
	}
}

func TestACommandAsRootRenewsTheIdleTime(t *testing.T) {
	c := newSudoClock(t, 5)
	cmd := c.m.sudoArm()
	c.now = c.now.Add(4 * time.Minute)
	c.m.Update(hostRanMsg{after: func([]byte, error) tea.Cmd { return nil }})
	if next := c.fire(cmd, time.Minute); len(c.waits) != 2 || c.waits[1] != 4*time.Minute || next == nil {
		t.Fatalf("waits %v", c.waits)
	}
	if c.calls != 0 {
		t.Fatalf("calls %d", c.calls)
	}
}

func TestSudoIsForgottenWhenTheInterfaceEnds(t *testing.T) {
	c := newSudoClock(t, 5)
	c.m.forgetSudoOnQuit()
	if c.calls != 1 {
		t.Fatalf("calls %d", c.calls)
	}
}

func TestRunningAsRootThereIsNothingToForget(t *testing.T) {
	c := newSudoClock(t, 5)
	c.m.euid = func() int { return 0 }
	if cmd := c.m.sudoArm(); cmd != nil {
		t.Fatal("a timer as root")
	}
	c.m.forgetSudoOnQuit()
	if c.calls != 0 {
		t.Fatalf("calls %d", c.calls)
	}
	if hint := c.m.text.Lookup(c.m.sudoField().Hint); !strings.Contains(hint, "Does not apply") {
		t.Fatalf("hint %q", hint)
	}
}

func TestAFailedSudoCallIsIgnored(t *testing.T) {
	c := newSudoClock(t, 5)
	c.m.sudo.Forget = func() error { return errors.New("invented failure") }
	c.m.forgetSudoOnQuit()
	forget := c.fire(c.m.sudoArm(), 5*time.Minute)
	if msg := forget(); msg != nil {
		t.Fatalf("msg %v", msg)
	}
}

func TestTheIdleTimeIsChosenInGeneralAndHandedToTheStore(t *testing.T) {
	c := newSudoClock(t, 0) // a device without the key: the default shows
	s := &savedPrefs{}
	c.m.prefs = generalModel(t, s).prefs
	c.m.savePrefs = s.save
	if got := c.m.sudoField().Value.Choice; got != "5" {
		t.Fatalf("default %q", got)
	}
	send(c.m, toGeneral...)
	for c.m.set.form != nil && string(c.m.set.form.form.Focused()) != fieldSudoForget {
		send(c.m, "down")
	}
	send(c.m, "pick:next")
	send(c.m, save...)
	if len(c.set) == 0 || c.set[len(c.set)-1] != 10 || c.m.sudo.Minutes != 10 {
		t.Fatalf("store got %v, minutes %d", c.set, c.m.sudo.Minutes)
	}
	// A failed write puts the old value back, so the store never keeps what was not saved.
	s.err = errors.New("invented failure")
	send(c.m, toGeneral...)
	for c.m.set.form != nil && string(c.m.set.form.form.Focused()) != fieldSudoForget {
		send(c.m, "down")
	}
	send(c.m, "pick:next")
	send(c.m, save...)
	if c.set[len(c.set)-1] != 10 || c.m.sudo.Minutes != 10 {
		t.Fatalf("store got %v, minutes %d", c.set, c.m.sudo.Minutes)
	}
}

func TestSighupEndsTheInterface(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 30)
	sigs := make(chan os.Signal)
	in, typed, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = in.Close(); _ = typed.Close() })
	p := newProgram(t.Context(), noInit{m}, sigs, tea.WithInput(in), tea.WithOutput(&strings.Builder{}), tea.WithWindowSize(wideWidth, 30))
	// The signal arrives before Run starts, the earliest moment it can come.
	sigs <- syscall.SIGHUP
	done := make(chan error, 1)
	go func() { _, err := p.Run(); done <- err }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("the interface ended with %v", err)
		}
	case <-time.After(testwait.Scale(10 * time.Second)):
		t.Fatal("SIGHUP did not end the interface")
	}
}
