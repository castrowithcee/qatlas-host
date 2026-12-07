package hostchange

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
)

// systemd is an invented systemd: units map to their ActiveState and UnitFileState, and the executor applies
// the systemctl verbs to them and records every call.
type systemd struct {
	units map[string][2]string
	calls []string
	// stuck makes start leave the unit failed.
	stuck bool
}

func (s *systemd) show(_ context.Context, argv []string) ([]byte, []byte, error) {
	u, ok := s.units[argv[len(argv)-1]]
	if !ok {
		return []byte("LoadState=not-found\nActiveState=inactive\n"), nil, nil
	}
	return []byte("LoadState=loaded\nType=simple\nActiveState=" + u[0] + "\nSubState=x\nUnitFileState=" + u[1] + "\n"), nil, nil
}

func (s *systemd) Run(_ context.Context, c Command) ([]byte, error) {
	s.calls = append(s.calls, c.Display())
	name := c.Argv[len(c.Argv)-1]
	u := s.units[name]
	switch c.Argv[1] {
	case "start", "restart":
		u[0] = "active"
		if s.stuck {
			u[0] = "failed"
		}
	case "stop":
		u[0] = "inactive"
	case "enable":
		u[1] = "enabled"
	case "disable":
		u[1] = "disabled"
	}
	s.units[name] = u
	return nil, nil
}

type serviceFixture struct {
	sd      *systemd
	runner  *Runner
	audited []AuditEntry
}

func newServiceFixture(t *testing.T) *serviceFixture {
	t.Helper()
	f := &serviceFixture{sd: &systemd{units: map[string][2]string{
		"demo-web.service":   {"active", "enabled"},
		"demo-idle.service":  {"inactive", "disabled"},
		"demo-fixed.service": {"inactive", "static"},
		"demo-lock.service":  {"inactive", "masked"},
	}}}
	reg := NewRegistry()
	if err := RegisterServiceActions(reg, hostservices.Reader{Exec: f.sd.show}); err != nil {
		t.Fatal(err)
	}
	j, err := OpenJournal(filepath.Join(t.TempDir(), "host", "journal"), os.Getuid())
	if err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	f.runner = &Runner{Registry: reg, Journal: j, Exec: f.sd, SudoUID: 1000,
		Now:    func() time.Time { clock = clock.Add(time.Second); return clock },
		Record: func(a AuditEntry) error { f.audited = append(f.audited, a); return nil }}
	return f
}

func TestServiceActionsRunTheShownCommandAndUndo(t *testing.T) {
	for _, c := range []struct {
		action, unit, command string
		after, back           [2]string
	}{
		{ActionServiceStop, "demo-web.service", "systemctl stop -- demo-web.service", [2]string{"inactive", "enabled"}, [2]string{"active", "enabled"}},
		{ActionServiceStart, "demo-idle.service", "systemctl start -- demo-idle.service", [2]string{"active", "disabled"}, [2]string{"inactive", "disabled"}},
		{ActionServiceDisable, "demo-web.service", "systemctl disable -- demo-web.service", [2]string{"active", "disabled"}, [2]string{"active", "enabled"}},
		{ActionServiceEnable, "demo-idle.service", "systemctl enable -- demo-idle.service", [2]string{"inactive", "enabled"}, [2]string{"inactive", "disabled"}},
	} {
		f := newServiceFixture(t)
		res, err := f.runner.Apply(context.Background(), c.action, []string{c.unit}, nil)
		if err != nil || res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed || !res.Entry.Reversible {
			t.Fatalf("%s: %+v %v", c.action, res.Entry, err)
		}
		sameList(t, c.action+" executed", f.sd.calls, []string{c.command})
		sameList(t, c.action+" journaled", res.Entry.Commands, []string{c.command})
		if f.sd.units[c.unit] != c.after || !strings.Contains(string(res.Entry.Previous), `"active_state":"`+c.back[0]+`"`) ||
			!strings.Contains(string(res.Entry.Previous), `"unit_file_state":"`+c.back[1]+`"`) {
			t.Fatalf("%s: state %v previous %s", c.action, f.sd.units[c.unit], res.Entry.Previous)
		}
		if undo, err := f.runner.Undo(context.Background(), res.Entry.ID); err != nil || undo.Entry.Result != ResultApplied || f.sd.units[c.unit] != c.back {
			t.Fatalf("%s undo: %+v %v state %v", c.action, undo.Entry, err, f.sd.units[c.unit])
		}
		if len(f.audited) != 2 {
			t.Errorf("%s audited %d", c.action, len(f.audited))
		}
	}
}

