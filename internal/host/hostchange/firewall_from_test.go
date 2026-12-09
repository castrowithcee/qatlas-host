package hostchange

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fromExec struct{ u *routeUfw }

func (e fromExec) Run(_ context.Context, c Command) ([]byte, error) { return nil, e.u.run(c) }

func newFromRunner(t *testing.T) (*routeUfw, *Runner) {
	t.Helper()
	dir := t.TempDir()
	u := newRouteUfw(t, dir)
	reg := NewRegistry()
	if err := RegisterFirewallFromActions(reg, u.host()); err != nil {
		t.Fatal(err)
	}
	j, err := OpenJournal(filepath.Join(dir, "state", "journal"), os.Getuid())
	if err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	return u, &Runner{Registry: reg, Journal: j, Exec: fromExec{u}, SudoUID: 1000,
		Now: func() time.Time { clock = clock.Add(time.Second); return clock }}
}

func TestFirewallOpenFromCommandCloseAndUndo(t *testing.T) {
	u, r := newFromRunner(t)
	res, err := r.Apply(t.Context(), ActionFirewallOpenFrom, []string{"192.0.2.0/24", "8080", "tcp", "demo service"}, nil)
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed || !res.Entry.Reversible {
		t.Fatalf("%v %+v", err, res.Entry)
	}
	if want := "ufw allow from 192.0.2.0/24 to any port 8080 proto tcp comment 'demo service'"; u.calls[0] != want {
		t.Errorf("command %q, want %q", u.calls[0], want)
	}
	if err := refusedApply(r, ActionFirewallOpenFrom, "192.0.2.0/24", "8080", "tcp", "again"); err == nil || !strings.Contains(err.Error(), "already open") {
		t.Errorf("a second opening: %v", err)
	}
	closed, err := r.Apply(t.Context(), ActionFirewallCloseFrom, []string{"192.0.2.0/24", "8080", "tcp"}, nil)
	if err != nil || closed.Entry.Result != ResultApplied {
		t.Fatalf("%v %+v", err, closed.Entry)
	}
	if strings.Contains(u.rules(), "8080") {
		t.Fatal("the rule stayed")
	}
	if _, err := r.Undo(t.Context(), closed.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if u.calls[len(u.calls)-1] != "ufw allow from 192.0.2.0/24 to any port 8080 proto tcp comment 'demo service'" {
		t.Errorf("undo of the close did not open with the reason: %q", u.calls)
	}
	if _, err := r.Undo(t.Context(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(u.rules(), "8080") {
		t.Error("undo of the opening left the rule")
	}
}

func refusedApply(r *Runner, action string, args ...string) error {
	res, err := r.Apply(context.Background(), action, args, nil)
	if err == nil && res.Entry.Result != ResultApplied {
		return &RefusedError{Msg: res.Entry.Error}
	}
	return err
}

func TestFirewallFromRefusals(t *testing.T) {
	_, r := newFromRunner(t)
	for name, c := range map[string]struct {
		action string
		args   []string
		want   string
	}{
		"everyone":         {ActionFirewallOpenFrom, []string{"0.0.0.0/0", "8080", "tcp", "demo"}, "not a network"},
		"host bits":        {ActionFirewallOpenFrom, []string{"192.0.2.5/24", "8080", "tcp", "demo"}, "not a network"},
		"no prefix":        {ActionFirewallOpenFrom, []string{"192.0.2.5", "8080", "tcp", "demo"}, "not a network"},
		"option":           {ActionFirewallOpenFrom, []string{"--force", "8080", "tcp", "demo"}, "not a network"},
		"ipv6":             {ActionFirewallOpenFrom, []string{"2001:db8::/32", "8080", "tcp", "demo"}, "not a network"},
		"port":             {ActionFirewallOpenFrom, []string{"192.0.2.0/24", "0", "tcp", "demo"}, "not a port"},
		"no reason":        {ActionFirewallOpenFrom, []string{"192.0.2.0/24", "8080", "tcp", " "}, "reason is required"},
		"dash reason":      {ActionFirewallOpenFrom, []string{"192.0.2.0/24", "8080", "tcp", "-x"}, "dash"},
		"arguments":        {ActionFirewallCloseFrom, []string{"192.0.2.0/24", "8080"}, "needs a network"},
		"nothing to close": {ActionFirewallCloseFrom, []string{"192.0.2.0/24", "8080", "tcp"}, "nothing to close"},
		"ssh port":         {ActionFirewallCloseFrom, []string{"0.0.0.0/0", "2222", "tcp"}, "not a network"},
	} {
		if err := refusedApply(r, c.action, c.args...); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
}

func TestFirewallCloseFromNeverClosesTheSSHPort(t *testing.T) {
	u, r := newFromRunner(t)
	u.write(t, u.rules()+"### tuple ### allow tcp 2222 0.0.0.0/0 any 192.0.2.0/24 in\n")
	err := refusedApply(r, ActionFirewallCloseFrom, "192.0.2.0/24", "2222", "tcp")
	if err == nil || !strings.Contains(err.Error(), "SSH") || len(u.calls) != 0 {
		t.Fatalf("%v %q", err, u.calls)
	}
}

func TestFirewallFromLeavesTheListOfOpenPortsAlone(t *testing.T) {
	u, r := newFromRunner(t)
	if err := os.MkdirAll(filepath.Join(u.root, "etc/qhost-deploy"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := refusedApply(r, ActionFirewallOpenFrom, "192.0.2.0/24", "8080", "tcp", "demo"); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(filepath.Join(u.root, "etc/qhost-deploy"))
	if len(entries) != 0 {
		t.Errorf("a file was written: %v", entries)
	}
}
