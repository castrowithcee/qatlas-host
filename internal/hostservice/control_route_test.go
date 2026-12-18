package hostservice

import (
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/pairclient/pairclienttest"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
)

func tower() *control.Relay { return &control.Relay{Service: "ssh", Person: "Ada", Machine: "tower"} }

// setRoute changes the way to the host and returns the answer.
func (f *hostsFixture) setRoute(t *testing.T, a control.RouteSetArgs) control.RouteResult {
	t.Helper()
	var res control.RouteResult
	if err := f.env.do(control.ControlRouteSetCommand, a, &res); err != nil {
		t.Fatal(err)
	}
	return res
}

// wantHost asks the host and checks the state, its reason and the way used last.
func (f *hostsFixture) wantHost(t *testing.T, state, reason, route string) control.HostEntry {
	t.Helper()
	h := f.hosts(t, true).Hosts[0]
	if h.State != state || h.Reason != reason || h.Route != route {
		t.Fatalf("host = %+v", h)
	}
	return h
}

func TestTheWayToAHostIsSetAndShownWithTheOneUsedLast(t *testing.T) {
	f := startHosts(t, true, nil)
	relay := pairclienttest.StartRelay(t, f.host.HostPort())
	direct := f.wantHost(t, control.HostReachable, "", control.RouteDirect).Name
	res := f.setRoute(t, control.RouteSetArgs{Host: direct, Relay: tower(), RelayOnly: true})
	if res.Name != "tower (Ada)" || res.Address != "" || res.Relay == nil || *res.Relay != *tower() {
		t.Fatalf("result = %+v", res)
	}
	if h := f.wantHost(t, control.HostReachable, "", control.RouteRelay); h.Name != res.Name || h.Address != "" || h.Relay == nil {
		t.Fatalf("host = %+v", h)
	}
	// The way used last stays shown while qrelay does not connect, and what it said is there.
	relay.Fail(t, "permission", "your user may not use this", "Ask for it.")
	if h := f.wantHost(t, control.HostUnreachable, control.CodeRelayDenied, control.RouteRelay); h.ReasonDetail != "your user may not use this. Ask for it." {
		t.Fatalf("detail = %q", h.ReasonDetail)
	}
	if res = f.setRoute(t, control.RouteSetArgs{Host: res.Name, Address: f.host.Address, Port: f.host.Port}); res.Name != direct || res.Relay == nil {
		t.Fatalf("result = %+v", res)
	}
	f.wantHost(t, control.HostReachable, "", control.RouteDirect)
}

func TestTheWayOverQrelayIsClearedAndEachChangeIsLoggedWithoutNames(t *testing.T) {
	f := startHosts(t, true, nil)
	name := f.hosts(t, false).Hosts[0].Name
	res := f.setRoute(t, control.RouteSetArgs{Host: name, Relay: tower(), RelayOnly: true})
	wantCode(t, f.env.do(control.ControlRouteClearCommand, control.RouteClearArgs{Host: res.Name}, nil), control.CodeRouteLast)
	f.setRoute(t, control.RouteSetArgs{Host: res.Name, Address: f.host.Address, Port: f.host.Port})
	res = control.RouteResult{}
	if err := f.env.do(control.ControlRouteClearCommand, control.RouteClearArgs{Host: name}, &res); err != nil || res.Relay != nil || res.Name != name {
		t.Fatalf("clear: %+v, %v", res, err)
	}
	changes := 0
	for _, r := range f.env.entries(t) {
		if r.Entry.Action == auditlog.OperationControlRoute {
			changes++
			if r.Entry.Station != "" || r.Entry.Host != nil {
				t.Fatalf("entry = %+v", r.Entry)
			}
		}
	}
	if changes != 4 {
		t.Fatalf("%d entries of changed ways, want 4", changes)
	}
}

func TestARefusedWayHasAFixedCodeAndOnlyRootSetsOne(t *testing.T) {
	f := startHosts(t, false, nil)
	name := stationName(f)
	for _, c := range []struct {
		args control.RouteSetArgs
		code string
	}{
		{control.RouteSetArgs{Host: "unknown.example", Relay: tower()}, control.CodeNotCoupled},
		{control.RouteSetArgs{Host: name, Relay: &control.Relay{Service: "ssh", Person: "Ada", Machine: "--mode"}}, control.CodeRouteInvalid},
		{control.RouteSetArgs{Host: name, RelayOnly: true}, control.CodeRouteLast},
	} {
		wantCode(t, f.env.do(control.ControlRouteSetCommand, c.args, nil), c.code)
	}
	user := start(t, 4100)
	wantCode(t, user.do(control.ControlRouteSetCommand, control.RouteSetArgs{Host: "a", Relay: tower()}, nil), control.CodeNotRoot)
	wantCode(t, user.do(control.ControlRouteClearCommand, control.RouteClearArgs{Host: "a"}, nil), control.CodeNotRoot)
}

func TestRedeemingOverQrelayOnlyKeepsNoAddress(t *testing.T) {
	e := start(t, 0)
	token, host := redeemToken(t, `{"v":1,"ok":true,"result":{"id":"office"}}`+"\n", time.Hour)
	relay := pairclienttest.StartRelay(t, host.HostPort())
	for _, a := range []control.RedeemArgs{{Token: token, RelayOnly: true}, {Token: token, Relay: &control.Relay{Service: "-x", Person: "Ada", Machine: "tower"}}} {
		wantCode(t, e.do(control.ControlRedeemCommand, a, nil), control.CodeRouteInvalid)
	}
	if len(relay.Calls(t)) != 0 || len(host.Lines) != 0 {
		t.Fatal("a refused way led to a connection")
	}
	var res control.RedeemResult
	if err := e.do(control.ControlRedeemCommand, control.RedeemArgs{Token: token, Relay: tower(), RelayOnly: true}, &res); err != nil {
		t.Fatal(err)
	}
	if res.Name != "tower (Ada)" || res.Address != "" || res.Port != 0 {
		t.Fatalf("result = %+v", res)
	}
	list, err := mustOpen(t, e).List()
	if err != nil || len(list) != 1 || list[0].Address != "" || list[0].Relay == nil || list[0].Relay.Machine != "tower" {
		t.Fatalf("pairings = %+v, %v", list, err)
	}
}

func TestAProposalThatQrelayDoesNotConnectSaysSo(t *testing.T) {
	relay := pairclienttest.StartRelay(t, "127.0.0.1:1")
	relay.Fail(t, "unreachable", "no client runs on this machine", "See: qrelay status")
	f := startCoupled(t, true, control.StationRolePropose, always("x\n"), func(p *pairings.Pairing) { p.Port, p.Relay = 1, (*pairings.Relay)(tower()) })
	err := f.env.do(control.ControlProposeCommand, control.ControlProposeArgs{Host: f.name, Updates: true}, nil)
	wantCode(t, err, control.CodeRelayUnreachable)
	for _, want := range []string{"nothing was sent", "both ways failed", "no client runs on this machine"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%q lacks %q", err.Error(), want)
		}
	}
	if sent := proposalLines(f.host); sent != 0 {
		t.Errorf("sent %d times", sent)
	}
}
