package hostwatch

import (
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/stationquery"
)

func TestAHostWithoutResultIsNotCheckedYet(t *testing.T) {
	e := hostEntry(pairings.Pairing{Address: "198.51.100.7", Port: 22, ID: "office"}, stationquery.Result{}, false)
	if e.State != control.HostNotChecked || e.CheckedAt != nil || e.Name != "198.51.100.7" || e.Version.Available {
		t.Fatalf("entry = %+v", e)
	}
}

func TestARoundThatRunsIsJoinedNotStartedAgain(t *testing.T) {
	w := &Watch{}
	running := make(chan struct{})
	w.running = running
	if w.join() != (<-chan struct{})(running) {
		t.Fatal("a second round was started")
	}
}

func TestAClientWaitsLongerThanOneQuestionToAHost(t *testing.T) {
	if control.CoupledTimeout <= stationquery.Limit {
		t.Fatalf("a client waits %s, a question takes up to %s", control.CoupledTimeout, stationquery.Limit)
	}
}

func TestAHostEntryCarriesTheDisplayNameOfTheResult(t *testing.T) {
	p := pairings.Pairing{Address: "198.51.100.7", Port: 22, ID: "office"}
	e := hostEntry(p, stationquery.Result{State: stationquery.StateReachable, DisplayName: "Shop production"}, true)
	if e.DisplayName != "Shop production" || e.Name != "198.51.100.7" {
		t.Fatalf("entry = %+v", e)
	}
}

func TestAHostWithoutAnAddressHasItsOwnKeyAndShowsItsWays(t *testing.T) {
	relay := &pairings.Relay{Service: "ssh", Person: "Ada", Machine: "tower"}
	one, two := pairings.Pairing{Relay: relay, HostKeyFingerprint: "SHA256:one"}, pairings.Pairing{Relay: relay, HostKeyFingerprint: "SHA256:two"}
	if Key(one) == Key(two) {
		t.Fatal("two hosts share one key")
	}
	e := hostEntry(one, stationquery.Result{State: stationquery.StateReachable, Route: control.RouteRelay}, true)
	if e.Name != "tower (Ada)" || e.Address != "" || e.Relay == nil || e.Relay.Machine != "tower" || e.Route != control.RouteRelay {
		t.Fatalf("entry = %+v", e)
	}
}
