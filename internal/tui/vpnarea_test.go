package tui

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

var demoHub = vpnhub.Hub{Interface: vpnhub.Interface, DNSName: "vpn.example.org", Network: "10.99.0.0/24", Address: "10.99.0.1", Port: 51820}

// vpnModel is a model on the tab VPN whose read returns r.
func vpnModel(t *testing.T, lang i18n.Lang, r vpnRead) (*Model, *fakeRoot) {
	t.Helper()
	m := newTestModel(t, lang, demoBackend(), wideWidth, 45)
	m.euid = func() int { return 1000 }
	f := &fakeRoot{root: false}
	m.root = f.hook()
	m.ts.vpn.src = func(context.Context) (vpnRead, error) { return r, nil }
	drain(m, m.enter(areaNetwork))
	return m, f
}

func TestNetworkAreaIsShownOnlyWithASourceOfTheHub(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 30)
	if hasArea(m) {
		t.Fatal("shown without a source")
	}
	m.ts.vpn.src = func(context.Context) (vpnRead, error) { return vpnRead{}, nil }
	if !hasArea(m) {
		t.Fatal("hidden on a host without Tailscale although the hub can be set up here")
	}
}

func TestVPNTabOffersTheSetupAndSaysWhatHappens(t *testing.T) {
	m, _ := vpnModel(t, i18n.English, vpnRead{})
	s := flat(m.render())
	for _, w := range []string{"not set up", "set up hub", "/etc/wireguard/qhost0.conf", "opens the UDP port in ufw", "Nothing has changed on this host yet"} {
		if !strings.Contains(s, w) {
			t.Errorf("the tab lacks %q:\n%s", w, s)
		}
	}
	m, _ = vpnModel(t, i18n.German, vpnRead{})
	if s := flat(m.render()); !strings.Contains(s, "nicht eingerichtet") || !strings.Contains(s, "Zentrale einrichten") {
		t.Errorf("no German text:\n%s", s)
	}
}

func TestVPNSetupFormAsksWithBothStepsWhenWireGuardIsMissing(t *testing.T) {
	m, f := vpnModel(t, i18n.English, vpnRead{})
	send(m, seq(keys("n"), typed("vpn.example.org"), keys("f2"))...)
	s := flat(m.render())
	if m.modal == nil {
		t.Fatalf("no question:\n%s", s)
	}
	for _, w := range []string{"WireGuard is not installed", "vpn.example.org", "10.99.0.0/24", "51820", "One confirmation covers both steps",
		"install --no-upgrade -- wireguard-tools", "sysctl -w net.ipv4.ip_forward=1", "ufw allow 51820/udp comment WireGuard"} {
		if !strings.Contains(s, w) {
			t.Fatalf("question lacks %q:\n%s", w, s)
		}
	}
	if len(f.reqs) != 0 {
		t.Fatal("ran before the answer")
	}
	send(m, "y")
	if !askedApply(f, hostchange.ActionRecipeInstall) {
		t.Fatalf("no install request: %v", f.reqs)
	}
}

func TestVPNSetupFormWithWireGuardAsksForTheHubOnly(t *testing.T) {
	m, f := vpnModel(t, i18n.English, vpnRead{wireGuardOn: true})
	send(m, seq(keys("n"), typed("vpn.example.org"), keys("f2"))...)
	if s := flat(m.render()); m.modal == nil || strings.Contains(s, "not installed") || !strings.Contains(s, "vpn-hub config-write") {
		t.Fatalf("wrong question:\n%s", s)
	}
	send(m, "y")
	if !askedApply(f, hostchange.ActionVPNHubSetup) || askedApply(f, hostchange.ActionRecipeInstall) {
		t.Fatalf("requests: %v", f.reqs)
	}
	if i := slices.IndexFunc(f.reqs, func(r HostRequest) bool { return slices.Contains(r.Args, hostchange.ActionVPNHubSetup) }); i < 0 ||
		!slices.Contains(f.reqs[i].Args, "vpn.example.org") || !slices.Contains(f.reqs[i].Args, "10.99.0.0/24") {
		t.Fatalf("arguments: %v", f.reqs)
	}
}

func TestVPNSetupFormRefusesBadInputAtTheField(t *testing.T) {
	m, _ := vpnModel(t, i18n.English, vpnRead{wireGuardOn: true})
	send(m, seq(keys("n"), keys("f2"))...)
	if s := flat(m.render()); m.modal != nil || !strings.Contains(s, "the DNS name of the hub is required") {
		t.Fatalf("an empty name was not refused:\n%s", s)
	}
	m, _ = vpnModel(t, i18n.English, vpnRead{wireGuardOn: true})
	send(m, seq(keys("n"), typed("203.0.113.9"), keys("f2"))...)
	if s := flat(m.render()); m.modal != nil || !strings.Contains(s, "is an IP address") {
		t.Fatalf("an IP address was not refused:\n%s", s)
	}
}

func TestVPNTabShowsTheHubWithItsStateAndOffersRemoval(t *testing.T) {
	m, f := vpnModel(t, i18n.English, vpnRead{hub: &demoHub, unitActive: true, ifaceUp: true, wireGuardOn: true})
	s := flat(m.render())
	for _, w := range []string{"running", "vpn.example.org", "10.99.0.0/24", "10.99.0.1", "51820", "qhost0 (up)", "remove hub"} {
		if !strings.Contains(s, w) {
			t.Errorf("the tab lacks %q:\n%s", w, s)
		}
	}
	if strings.Contains(s, "set up hub") {
		t.Error("the setup is offered for a hub that exists")
	}
	// The real action reads /etc/qhost/vpn.json of the machine, so a stand-in describes it here.
	reg := hostchange.NewRegistry()
	if err := reg.Register(hostchange.Definition{ID: hostchange.ActionVPNHubRemove, Plan: func([]string, []byte) (hostchange.Plan, error) {
		return hostchange.Plan{NotReversible: "demo", Commands: []hostchange.Command{{Argv: []string{"demo-remove"}}}}, nil
	}}); err != nil {
		t.Fatal(err)
	}
	m.hostReg = reg
	send(m, "d")
	if s := flat(m.render()); m.modal == nil || !strings.Contains(s, "Remove the WireGuard hub vpn.example.org") || !strings.Contains(s, "cannot be undone") {
		t.Fatalf("no question:\n%s", s)
	}
	send(m, "y")
	if !askedApply(f, hostchange.ActionVPNHubRemove) {
		t.Fatalf("no apply request: %v", f.reqs)
	}
}

func TestVPNTabSaysWhenTheInterfaceIsDown(t *testing.T) {
	m, _ := vpnModel(t, i18n.English, vpnRead{hub: &demoHub, wireGuardOn: true})
	if s := flat(m.render()); !strings.Contains(s, "not running") || !strings.Contains(s, "systemctl status wg-quick@qhost0") || !strings.Contains(s, "qhost0 (missing)") {
		t.Fatalf("down state:\n%s", s)
	}
}
