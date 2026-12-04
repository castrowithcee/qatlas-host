package hostchange

import (
	"context"
	"errors"
	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// endProcesses runs the step of user.end-processes on the fake process table: signals are recorded, never sent.
func (w *userWorld) endProcesses(c Command) error {
	u := w.user(c.Argv[1])
	ops := endOps{
		proc:      w.host.Proc,
		terminate: func(string) error { return errors.New("not logged in") },
		signal: func(pid int, sig syscall.Signal) error {
			w.signals = append(w.signals, sig.String()+" "+strconv.Itoa(pid))
			if w.immortal[pid] || w.termProof[pid] && sig == syscall.SIGTERM {
				return nil
			}
			return os.RemoveAll(filepath.Join(w.host.Proc, strconv.Itoa(pid)))
		},
		termWait: 20 * time.Millisecond, killWait: 20 * time.Millisecond, pollWait: time.Millisecond,
	}
	err := runEndProcesses(c, func(string) (hostadmin.Account, error) { return hostadmin.Account{UID: u.uid}, nil }, func(int) endOps { return ops })
	if left, _ := listProcesses(w.host.Proc, u.uid); len(left) == 0 {
		delete(w.running, u.uid)
	}
	return err
}

// builtin runs a builtin step: the end of processes on the fake process table, any other as it is.
func (w *userWorld) builtin(c Command) error {
	if c.Argv[0] == stepEndProcesses {
		return w.endProcesses(c)
	}
	return runBuiltin(c, w.lookup)
}

func TestEndProcessesThenDelete(t *testing.T) {
	f := newUserFixture(t, 1000)
	f.process(4711, 1001, 1001)
	f.process(4712, 0, 1001)
	res := f.apply(t, ActionUserEndProcesses, "", "demo-user")
	if res.Entry.Reversible || !strings.Contains(string(res.Entry.Previous), `"pid":4711`) || strings.Contains(string(res.Entry.Previous), "cmdline") {
		t.Errorf("entry %+v", res.Entry)
	}
	if got := strings.Join(f.signals, ","); got != "terminated 4711,terminated 4712" {
		t.Errorf("signals %q", got)
	}
	f.apply(t, ActionUserDelete, "", "demo-user")
	if f.user("demo-user") != nil {
		t.Error("not deleted")
	}
}

func TestEndProcessesSigkillOnlyWithOption(t *testing.T) {
	for _, tc := range []struct {
		name    string
		args    []string
		killed  bool
		failure string
	}{
		{"without the option", []string{"demo-user"}, false, "still run"},
		{"with the option", []string{"demo-user", OptionKill}, true, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newUserFixture(t, 1000)
			f.process(4711, 1001, 1001)
			f.termProof = map[int]bool{4711: true}
			res, err := f.runner.Apply(context.Background(), ActionUserEndProcesses, tc.args, nil)
			if err != nil {
				t.Fatal(err)
			}
			if failed := res.Entry.Result == ResultFailed; failed != (tc.failure != "") || !strings.Contains(res.Entry.Error, tc.failure) {
				t.Fatalf("entry %+v", res.Entry)
			}
			if got := strings.Contains(strings.Join(f.signals, ","), "killed 4711"); got != tc.killed {
				t.Errorf("signals %q", f.signals)
			}
		})
	}
}

func TestEndProcessesThatDoNotEndFailAndNothingIsDeleted(t *testing.T) {
	f := newUserFixture(t, 1000)
	f.process(4711, 1001, 1001)
	f.immortal = map[int]bool{4711: true}
	res, err := f.runner.Apply(context.Background(), ActionUserEndProcesses, []string{"demo-user", OptionKill}, nil)
	if err != nil || res.Entry.Result != ResultFailed || !strings.Contains(res.Entry.Error, "still run") {
		t.Fatalf("result %+v err %v", res, err)
	}
	if _, err := f.runner.Apply(context.Background(), ActionUserDelete, []string{"demo-user"}, nil); err == nil || !strings.Contains(err.Error(), "running processes") {
		t.Fatalf("delete: err %v", err)
	}
	if f.user("demo-user") == nil {
		t.Error("deleted")
	}
}

