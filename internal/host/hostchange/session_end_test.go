package hostchange

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/loginsession"
)

// sessionRunner runs the action in the process pid of w, with a logind that ends a session when loginctl asks it to.
func sessionRunner(t *testing.T, w *sessionWorld, pid int) (*Runner, *logindFake) {
	t.Helper()
	l := &logindFake{w: w}
	reg := NewRegistry()
	if err := RegisterSessionActions(reg, w.host(pid)); err != nil {
		t.Fatal(err)
	}
	j, err := OpenJournal(filepath.Join(t.TempDir(), "host", "journal"), os.Getuid())
	if err != nil {
		t.Fatal(err)
	}
	return &Runner{Registry: reg, Journal: j, Exec: l, SudoUID: 1000, Now: time.Now, Record: func(AuditEntry) error { return nil }}, l
}

type logindFake struct {
	w     *sessionWorld
	calls []string
	// stubborn outlives terminate-session, immortal everything.
	stubborn, immortal bool
}

func (l *logindFake) ops() sessionOps {
	return sessionOps{list: l.w.host(1).Sessions, loginctl: func(_ context.Context, args ...string) error {
		l.calls = append(l.calls, strings.Join(args, " "))
		if l.immortal || l.stubborn && args[0] == "terminate-session" {
			return nil
		}
		l.w.sessions = slices.DeleteFunc(l.w.sessions, func(s loginsession.Session) bool { return s.ID == args[len(args)-1] })
		return nil
	}}
}

func (l *logindFake) Run(ctx context.Context, c Command) ([]byte, error) {
	return nil, runEndSession(ctx, c, l.ops())
}

func (l *logindFake) ids() string {
	var ids []string
	for _, s := range l.w.sessions {
		ids = append(ids, s.ID)
	}
	return strings.Join(ids, " ")
}

func TestSessionEndEndsExactlyTheNamedSession(t *testing.T) {
	r, l := sessionRunner(t, newSessionWorld(t), 105)
	// The session of an attacker with the account of the admin who acts.
	res, err := r.Apply(t.Context(), ActionSessionEnd, SessionEndArgs("demo-admin", "66", sessionBegin), nil)
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.Reversible {
		t.Fatalf("%+v %v", res.Entry, err)
	}
	sameList(t, "journaled", res.Entry.Commands, []string{"[builtin] session-end demo-admin 66 2030-01-02T03:00:00.123456Z"})
	if l.ids() != "10 20 11" || !slices.Equal(l.calls, []string{"terminate-session 66"}) {
		t.Fatalf("left %s after %v", l.ids(), l.calls)
	}
}

func TestSessionEndRefusesEveryOtherSession(t *testing.T) {
	for name, c := range map[string]struct {
		pid  int
		args []string
		want string
	}{
		"ended already":        {105, SessionEndArgs("demo-admin", "67", sessionBegin), "has ended already"},
		"another beginning":    {105, SessionEndArgs("demo-admin", "66", sessionBegin.Add(time.Microsecond)), "is not the named one"},
		"another user":         {105, SessionEndArgs("demo-other", "66", sessionBegin), "is not the named one"},
		"the own one":          {105, SessionEndArgs("demo-admin", "10", sessionBegin), "you are logged in with"},
		"maybe the own one":    {305, SessionEndArgs("demo-admin", "66", sessionBegin), "may be your own"},
		"services of the user": {105, SessionEndArgs("demo-admin", "11", sessionBegin), "holds services"},
	} {
		t.Run(name, func(t *testing.T) {
			r, l := sessionRunner(t, newSessionWorld(t), c.pid)
			_, err := r.Apply(t.Context(), ActionSessionEnd, c.args, nil)
			if _, refused := isRefusal(err); !refused || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("%v", err)
			}
			if len(l.calls) != 0 || l.ids() != "10 66 20 11" {
				t.Fatalf("ended something: %v", l.calls)
			}
		})
	}
	w := newSessionWorld(t)
	w.err = errors.New("no bus")
	r, _ := sessionRunner(t, w, 105)
	if _, err := r.Apply(t.Context(), ActionSessionEnd, SessionEndArgs("demo-admin", "66", sessionBegin), nil); err == nil || !strings.Contains(err.Error(), "cannot be read") {
		t.Fatalf("without logind: %v", err)
	}
}

func TestSessionEndStepChecksTheSessionAgain(t *testing.T) {
	step := func(id string, start time.Time) Command {
		return Command{Argv: append([]string{stepEndSession}, SessionEndArgs("demo-admin", id, start)...), Builtin: true}
	}
	l := &logindFake{w: newSessionWorld(t), stubborn: true}
	if err := runEndSession(t.Context(), step("66", sessionBegin), l.ops()); err != nil {
		t.Fatal(err)
	}
	sameList(t, "a session that does not end", l.calls, []string{"terminate-session 66", "kill-session --signal=SIGKILL 66"})
	// It ended by itself, or another one has its place.
	l.calls = nil
	if err := runEndSession(t.Context(), step("66", sessionBegin), l.ops()); err != nil {
		t.Fatal(err)
	}
	if err := runEndSession(t.Context(), step("10", sessionBegin.Add(time.Hour)), l.ops()); err == nil {
		t.Fatal("another session was taken for the named one")
	}
	if len(l.calls) != 0 {
		t.Fatalf("calls %v", l.calls)
	}
	l.immortal = true
	if err := runEndSession(t.Context(), step("10", sessionBegin), l.ops()); err == nil || !strings.Contains(err.Error(), "still has running programs") {
		t.Fatalf("%v", err)
	}
}

func TestSessionEndChecksTheArgumentsBeforeAnything(t *testing.T) {
	reg := NewRegistry()
	if err := RegisterSessionActions(reg, LoginHost{}); err != nil {
		t.Fatal(err)
	}
	start := SessionStart(sessionBegin)
	for _, args := range [][]string{nil, {"demo-admin", "66"}, {"demo-admin", "66", start, "x"}, {"-demo", "66", start}, {"demo-admin", "--all", start},
		{"demo-admin", "6 6", start}, {"demo-admin", "", start}, {"demo-admin", "66", ""}, {"demo-admin", "66", "yesterday"}, {"demo-admin", "66", "1960-01-01T00:00:00Z"}} {
		var arg *ArgumentError
		if _, err := reg.Describe(ActionSessionEnd, args, nil); !errors.As(err, &arg) {
			t.Errorf("%q: %v", args, err)
		}
	}
}
