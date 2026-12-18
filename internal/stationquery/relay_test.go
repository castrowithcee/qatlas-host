package stationquery

import (
	"context"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairclient/pairclienttest"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
)

func towerRelay() *pairings.Relay {
	return &pairings.Relay{Service: "ssh", Person: "Ada", Machine: "tower"}
}

func TestAHostWithoutAnAddressIsNamedAfterItsMachineAndPerson(t *testing.T) {
	if got := Name(pairings.Pairing{Relay: towerRelay()}); got != "tower (Ada)" {
		t.Errorf("name = %q", got)
	}
	if got := Name(pairings.Pairing{Address: "198.51.100.7", Port: 22, Relay: towerRelay()}); got != "198.51.100.7" {
		t.Errorf("name with an address = %q", got)
	}
}

func TestAQueryNamesTheWayItTook(t *testing.T) {
	f := newFixture(t, byQuestion(statusOK, usageOK))
	pairclienttest.StartRelay(t, f.host.HostPort())
	if r := f.query(); r.State != StateReachable || r.Route != control.RouteDirect {
		t.Fatalf("direct = %+v", r)
	}
	f.pairing.Address, f.pairing.Port, f.pairing.Relay = "", 0, towerRelay()
	if r := f.query(); r.State != StateReachable || r.Route != control.RouteRelay || r.Version.Value != "1.2.3" || !r.Usage.Available {
		t.Fatalf("over qrelay = %+v", r)
	}
	f.pairing.HostKeyFingerprint = "SHA256:other"
	wantUnreachable(t, f.query(), ReasonHostKey)
}

func TestTheReasonOfAWayOverQrelayCarriesItsCleanedText(t *testing.T) {
	f := newFixture(t, byQuestion(statusOK, usageOK))
	relay := pairclienttest.StartRelay(t, f.host.HostPort())
	f.pairing.Port, f.pairing.Relay = 1, towerRelay()
	for code, want := range map[string]Reason{"unreachable": ReasonRelayUnreachable, "permission": ReasonRelayDenied, "not-found": ReasonRelayNotFound} {
		relay.Fail(t, code, "no \x1b[31mclient runs on this machine", "See: qrelay status")
		r := f.query()
		wantUnreachable(t, r, want)
		if r.Detail != "no [31mclient runs on this machine. See: qrelay status" || r.Route != "" {
			t.Fatalf("%s: %+v", code, r)
		}
		keys := pairings.Keys{Current: f.signer}
		_, err := Proposals(context.Background(), f.pairing, keys)
		if e := wantReason(t, err, want); e.Message != r.Detail {
			t.Fatalf("%s: proposal error %+v", code, e)
		}
		if s := Swap(context.Background(), f.pairing, keys, nil); s.Reason != want || s.Detail != r.Detail {
			t.Fatalf("%s: swap %+v", code, s)
		}
	}
	t.Setenv("PATH", t.TempDir())
	wantUnreachable(t, f.query(), ReasonRelayMissing)
	if len(f.host.Lines) != 0 {
		t.Fatal("something was sent")
	}
}

// broken is a pairing with both ways to a host that takes a request and then loses the connection. overRelay makes the
// direct way fail, so that the request goes over qrelay.
func broken(t *testing.T, role string, accepted pairings.Keys, overRelay bool) (*pairclienttest.Host, *pairclienttest.Relay, pairings.Pairing) {
	t.Helper()
	var relay *pairclienttest.Relay
	host := pairclienttest.Start(t, pairclienttest.Options{Role: role, Invite: accepted.Current.PublicKey(), Answer: func(string) []byte {
		if overRelay {
			relay.Cut()
		}
		return []byte{} // ends the session without an answer
	}})
	relay = pairclienttest.StartRelay(t, host.HostPort())
	p := pairings.Pairing{Address: host.Address, Port: host.Port, Relay: towerRelay(), HostKeyType: host.KeyType, HostKeyFingerprint: host.Fingerprint,
		ID: "office", Role: role, KeyFingerprint: pairings.Fingerprint(accepted.Current)}
	if overRelay {
		p.Port = 1
	}
	return host, relay, p
}

func TestAChangeThatWasSentIsNeverRepeatedOnTheOtherWay(t *testing.T) {
	for _, overRelay := range []bool{false, true} {
		calls := 0
		if overRelay {
			calls = 1
		}
		keys := newKeys(t)
		host, relay, p := broken(t, control.StationRolePropose, keys, overRelay)
		_, err := Propose(context.Background(), p, keys, restart)
		wantReason(t, err, ReasonUnclear)
		if n := len(relay.Calls(t)); lines(host) != 1 || n != calls {
			t.Errorf("over qrelay %v: proposal sent %d times, qrelay started %d times", overRelay, lines(host), n)
		}

		next := newKeys(t)
		next.Older = append(next.Older, keys.Current)
		host, relay, p = broken(t, control.StationRoleRead, keys, overRelay)
		saved := 0
		res := Swap(context.Background(), p, next, func(string) error { saved++; return nil })
		if res.Reason != ReasonUnclear || res.Trying != pairings.Fingerprint(next.Current) || saved != 1 {
			t.Errorf("over qrelay %v: swap = %+v, saved %d times", overRelay, res, saved)
		}
		if n := len(relay.Calls(t)); lines(host) != 1 || !strings.Contains(<-host.Lines, "station.rekey") || n != calls {
			t.Errorf("over qrelay %v: the key was sent more than once, or qrelay started %d times", overRelay, n)
		}
	}
}
