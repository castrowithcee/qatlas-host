package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/security/firewall"
)

func fwContainersJSON(state, backend string) string {
	return `{"kind":"ufw","control":"can-lead","active":true,"rules":"read","docker_backend":"` + backend + `","container_firewall":"` + state + `","notes":[],
"ports":[{"protocol":"tcp","address":"0.0.0.0","port":22,"origin":"host","service":"sshd","user":"root","reach":"open"},
{"protocol":"tcp","address":"0.0.0.0","port":8080,"origin":"container","engine":"docker","container":"web","reach":"open"}]}`
}

func TestFirewallPageOffersTheFirewallForContainersOnlyWhenItIsOff(t *testing.T) {
	for _, tc := range []struct {
		state, backend, want string
		offered              bool
	}{
		{"off", "iptables", "Firewall for containers: off", true},
		{"on", "iptables", "Firewall for containers: on", false},
		{"unknown", "iptables", "Firewall for containers: not known", false},
		{"off", "nftables", "Docker writes its rules with nftables here", false},
		{"off", "off", "Docker is set not to write firewall rules here", false},
	} {
		m, f, _ := firewallModel(t, i18n.English, 0, fwContainersJSON(tc.state, tc.backend), "")
		s := flat(m.render())
		if !strings.Contains(s, tc.want) || strings.Contains(s, "Press E") != tc.offered {
			t.Errorf("%s/%s: want %q, offered %v:\n%s", tc.state, tc.backend, tc.want, tc.offered, s)
		}
		send(m, "e")
		if (m.modal != nil) != tc.offered || askedApply(f, hostchange.ActionFirewallContainers) {
			t.Errorf("%s/%s: key e opened %v", tc.state, tc.backend, m.modal != nil)
		}
	}
}

func TestFirewallContainersAskWithTheCommandAndRunAfterYes(t *testing.T) {
	m, f, _ := firewallModel(t, i18n.English, 0, fwContainersJSON("off", "iptables"), "")
	send(m, "e")
	s := flat(m.render())
	for _, w := range []string{"Let ufw decide for the ports of containers too?", "published by Docker", "ufw reload"} {
		if m.modal == nil || !strings.Contains(s, w) {
			t.Fatalf("question lacks %q:\n%s", w, s)
		}
	}
	send(m, "y")
	if !askedApply(f, hostchange.ActionFirewallContainers) {
		t.Fatalf("no apply request: %v", f.reqs)
	}
}

func TestGoldenSecurityFirewallContainers(t *testing.T) {
	for _, tc := range []struct {
		name  string
		steps []string
	}{
		{"security.firewall.containers", nil},
		{"security.firewall.containers.confirm", keys("e")},
	} {
		for lname, lang := range goldenLangs {
			for size, dim := range goldenFormSizes {
				t.Run(tc.name+"."+lname+"."+size, func(t *testing.T) {
					m := newTestModel(t, lang, demoBackend(), dim[0], dim[1])
					m.euid = func() int { return 0 }
					m.root = (&fakeRoot{root: true}).hook()
					m.sec.fw.src = func(context.Context, Backend) firewall.Report {
						return decodeReport(t, fwContainersJSON("off", "iptables"))
					}
					send(m, "tab:security/firewall")
					send(m, tc.steps...)
					screen := m.render()
					checkScreen(t, screen, dim[0], dim[1])
					checkGolden(t, tc.name+"."+lname+"."+size+".golden", screen+"\n")
				})
			}
		}
	}
}

func TestFirewallPageSaysFirewalldDoesNotCoverContainers(t *testing.T) {
	report := strings.Replace(fwContainersJSON("unmanaged", "iptables"), `"kind":"ufw"`, `"kind":"firewalld"`, 1)
	for lang, want := range map[i18n.Lang]string{
		i18n.English: "Docker lets container ports through past firewalld",
		i18n.German:  "Docker lässt Container-Ports an firewalld vorbei durch",
	} {
		m, f, _ := firewallModel(t, lang, 0, report, "")
		s := flat(m.render())
		if !strings.Contains(s, want) || strings.Contains(s, "Press E") || strings.Contains(s, "Drücke E") {
			t.Errorf("%v: want %q without an offer:\n%s", lang, want, s)
		}
		send(m, "e")
		if m.modal != nil || askedApply(f, hostchange.ActionFirewallContainers) {
			t.Errorf("%v: key e opened the firewall for containers under firewalld", lang)
		}
	}
}
