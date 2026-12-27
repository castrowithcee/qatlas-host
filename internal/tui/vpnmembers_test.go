package tui

import (
	"bytes"
	"encoding/base64"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

var vpnDemoKey = base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))

func demoInvitation(expires time.Time) vpnhub.Invitation {
	return vpnhub.Invitation{ID: "0123456789abcdef", DNSName: "vpn.example.org", Port: 51820, HubKey: vpnDemoKey,
		Address: netip.MustParsePrefix("10.99.0.3/24"), Expires: expires}
}

// standIn lets the actions be planned without the state file of the machine.
func standIn(t *testing.T, m *Model, ids ...string) {
	t.Helper()
	reg := hostchange.NewRegistry()
	for _, id := range ids {
		if err := reg.Register(hostchange.Definition{ID: id, Plan: func([]string, []byte) (hostchange.Plan, error) {
			return hostchange.Plan{Commands: []hostchange.Command{{Argv: []string{"demo-" + id}}}}, nil
		}}); err != nil {
			t.Fatal(err)
		}
	}
	m.hostReg = reg
}

func hubRead(open time.Time) vpnRead {
	hub := demoHub
	hub.PublicKey = vpnDemoKey
	return vpnRead{hub: &hub, unitActive: true, ifaceUp: true, wireGuardOn: true,
		members: []vpnhub.Member{{Name: "db-1", Address: "10.99.0.2", PublicKey: vpnDemoKey, Joined: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)}},
		invites: []vpnhub.Invite{{ID: "0123456789abcdef", Name: "web-1", Address: "10.99.0.3", Expires: open}}}
}

func TestVPNHubListsMembersAndInvitationsWithTheTextToCopy(t *testing.T) {
	r := hubRead(time.Now().Add(time.Hour))
	m, _ := vpnModel(t, i18n.English, r)
	s := shown(m)
	for _, w := range []string{"1 members, 1 open invitations", "db-1", "10.99.0.2", "last contact: not available", "sudo to see it",
		"web-1", "invitation open until", "invite host", "paste answer", "remove member", "copy invitation"} {
		if !strings.Contains(s, w) {
			t.Errorf("the tab lacks %q:\n%s", w, s)
		}
	}
	for _, w := range []string{"qhost-vpn-invitation-", "v1:0123456789abcdef"} {
		if !strings.Contains(s, w) {
			t.Errorf("the invitation text lacks %q:\n%s", w, s)
		}
	}
	if strings.Contains(s, "PrivateKey") {
		t.Error("shows a private key")
	}
	send(m, "c")
	if toldResult(m) == "" {
		t.Error("copy handed nothing over")
	}
	r.seen = map[string]int64{vpnDemoKey: time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC).Unix()}
	m, _ = vpnModel(t, i18n.German, r)
	offers(t, m, "Einladung kopieren")
	if s := shown(m); !strings.Contains(s, "Teilnehmer") || strings.Contains(s, "nicht verfügbar") {
		t.Errorf("German or last contact wrong:\n%s", s)
	}
}

func TestVPNInviteAsksAndRunsTheAction(t *testing.T) {
	m, f := vpnModel(t, i18n.English, hubRead(time.Now().Add(time.Hour)))
	standIn(t, m, hostchange.ActionVPNMemberInvite)
	send(m, seq(keys("n"), typed("Web 2"), keys("ctrl+s"))...)
	if s := flat(m.render()); m.modal != nil || !strings.Contains(s, "not a name for a member") {
		t.Fatalf("a bad name was not refused at the field:\n%s", s)
	}
	m, f = vpnModel(t, i18n.English, hubRead(time.Now().Add(time.Hour)))
	standIn(t, m, hostchange.ActionVPNMemberInvite)
	send(m, seq(keys("n"), typed("web-2"), keys("ctrl+s"))...)
	if s := flat(m.render()); m.modal == nil || !strings.Contains(s, "Invite the new host web-2") || !strings.Contains(s, "demo-vpn.member-invite") {
		t.Fatalf("no question:\n%s", s)
	}
	send(m, "y")
	if i := slices.IndexFunc(f.reqs, func(r HostRequest) bool { return slices.Contains(r.Args, hostchange.ActionVPNMemberInvite) }); i < 0 ||
		!slices.Contains(f.reqs[i].Args, "web-2") {
		t.Fatalf("requests: %v", f.reqs)
	}
}

func TestVPNAcceptPassesTheAnswerOnUnchanged(t *testing.T) {
	m, f := vpnModel(t, i18n.English, hubRead(time.Now().Add(time.Hour)))
	standIn(t, m, hostchange.ActionVPNMemberAdd)
	send(m, seq(keys("A"), typed("not-an-answer"), keys("ctrl+s"))...)
	if s := flat(m.render()); m.modal != nil || !strings.Contains(s, "is not an answer of qhost") {
		t.Fatalf("garbage was not refused at the field:\n%s", s)
	}
	m, f = vpnModel(t, i18n.English, hubRead(time.Now().Add(time.Hour)))
	standIn(t, m, hostchange.ActionVPNMemberAdd)
	answer := vpnhub.Answer{ID: "0123456789abcdef", Key: vpnDemoKey}.String()
	send(m, seq(keys("A"), typed(answer), keys("ctrl+s"))...)
	if s := flat(m.render()); m.modal == nil || !strings.Contains(s, "Let the host web-1 (address 10.99.0.3) in") {
		t.Fatalf("no question naming the host:\n%s", s)
	}
	send(m, "y")
	if i := slices.IndexFunc(f.reqs, func(r HostRequest) bool { return slices.Contains(r.Args, hostchange.ActionVPNMemberAdd) }); i < 0 ||
		!slices.Contains(f.reqs[i].Args, answer) {
		t.Fatalf("requests: %v", f.reqs)
	}
}