func TestEndProcessesRefusals(t *testing.T) {
	for _, tc := range []struct {
		name   string
		actor  int
		user   string
		setup  func(*userFixture)
		reason string
	}{
		{"own account", 1001, "demo-user", nil, "your own processes"},
		{"service account", 1000, "svc-demo", func(f *userFixture) { f.process(50, 998, 998) }, "system or service account"},
		{"root", 1000, "root", func(f *userFixture) { f.process(1, 0, 0) }, "system or service account"},
		{"last administrator", 1000, "demo-other", func(f *userFixture) {
			f.group("qhost").members = []string{"demo-other"}
			f.process(60, 1002, 1002)
		}, "last administrator"},
		{"linger", 1000, "demo-user", func(f *userFixture) {
			f.process(4711, 1001, 1001)
			f.mkfile(t, "var/lib/systemd/linger/demo-user")
		}, "linger"},
		{"deploy state", 1000, "demo-user", func(f *userFixture) {
			f.process(4711, 1001, 1001)
			f.mkfile(t, "var/lib/qhost-deploy-demo-user/state")
		}, "deploy instance"},
		{"deploy channel", 1000, "demo-user", func(f *userFixture) {
			f.process(4711, 1001, 1001)
			f.mkfile(t, "run/qhost-deploy-demo-user/control")
		}, "deploy instance"},
		{"rootless engine", 1000, "demo-user", func(f *userFixture) { f.processNamed(70, 1001, "dockerd") }, "container engine"},
		{"no processes", 1000, "demo-user", nil, "no running processes"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newUserFixture(t, tc.actor)
			if tc.setup != nil {
				tc.setup(f)
				f.flush()
			}
			f.refuses(t, ActionUserEndProcesses, []string{tc.user, OptionKill}, tc.reason)
			if len(f.signals) != 0 || f.journalText(t) != "" {
				t.Errorf("something ran: %q", f.signals)
			}
		})
	}
}

func TestEndProcessesPlanIsFinalAndChecksArguments(t *testing.T) {
	f := newUserFixture(t, 1000)
	d, _ := f.runner.Registry.Lookup(ActionUserEndProcesses)
	if d.Inverse != nil {
		t.Error("an inverse is registered")
	}
	for _, args := range [][]string{nil, {"a", "b"}, {"Bad Name"}, {OptionKill}} {
		if _, err := f.runner.Registry.Describe(ActionUserEndProcesses, args, nil); err == nil {
			t.Errorf("%v accepted", args)
		}
	}
	plan, err := f.runner.Registry.Describe(ActionUserEndProcesses, []string{"demo-user", OptionKill}, nil)
	if err != nil || plan.NotReversible == "" || !strings.Contains(plan.Sentence, "SIGKILL") {
		t.Errorf("plan %+v err %v", plan, err)
	}
	if _, err := f.runner.Registry.Describe(ActionUserEndProcesses, []string{"demo-user", OptionPermanent}, nil); err == nil {
		t.Error("permanent accepted")
	}
}

func TestUserProcessesListsPIDAndCommand(t *testing.T) {
	f := newUserFixture(t, 1000)
	f.process(4711, 1001, 1001)
	if err := os.WriteFile(filepath.Join(f.host.Proc, "4711", "cmdline"), []byte("/usr/bin/demo\x00--flag\x00"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.process(4712, 1002, 1002)
	got, err := UserProcesses(f.host, "demo-user")
	if err != nil || len(got) != 1 || got[0].PID != 4711 || got[0].Command != "/usr/bin/demo --flag" {
		t.Errorf("got %+v err %v", got, err)
	}
}

func TestEndProcessesStepRefusesRootAndBadArguments(t *testing.T) {
	look := func(uid int) accountLookup {
		return func(string) (hostadmin.Account, error) { return hostadmin.Account{UID: uid}, nil }
	}
	called := false
	ops := func(int) endOps { called = true; return endOps{} }
	for _, c := range []struct {
		argv []string
		uid  int
	}{{[]string{stepEndProcesses, "root"}, 0}, {[]string{stepEndProcesses, "svc"}, 998}, {[]string{stepEndProcesses}, 1001}, {[]string{stepEndProcesses, "a", "force"}, 1001}} {
		if err := runEndProcesses(Command{Argv: c.argv, Builtin: true}, look(c.uid), ops); err == nil || called {
			t.Errorf("%v: err %v called %v", c.argv, err, called)
		}
	}
}

func (w *userWorld) mkfile(t *testing.T, rel string) {
	t.Helper()
	p := filepath.Join(w.host.Root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, nil, 0o644); err != nil {
		t.Fatal(err)
	}
}

func (w *userWorld) processNamed(pid, uid int, name string) {
	w.t.Helper()
	w.process(pid, uid, uid)
	p := filepath.Join(w.host.Proc, strconv.Itoa(pid), "status")
	data, _ := os.ReadFile(p)
	if err := os.WriteFile(p, []byte(strings.Replace(string(data), "Name:\tdemo", "Name:\t"+name, 1)), 0o644); err != nil {
		w.t.Fatal(err)
	}
}
