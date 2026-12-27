package hostchange

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

func (w *fwWorld) containersField(t *testing.T) hostfirewall.ContainerFirewall {
	t.Helper()
	l, err := hostfirewall.ReadPortsList(w.path(hostfirewall.PortsFile))
	if err != nil || !l.Exists {
		t.Fatalf("ports file: %+v %v", l, err)
	}
	return l.Containers
}

func TestPortListFieldFollowsTheFirewallForContainers(t *testing.T) {
	w, r := newContainerFixture(t)
	if got := w.containersField(t); got != hostfirewall.ContainersOff {
		t.Fatalf("an opening without the block: %v", got)
	}
	setup, err := r.Apply(t.Context(), ActionFirewallContainers, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := w.containersField(t); got != hostfirewall.ContainersOn {
		t.Errorf("after firewall.containers: %v", got)
	}
	open, err := r.Apply(t.Context(), ActionFirewallOpen, []string{"9090", "tcp", "demo metrics"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := w.containersField(t); got != hostfirewall.ContainersOn {
		t.Errorf("an opening keeps it on while the block is there: %v", got)
	}
	if _, err := r.Undo(t.Context(), open.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if got := w.containersField(t); got != hostfirewall.ContainersOn {
		t.Errorf("the undo of an opening keeps it on: %v", got)
	}
	if _, err := r.Undo(t.Context(), setup.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if got := w.containersField(t); got != hostfirewall.ContainersOff {
		t.Errorf("after the undo of firewall.containers: %v", got)
	}
}

func TestPortListFieldIsOffUnderFirewalldWithoutTheTable(t *testing.T) {
	w, r := newFirewalldFixture(t)
	if _, err := r.Apply(t.Context(), ActionFirewallOpen, []string{"8080", "tcp", "demo"}, nil); err != nil {
		t.Fatal(err)
	}
	if got := w.containersField(t); got != hostfirewall.ContainersOff {
		t.Errorf("firewalld: %v", got)
	}
}

func TestPortListFieldFollowsTheTableUnderFirewalld(t *testing.T) {
	w, r := newTableFixture(t)
	setup, err := r.Apply(t.Context(), ActionFirewallContainers, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	check := func(want hostfirewall.ContainerFirewall, what string) {
		t.Helper()
		if got := w.containersField(t); got != want {
			t.Errorf("%s: %v", what, got)
		}
	}
	check(hostfirewall.ContainersOn, "after the setup of the table")
	open, err := r.Apply(t.Context(), ActionFirewallOpen, []string{"3000", "tcp", "demo api"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	check(hostfirewall.ContainersOn, "an opening with the table")
	if _, err := r.Undo(t.Context(), open.Entry.ID); err != nil {
		t.Fatal(err)
	}
	check(hostfirewall.ContainersOn, "the undo of an opening")
	closed, err := r.Apply(t.Context(), ActionFirewallClose, []string{"8080", "tcp"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	check(hostfirewall.ContainersOn, "a closing with the table")
	if _, err := r.Undo(t.Context(), closed.Entry.ID); err != nil {
		t.Fatal(err)
	}
	check(hostfirewall.ContainersOn, "the undo of a closing")
	if _, err := r.Undo(t.Context(), setup.Entry.ID); err != nil {
		t.Fatal(err)
	}
	check(hostfirewall.ContainersOff, "after the undo of the table")
}

func TestPortListFieldIsOffAfterTheTableIsTakenBackAtItsDeadline(t *testing.T) {
	w, r := newTableFixture(t)
	r.RevertAfter = 10 * time.Minute
	r.OrderRevert = func(context.Context, string, time.Time, bool) error { return nil }
	res, err := r.Apply(t.Context(), ActionFirewallContainers, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := w.containersField(t); got != hostfirewall.ContainersOn {
		t.Fatalf("after the setup: %v", got)
	}
	r.Now = func() time.Time { return res.Entry.RevertAt.Add(time.Second) }
	if _, err := r.RevertDue(t.Context(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if got := w.containersField(t); got != hostfirewall.ContainersOff {
		t.Errorf("after the deadline: %v", got)
	}
}

func TestFirewallChangeReadsAndUndoesFromAListOfFormat1(t *testing.T) {
	w, r := newFirewallFixture(t, "ufw")
	const old = `{"format": 1, "ports": [{"port": 2222, "protocol": "tcp", "reason": "demo ssh"}]}` + "\n"
	if err := os.WriteFile(w.path(hostfirewall.PortsFile), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := r.Apply(t.Context(), ActionFirewallOpen, []string{"8080", "tcp", "demo"}, nil)
	if err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("%v %+v", err, res.Entry)
	}
	if got := w.containersField(t); got != hostfirewall.ContainersOff {
		t.Errorf("the change writes format 2: %v", got)
	}
	u, err := r.Undo(t.Context(), res.Entry.ID)
	if err != nil || u.Entry.Result != ResultApplied || u.Entry.Check != CheckPassed {
		t.Fatalf("undo: %v %+v", err, u.Entry)
	}
	if l := w.list(t); len(l) != 1 || l[0].Port != 2222 {
		t.Errorf("list %+v", l)
	}
}