func TestVPNRemovePicksAMemberOrAnInvitation(t *testing.T) {
	m, f := vpnModel(t, i18n.English, hubRead(time.Now().Add(time.Hour)))
	standIn(t, m, hostchange.ActionVPNMemberRemove)
	send(m, seq(keys("x"), keys("ctrl+s"))...)
	if s := flat(m.render()); m.modal == nil || !strings.Contains(s, "Remove db-1 from the VPN") {
		t.Fatalf("no question:\n%s", s)
	}
	send(m, "y")
	if i := slices.IndexFunc(f.reqs, func(r HostRequest) bool { return slices.Contains(r.Args, hostchange.ActionVPNMemberRemove) }); i < 0 ||
		!slices.Contains(f.reqs[i].Args, "db-1") {
		t.Fatalf("requests: %v", f.reqs)
	}
}

func TestVPNExpiredInvitationHasNoTextToCopy(t *testing.T) {
	m, _ := vpnModel(t, i18n.English, hubRead(time.Now().Add(-time.Hour)))
	s := flat(m.render())
	if !strings.Contains(s, "invitation expired") || strings.Contains(s, "qhost-vpn-invitation-") || strings.Contains(s, "copy invitation") {
		t.Fatalf("expired invitation:\n%s", s)
	}
}

func memberRead() vpnRead {
	return vpnRead{unitActive: true, ifaceUp: true, wireGuardOn: true, membership: &vpnhub.Membership{Interface: vpnhub.Interface, Invite: "0123456789abcdef",
		HubDNSName: "vpn.example.org", HubPort: 51820, HubPublicKey: vpnDemoKey, Address: "10.99.0.3/24", PublicKey: vpnDemoKey}}
}

func TestVPNMemberShowsTheMembershipAndTheAnswerAgain(t *testing.T) {
	m, _ := vpnModel(t, i18n.English, memberRead())
	s := flat(m.render())
	for _, w := range []string{"Member of a WireGuard network", "reaches the other members", "vpn.example.org:51820", "10.99.0.3/24", "qhost-vpn-answer-v1:0123456789abcdef", "Host > Changes", "copy answer"} {
		if !strings.Contains(s, w) {
			t.Errorf("the tab lacks %q:\n%s", w, s)
		}
	}
	if strings.Contains(s, "not set up") || strings.Contains(s, "set up hub") {
		t.Error("offers a hub on a member")
	}
	send(m, "c")
	if toldResult(m) == "" {
		t.Error("copy handed nothing over")
	}
}

func TestVPNJoinChecksTheInvitationAndAsksWithBothSteps(t *testing.T) {
	m, _ := vpnModel(t, i18n.English, vpnRead{})
	standIn(t, m, hostchange.ActionVPNJoin, hostchange.ActionRecipeInstall)
	send(m, seq(keys("J"), typed("hello"), keys("ctrl+s"))...)
	if s := flat(m.render()); m.modal != nil || !strings.Contains(s, "is not an invitation of qhost") {
		t.Fatalf("garbage was not refused at the field:\n%s", s)
	}
	m, f := vpnModel(t, i18n.English, vpnRead{})
	standIn(t, m, hostchange.ActionVPNJoin, hostchange.ActionRecipeInstall)
	inv := demoInvitation(time.Now().Add(time.Hour)).String()
	send(m, seq(keys("J"), typed(inv), keys("ctrl+s"))...)
	if s := flat(m.render()); m.modal == nil || !strings.Contains(s, "WireGuard is not installed") || !strings.Contains(s, "vpn.example.org:51820") ||
		!strings.Contains(s, "demo-recipe.install") || !strings.Contains(s, "demo-vpn.join") {
		t.Fatalf("no question with both steps:\n%s", s)
	}
	send(m, "y")
	if !askedApply(f, hostchange.ActionRecipeInstall) {
		t.Fatalf("no install request: %v", f.reqs)
	}
}

func TestVPNJoinWithWireGuardPassesTheInvitationOnUnchanged(t *testing.T) {
	m, f := vpnModel(t, i18n.German, vpnRead{wireGuardOn: true})
	standIn(t, m, hostchange.ActionVPNJoin)
	inv := demoInvitation(time.Now().Add(time.Hour)).String()
	send(m, seq(keys("J"), typed(inv), keys("ctrl+s"))...)
	if s := flat(m.render()); m.modal == nil || !strings.Contains(s, "Dem WireGuard-Netz der Zentrale vpn.example.org:51820") {
		t.Fatalf("no question:\n%s", s)
	}
	send(m, "y")
	if i := slices.IndexFunc(f.reqs, func(r HostRequest) bool { return slices.Contains(r.Args, hostchange.ActionVPNJoin) }); i < 0 ||
		!slices.Contains(f.reqs[i].Args, inv) {
		t.Fatalf("requests: %v", f.reqs)
	}
}
