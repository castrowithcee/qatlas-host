package deploysetup

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/localipc"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// noWait is a deploy service without a run in progress.
func noWait(context.Context, localipc.ServiceEndpoint) error { return nil }

var errRunning = errors.New("a run is in progress")

func TestUnitEndpointNamesTheDeployServicesOnly(t *testing.T) {
	alice, err := NewInstance("alice")
	if err != nil {
		t.Fatal(err)
	}
	for unit, want := range map[string]localipc.ServiceEndpoint{
		Service: control.DeployEndpoint(), Service + ".service": control.DeployEndpoint(), alice.Unit(): alice.Endpoint(),
	} {
		if got, ok := UnitEndpoint(unit); !ok || got != want {
			t.Errorf("%s: %v, %v", unit, got, ok)
		}
	}
	for _, unit := range []string{"qhost", "qhost-hook", Service + "@.service", Service + "@bad/user.service"} {
		if _, ok := UnitEndpoint(unit); ok {
			t.Errorf("%s has a deploy channel", unit)
		}
	}
}

func TestRefreshWaitsForTheRunBeforeEachRestartAndSkipsTheBusyInstance(t *testing.T) {
	h, ran := refreshRoot(t, "", "alice", "bob")
	alice, _ := NewInstance("alice")
	var waited []string
	h.WaitNoRun = func(_ context.Context, ep localipc.ServiceEndpoint) error {
		waited = append(waited, ep.ServiceUser)
		if ep == alice.Endpoint() {
			return errRunning
		}
		return nil
	}
	res, err := h.RefreshInstances(context.Background())
	if !errors.Is(err, errRunning) || !strings.Contains(err.Error(), alice.Unit()+" was not restarted") {
		t.Fatalf("err %v", err)
	}
	if !slices.Equal(waited, []string{"alice", "bob"}) || !slices.Equal(res.Restarted, []string{unitOf(t, "bob")}) {
		t.Fatalf("waited %v, restarted %v", waited, res.Restarted)
	}
	if slices.Contains(*ran, "systemctl restart "+alice.Unit()) {
		t.Fatalf("the busy instance restarted: %v", *ran)
	}
}

func TestTryRestartStepWaitsFirstAndLeavesTheServiceAloneAfterTheLimit(t *testing.T) {
	h, ran := refreshRoot(t, "")
	var order []string
	h.WaitNoRun = func(context.Context, localipc.ServiceEndpoint) error { order = append(order, "wait"); return nil }
	h.Run = func(_ context.Context, name string, args ...string) error {
		order = append(order, name+" "+strings.Join(args, " "))
		return nil
	}
	if err := h.tryRestart(Service).do(context.Background()); err != nil || !slices.Equal(order, []string{"wait", "systemctl try-restart " + Service}) {
		t.Fatalf("err %v, order %v", err, order)
	}
	order = nil
	h.WaitNoRun = func(context.Context, localipc.ServiceEndpoint) error { return errRunning }
	if err := h.tryRestart(Service).do(context.Background()); !errors.Is(err, errRunning) || len(order) != 0 || len(*ran) != 0 {
		t.Fatalf("err %v, order %v", err, order)
	}
}

func TestRemoveOldAccountDoesNotRestartWhileARunIsInProgress(t *testing.T) {
	f, _ := oldHost(t)
	if _, err := moveToRoot(f); err != nil {
		t.Fatal(err)
	}
	f.calls = nil
	f.host.WaitNoRun = func(context.Context, localipc.ServiceEndpoint) error { return errRunning }
	if _, err := removeOldAccount(f); !errors.Is(err, errRunning) {
		t.Fatalf("err %v", err)
	}
	for _, c := range f.calls {
		if strings.Contains(c, "try-restart") || strings.HasPrefix(c, "userdel") {
			t.Fatalf("a busy service was touched: %v", f.calls)
		}
	}
}