func TestServiceRestartIsNotReversible(t *testing.T) {
	f := newServiceFixture(t)
	res, err := f.runner.Apply(context.Background(), ActionServiceRestart, []string{"demo-web.service"}, nil)
	if err != nil || res.Entry.Reversible || res.Entry.NotReversible != notReversibleRestart {
		t.Fatalf("%+v %v", res.Entry, err)
	}
	sameList(t, "executed", f.sd.calls, []string{"systemctl restart -- demo-web.service"})
	if _, err := f.runner.Undo(context.Background(), res.Entry.ID); err == nil {
		t.Error("a restart was undone")
	}
}

func TestServiceFailedStartIsTakenBack(t *testing.T) {
	f := newServiceFixture(t)
	f.sd.stuck = true
	res, err := f.runner.Apply(context.Background(), ActionServiceStart, []string{"demo-idle.service"}, nil)
	if err != nil || res.Entry.Check != CheckFailed || res.Entry.Result != ResultRestored {
		t.Fatalf("%+v %v", res.Entry, err)
	}
	if f.sd.units["demo-idle.service"][0] != "inactive" {
		t.Errorf("the service was not stopped again: %v", f.sd.units)
	}
}

func TestServiceActionsRefuseWhatChangesNothingOrCannotWork(t *testing.T) {
	f := newServiceFixture(t)
	for _, c := range []struct {
		action, unit, reason string
	}{
		{ActionServiceStart, "demo-web.service", "running already"},
		{ActionServiceStop, "demo-idle.service", "stopped already"},
		{ActionServiceEnable, "demo-web.service", "enabled already"},
		{ActionServiceDisable, "demo-idle.service", "disabled already"},
		{ActionServiceEnable, "demo-fixed.service", `unit file state is "static"`},
		{ActionServiceStart, "demo-lock.service", "masked"},
		{ActionServiceStop, "demo-missing.service", "no such service"},
	} {
		if _, err := f.runner.Apply(context.Background(), c.action, []string{c.unit}, nil); err == nil || !strings.Contains(err.Error(), c.reason) {
			t.Errorf("%s %s: %v, want %q", c.action, c.unit, err, c.reason)
		}
	}
	if len(f.sd.calls) != 0 || len(f.audited) != 0 {
		t.Errorf("something ran: %q", f.sd.calls)
	}
}

// at keeps template instances out of the source as literals.
const at = "@"

func TestServiceActionsRefuseTheServicesOfQhostAndBadNames(t *testing.T) {
	f := newServiceFixture(t)
	for _, id := range []string{ActionServiceStart, ActionServiceStop, ActionServiceRestart, ActionServiceEnable, ActionServiceDisable} {
		for _, unit := range []string{"qhost.service", "qhost-deploy.service", "qhost-deploy" + at + "demo.service", "qhost-hook.service"} {
			_, err := f.runner.Apply(context.Background(), id, []string{unit}, nil)
			var ref *RefusedError
			if !errors.As(err, &ref) || !strings.Contains(ref.Msg, "managed by qhost itself") {
				t.Errorf("%s %s: %v", id, unit, err)
			}
		}
		for _, args := range [][]string{nil, {"--now"}, {"demo-web"}, {"demo-web.service", "extra"}, {"ssh.socket"}, {"a;b.service"}} {
			if _, err := f.runner.Apply(context.Background(), id, args, nil); err == nil {
				t.Errorf("%s %q was accepted", id, args)
			}
		}
	}
	if len(f.sd.calls) != 0 {
		t.Errorf("something ran: %q", f.sd.calls)
	}
}
