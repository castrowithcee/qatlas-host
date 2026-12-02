package tui

import (
	"testing"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestNotReadyStackIsNotGreenAndIsDeployedAgainWhenReady(t *testing.T) {
	down := control.StackStatus{LastRun: "succeeded", Deployed: commitA, NotReady: &control.HoldInfo{}}
	if got := stateOf(down); got != stateNotReady || stateTones[got] == kittui.StyleOK {
		t.Fatalf("state %d tone %v", got, stateTones[got])
	}
	// A stack that a not-ready run left behind is deployed again once its readiness is back.
	up := control.StackStatus{LastRun: "not-ready", Deployed: commitA}
	if got := stateOf(up); got != stateDeployed {
		t.Fatalf("state %d, want deployed", got)
	}
}
