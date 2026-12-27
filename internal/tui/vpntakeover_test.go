package tui

import (
	"net/netip"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/vpndetect"
	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

const demoPeerKey = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="

func demoFoundHub() vpndetect.WireGuard {
	net := netip.MustParsePrefix("10.8.0.0/24")
	return vpndetect.WireGuard{Name: "wg0", Up: true, Config: true, ListenPort: 51820, Role: vpnhub.RoleHub,
		Addresses: []netip.Prefix{netip.MustParsePrefix("10.8.0.1/24")},
		Peers:     []vpndetect.Peer{{PublicKey: demoPeerKey, AllowedIPs: []netip.Prefix{netip.MustParsePrefix("10.8.0.2/32")}, LastContact: 0}},
		Takeover:  &vpnhub.Takeover{Role: vpnhub.RoleHub, Network: net, Address: netip.MustParsePrefix("10.8.0.1/24"), Port: 51820}}
}

func demoFoundMember() vpndetect.WireGuard {
	return vpndetect.WireGuard{Name: "wg1", Up: true, Config: true, Role: vpnhub.RoleMember,
		Takeover: &vpnhub.Takeover{Role: vpnhub.RoleMember, Address: netip.MustParsePrefix("10.8.0.5/24"), HubDNSName: "vpn.example.org", HubPort: 51820}}
}

func TestVPNTabShowsFoundWireGuardAndHeadscale(t *testing.T) {
	r := vpnRead{detected: vpndetect.Report{Root: true, WireGuard: []vpndetect.WireGuard{demoFoundHub(), {Name: "qhost0", Led: true}},
		Others: []vpndetect.Other{{Kind: "headscale", State: "running"}, {Kind: "tailscale", State: "connected"}}}}
	m, _ := vpnModel(t, i18n.English, r)
	s := flat(m.render())
	for _, w := range []string{"Found on this host", "wg0", "hub", "10.8.0.1/24", demoPeerKey, "10.8.0.2/32", "never", "Qatlas Host can take it over", "Headscale (running)", "take over WireGuard"} {
		if !strings.Contains(s, w) {
			t.Errorf("the tab lacks %q:\n%s", w, s)
		}
	}
	if strings.Contains(s, "Tailscale (") || strings.Contains(s, "qhost0 (") {
		t.Errorf("the tab repeats what other panels show:\n%s", s)
	}
	m, _ = vpnModel(t, i18n.English, vpnRead{detected: vpndetect.Report{WireGuard: []vpndetect.WireGuard{{Name: "wg0", Up: true}}}})
	if s := flat(m.render()); !strings.Contains(s, "sudo to see") {
		t.Errorf("no hint that sudo shows more:\n%s", s)
	}
	m, _ = vpnModel(t, i18n.German, r)
	if s := flat(m.render()); !strings.Contains(s, "Auf diesem Host gefunden") || !strings.Contains(s, "WireGuard übernehmen") {
		t.Errorf("no German text:\n%s", s)
	}
}

func TestVPNTakeOverHubAsksForTheDNSNameAndChecksIt(t *testing.T) {
	m, f := vpnModel(t, i18n.English, vpnRead{detected: vpndetect.Report{Root: true, WireGuard: []vpndetect.WireGuard{demoFoundHub()}}})
	send(m, "W")
	send(m, "ctrl+s")
	if m.modal != nil || !strings.Contains(flat(m.render()), "DNS") {
		t.Fatalf("an empty DNS name was not refused:\n%s", flat(m.render()))
	}
	send(m, seq(typed("10.8.0.1"), keys("ctrl+s"))...)
	if m.modal != nil {
		t.Fatal("an IP address was accepted as the DNS name")
	}
	send(m, seq(keys("ctrl+a"), typed("vpn.example.org"), keys("ctrl+s"))...)
	if s := flat(m.render()); m.modal == nil || !strings.Contains(s, "vpn.example.org") || !strings.Contains(s, "wg0") {
		t.Fatalf("no question:\n%s", s)
	}
	send(m, "y")
	if !askedApply(f, hostchange.ActionVPNTakeOver) {
		t.Fatalf("no take-over request: %v", f.reqs)
	}
}

func TestVPNTakeOverMemberAsksAtOnce(t *testing.T) {
	m, f := vpnModel(t, i18n.English, vpnRead{detected: vpndetect.Report{Root: true, WireGuard: []vpndetect.WireGuard{demoFoundMember()}}})
	send(m, "W")
	if s := flat(m.render()); m.modal == nil || !strings.Contains(s, "vpn.example.org") {
		t.Fatalf("no question:\n%s", s)
	}
	send(m, "y")
	if !askedApply(f, hostchange.ActionVPNTakeOver) {
		t.Fatalf("no take-over request: %v", f.reqs)
	}
}

func TestVPNTakenOverMemberShowsNoAnswer(t *testing.T) {
	mb := &vpnhub.Membership{Interface: vpnhub.Interface, HubDNSName: "vpn.example.org", HubPort: 51820, Address: "10.8.0.5"}
	m, _ := vpnModel(t, i18n.English, vpnRead{membership: mb})
	s := flat(m.render())
	if !strings.Contains(s, "took over its WireGuard") || strings.Contains(s, "qhost-vpn-answer") || strings.Contains(s, "copy answer") {
		t.Fatalf("a taken over membership shows an answer:\n%s", s)
	}
	if _, ok := m.vpnCopy(); ok {
		t.Fatal("a taken over membership copies an answer")
	}
}
