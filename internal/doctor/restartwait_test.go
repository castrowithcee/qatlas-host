package doctor

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/localipc"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
)

var errRunning = errors.New("a run is in progress")

func TestRepairsWaitForTheRunBeforeTheyRestartTheDeployService(t *testing.T) {
	f := newFixture(t)
	f.setUpDeploy()
	f.stored("sources.json", `{"version":99}`)
	a, c := f.asideEnv()
	var order []string
	f.env.WaitNoRun = func(_ context.Context, ep localipc.ServiceEndpoint) error {
		if ep != control.DeployEndpoint() {
			t.Errorf("waited on %v", ep)
		}
		order = append(order, "wait")
		return nil
	}
	_, rep := f.repair("deploy-stored.var-lib-qhost-deploy-sources-json")
	if err := rep.Run(context.Background()); err != nil || len(order) != 1 || len(a.moves) != 1 || len(*c) != 1 {
		t.Fatalf("err %v, waits %v, moves %v, commands %v", err, order, a.moves, *c)
	}
}

func TestRepairChangesNothingWhileARunIsInProgress(t *testing.T) {
	f := newFixture(t)
	f.setUpDeploy()
	f.stored("sources.json", `{"version":99}`)
	a, c := f.asideEnv()
	f.env.WaitNoRun = func(context.Context, localipc.ServiceEndpoint) error { return errRunning }
	_, rep := f.repair("deploy-stored.var-lib-qhost-deploy-sources-json")
	if err := rep.Run(context.Background()); !errors.Is(err, errRunning) || len(a.moves) != 0 || len(*c) != 0 {
		t.Fatalf("err %v, moves %v, commands %v", err, a.moves, *c)
	}
}

func TestRestartHelperWaitsForTheDeployServicesAndOnlyThose(t *testing.T) {
	var c calls
	alice, _ := deploysetup.NewInstance("alice")
	waits := 0
	e := Env{Run: c.run, WaitNoRun: func(context.Context, localipc.ServiceEndpoint) error { waits++; return errRunning }}
	for _, unit := range []string{deploysetup.Service, alice.Unit()} {
		if err := e.restart(context.Background(), unit); !errors.Is(err, errRunning) {
			t.Fatalf("%s: %v", unit, err)
		}
	}
	if waits != 2 || len(c) != 0 {
		t.Fatalf("waits %d, commands %v", waits, c)
	}
	for _, unit := range []string{"qhost", hookService} {
		if err := e.restart(context.Background(), unit); err != nil {
			t.Fatalf("%s: %v", unit, err)
		}
	}
	if waits != 2 || !strings.HasSuffix(strings.Join(c, "|"), "systemctl restart "+hookService) {
		t.Fatalf("waits %d, commands %v", waits, c)
	}
}
