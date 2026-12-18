package hostchange

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestSSHPortOnRHELGivesThePortTheTypeOfSSHAndTakesItBackAtTheDeadline(t *testing.T) {
	f := newPortFixture(t, false)
	f.onRHEL(t, true)
	p, err := f.runner.Registry.Preview(ActionSSHPort, []string{"23456"})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(displays(p.Commands), "\n"); !strings.Contains(got, "semanage port --add --type ssh_port_t --proto tcp 23456") ||
		!strings.HasSuffix(got, "systemctl reload sshd") || strings.Contains(got, "ssh.socket") || strings.Contains(p.Sentence, "ssh.socket") ||
		!strings.Contains(p.Sentence, "SELinux stays on") {
		t.Errorf("preview %s\n%s", p.Sentence, got)
	}
	res := f.apply(t, ActionSSHPort, "23456")
	wantCalls(t, f.calls, "semanage port --add --type ssh_port_t --proto tcp 23456", "file-write "+SSHPortDropIn, "sshd -t", "systemctl reload sshd")

	*f.clock = res.Entry.RevertAt.Add(time.Second)
	f.calls = nil
	if back, err := f.runner.RevertDue(t.Context(), res.Entry.ID); err != nil || back.Entry.Result != ResultApplied {
		t.Fatalf("%+v %v", back.Entry, err)
	}
	wantCalls(t, f.calls, "file-restore "+SSHPortDropIn, "systemctl reload sshd", "semanage port --delete --proto tcp 23456")
	if len(f.labels) != 0 {
		t.Errorf("labels left: %v", f.labels)
	}
}

func TestSSHPortInstallsSemanageAndLeavesALabelThatWasThere(t *testing.T) {
	f := newPortFixture(t, false)
	f.onRHEL(t, false)
	f.apply(t, ActionSSHPort, "23456")
	if len(f.calls) != 5 || f.calls[0] != "dnf -y install policycoreutils-python-utils" || !strings.HasPrefix(f.calls[1], "semanage port --add") {
		t.Fatalf("commands %q", f.calls)
	}

	f = newPortFixture(t, false)
	f.onRHEL(t, true)
	f.labels = []string{"23456"}
	res := f.apply(t, ActionSSHPort, "23456")
	if _, err := f.runner.Undo(t.Context(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(f.calls, func(c string) bool { return strings.HasPrefix(c, "semanage") }) || len(f.labels) != 1 {
		t.Errorf("a label of the administrator was touched: %q", f.calls)
	}
}

func TestSSHPortThatFailsTakesBackOnlyTheLabelItMade(t *testing.T) {
	for call, want := range map[string]int{"semanage port --add": 0, "sshd -t": 1} {
		f := newPortFixture(t, false)
		f.onRHEL(t, true)
		f.failCall = call
		res, err := f.runner.Apply(t.Context(), ActionSSHPort, []string{"23456"}, nil)
		if err != nil || res.Entry.Result != ResultRestored {
			t.Fatalf("%s: %+v %v", call, res.Entry, err)
		}
		deleted := 0
		for _, c := range f.calls {
			if strings.HasPrefix(c, "semanage port --delete") {
				deleted++
			}
		}
		if deleted != want {
			t.Errorf("%s: %d labels removed, want %d: %q", call, deleted, want, f.calls)
		}
	}
}
