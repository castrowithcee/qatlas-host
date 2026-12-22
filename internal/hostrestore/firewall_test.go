package hostrestore

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/hostdescription"
	"github.com/castrowithcee/qatlas-host/internal/security/firewall"
)

// firewallEntries lists the entries for the rules of an old server on a new one that opens nothing yet.
func firewallEntries(t *testing.T, tool string, list *firewall.RuleList, old hostchange.OldFirewall) (map[string]Entry, []string) {
	t.Helper()
	desc := hostdescription.Description{Network: hostdescription.Network{Firewall: &hostdescription.Firewall{Tool: tool, Rules: list}}}
	got, err := Firewall(context.Background(), desc, old, func(_ context.Context, there []int, openings []hostchange.OldOpening) ([]hostchange.RestoreCheck, error) {
		if !slices.Equal(there, []int{22}) {
			t.Errorf("SSH ports of the old server %v", there)
		}
		var out []hostchange.RestoreCheck
		for _, o := range openings {
			c := hostchange.RestoreCheck{ID: o.String(), Problem: o.Problem, Off: o.Off != ""}
			if c.Off {
				c.Notes = []string{o.Off}
			}
			out = append(out, c)
		}
		return out, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]Entry{}
	for _, e := range got {
		key := e.ID
		if e.Kind == hostchange.ServiceGroupInfo {
			key = e.Name
		}
		by[key] = e
	}
	return by, Chosen(got)
}

func TestFirewallTakesOnlyPlainOpenings(t *testing.T) {
	allow := func(proto string, ports ...string) firewall.Rule {
		return firewall.Rule{Action: firewall.ActionAllow, Protocol: proto, Ports: ports}
	}
	block := firewall.Rule{Action: firewall.ActionBlock, Protocol: "tcp", Ports: []string{"8443"}}
	limited, unclear := allow("tcp", "5432"), allow("tcp", "7000")
	limited.Limited, unclear.Unclear = true, true
	rules := []firewall.Rule{block, allow("tcp", "443", "8443"), allow("", "53"), allow("udp", "6000-6010"), limited, unclear,
		allow("icmp"), allow("tcp", "1;reboot"), allow("tcp", "--force")}
	v6 := append(slices.Clone(rules), allow("tcp", "9000"))
	by, chosen := firewallEntries(t, "nftables", &firewall.RuleList{IPv4: &firewall.FamilyRules{Default: firewall.ActionBlock, Rules: rules},
		IPv6: &firewall.FamilyRules{Default: firewall.ActionBlock, Rules: v6}}, hostchange.OldFirewall{})
	if want := []string{"443/tcp", "53/tcp", "53/udp", "6000:6010/udp"}; !slices.Equal(chosen, want) {
		t.Errorf("chosen %q", chosen)
	}
	for id, reason := range map[string]string{"8443/tcp": "blocked the port", "9000/tcp": "one of IPv4 and IPv6", "block tcp 8443": "it blocks",
		"allow tcp 5432": "some senders", "allow tcp 7000": "could not read", "allow icmp all ports": "no port of tcp",
		"allow tcp 1;reboot": "could not read", "allow tcp --force": "could not read"} {
		if e, ok := by[id]; !ok || e.Selected || !strings.Contains(e.Reason, reason) {
			t.Errorf("%s: %+v", id, e)
		}
	}
	by, chosen = firewallEntries(t, "iptables", &firewall.RuleList{IPv4: &firewall.FamilyRules{Rules: []firewall.Rule{allow("tcp")}}}, hostchange.OldFirewall{})
	if len(chosen) != 0 || !strings.Contains(by["allow tcp all ports"].Reason, "everything") {
		t.Errorf("a rule for every port: %q %+v", chosen, by)
	}
	// A rule before it that nobody can read and that may block leaves nothing certain.
	unclear.Action = "demo\x1b"
	_, chosen = firewallEntries(t, "iptables", &firewall.RuleList{IPv4: &firewall.FamilyRules{Rules: []firewall.Rule{unclear, allow("tcp", "443")}}}, hostchange.OldFirewall{})
	if len(chosen) != 1 || chosen[0] != "443/tcp" { // it names another port
		t.Errorf("chosen %q", chosen)
	}
	unclear.Ports = nil
	_, chosen = firewallEntries(t, "iptables", &firewall.RuleList{IPv4: &firewall.FamilyRules{Rules: []firewall.Rule{unclear, allow("tcp", "443")}}}, hostchange.OldFirewall{})
	if len(chosen) != 0 {
		t.Errorf("behind an unreadable rule: %q", chosen)
	}
}

func TestFirewallReadsUFWFromItsFiles(t *testing.T) {
	tuples := hostfirewall.ParseUFWTuples([]byte("### tuple ### limit tcp 22 0.0.0.0/0 any 0.0.0.0/0 in\n" +
		"### tuple ### allow tcp 80,443 0.0.0.0/0 any 0.0.0.0/0 Nginx%20Full - in\n### tuple ### allow tcp 5432 0.0.0.0/0 any 192.0.2.0/24 in\n"))
	_, chosen := firewallEntries(t, "ufw", &firewall.RuleList{IPv4: &firewall.FamilyRules{Default: firewall.ActionBlock}}, hostchange.OldFirewall{UFW: true, UFW4: tuples})
	if !slices.Equal(chosen, []string{"80/tcp", "443/tcp"}) {
		t.Errorf("chosen %q", chosen)
	}
}

func TestFirewallWithoutUsableRules(t *testing.T) {
	for name, fw := range map[string]*hostdescription.Firewall{"none": {Tool: "none"}, "unread": {Tool: "ufw"}, "missing": nil} {
		got, err := Firewall(context.Background(), hostdescription.Description{Network: hostdescription.Network{Firewall: fw}}, hostchange.OldFirewall{}, nil)
		if err != nil || len(got) != 1 || got[0].State != Unusable || len(Chosen(got)) != 0 {
			t.Errorf("%s: %+v %v", name, got, err)
		}
	}
	many := make([]firewall.Rule, maxOldPorts)
	for i := range many {
		many[i] = firewall.Rule{Action: firewall.ActionAllow, Protocol: "tcp", Ports: []string{"443"}}
	}
	desc := hostdescription.Description{Network: hostdescription.Network{Firewall: &hostdescription.Firewall{Tool: "nftables",
		Rules: &firewall.RuleList{IPv4: &firewall.FamilyRules{Rules: many}}}}}
	if _, err := Firewall(context.Background(), desc, hostchange.OldFirewall{}, nil); !errors.Is(err, ErrTooManyRules) {
		t.Errorf("a flood of rules: %v", err)
	}
}
