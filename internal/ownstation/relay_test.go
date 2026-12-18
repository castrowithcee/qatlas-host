package ownstation

import (
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairclient/pairclienttest"
	"github.com/castrowithcee/qatlas-host/internal/station"
)

// redeemOverRelay couples s to a host over qrelay only.
func redeemOverRelay(t *testing.T, s *Station) (*pairclienttest.Relay, control.HostEntry) {
	t.Helper()
	h := pairclienttest.StartInvited(t, "office", backupKey)
	relay := pairclienttest.StartRelay(t, h.HostPort())
	tok, err := station.ReadToken(h.Token)
	ok(t, err)
	res, err := core(t, s).Redeem(t.Context(), tok, control.RedeemArgs{Relay: &control.Relay{Service: "ssh", Person: "Ada", Machine: "tower"}, RelayOnly: true})
	if err != nil || res.Name != "tower (Ada)" || !res.KeepsBackupKeys {
		t.Fatalf("redeem = %+v, %v", res, err)
	}
	e := hosts(t, s, true)[0]
	if e.State != control.HostReachable || e.Route != control.RouteRelay || e.Name != res.Name || !e.BackupKeys.Available {
		t.Fatalf("host = %+v", e)
	}
	return relay, e
}

func TestAHostWithoutADirectWayIsCoupledAskedProposedToAndRekeyed(t *testing.T) {
	s, _, _ := created(t)
	_, e := redeemOverRelay(t, s)
	p, err := core(t, s).Propose(control.ControlProposeArgs{Host: e.Name, Updates: true}, func(string) {})
	if err != nil || p.State != control.ProposalOpen {
		t.Fatalf("propose = %+v, %v", p, err)
	}
	if res, err := core(t, s).Rekey(); err != nil || len(res.Hosts) != 1 || !res.Hosts[0].Swapped {
		t.Fatalf("rekey = %+v, %v", res, err)
	}
	if kept, err := core(t, s).BackupKeys(control.ControlBackupKeysArgs{Host: e.Name}); err != nil || len(kept.Keys) != 1 || kept.Keys[0].Key != backupKey {
		t.Fatalf("backup keys = %+v, %v", kept, err)
	}
}

func TestTheWayOverQrelayOutlivesTheProcessAndItsFailureIsNamed(t *testing.T) {
	s, dir, _ := created(t)
	relay, _ := redeemOverRelay(t, s)
	s.Close()
	later := openAt(t, dir)
	ok(t, later.Unlock(passphrase))
	relay.Fail(t, "unreachable", "no client runs on this machine", "See: qrelay status")
	if e := hosts(t, later, true)[0]; e.Reason != control.CodeRelayUnreachable || e.Relay == nil || e.Route != "" {
		t.Fatalf("host = %+v", e)
	}
	res, err := core(t, later).Rekey()
	ok(t, err)
	if h := res.Hosts[0]; h.Reason != control.CodeRelayUnreachable || h.Detail == "" || h.Direct {
		t.Fatalf("rekey = %+v", h)
	}
}
