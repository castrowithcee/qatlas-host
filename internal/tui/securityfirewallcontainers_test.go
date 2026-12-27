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

func firewalldContainersJSON(state, backend, items string) string {
	r := strings.Replace(fwContainersJSON(state, backend), `"kind":"ufw"`, `"kind":"firewalld"`, 1)
	return strings.Replace(r, `"notes":[]`, `"notes":[],"note_items":[`+items+`]`, 1)
}

func TestFirewallPageGuidesTheFirewallForContainersUnderFirewalld(t *testing.T) {
	for _, tc := range []struct {
		state, items string
		en, de       []string
		offered      bool
	}{
		{"off", "", []string{"Firewall for containers: off: Docker lets container ports through past firewalld", "inet qhost"},
			[]string{"Docker lässt Container-Ports an firewalld vorbei durch", "inet qhost"}, true},
		{"on", "", []string{"on: a container port is reachable only if firewalld opens it"},
			[]string{"an: ein Container-Port ist nur erreichbar, wenn firewalld ihn öffnet"}, false},
		{"inactive", `{"code":"containers-inactive"}`, []string{"set up, but not loaded since the start", "was not loaded at the start"},
			[]string{"eingerichtet, aber seit dem Start nicht geladen", "beim Start nicht geladen"}, false},
		{"foreign", "", []string{"a unit of that name is not from Qatlas Host", "that Qatlas Host did not write"},
			[]string{"eine Unit dieses Namens stammt nicht von Qatlas Host", "nicht von Qatlas Host stammt"}, false},
	} {
		for lang, want := range map[i18n.Lang][]string{i18n.English: tc.en, i18n.German: tc.de} {
			m, f, _ := firewallModel(t, lang, 0, firewalldContainersJSON(tc.state, "iptables", tc.items), "")
			s := flat(m.render())
			for _, w := range want {
				if !strings.Contains(s, w) {
					t.Errorf("%s %v: want %q:\n%s", tc.state, lang, w, s)
				}
			}
			if strings.Contains(s, "ufw") || strings.Contains(s, "Press E") != (tc.offered && lang == i18n.English) {
				t.Errorf("%s %v: wrong offer or ufw named:\n%s", tc.state, lang, s)
			}
			send(m, "e")
			if (m.modal != nil) != tc.offered || askedApply(f, hostchange.ActionFirewallContainers) {
				t.Errorf("%s %v: key e opened %v", tc.state, lang, m.modal != nil)
			}
		}
	}
}

func TestFirewallContainersUnderFirewalldAskWithItsOwnQuestion(t *testing.T) {
	m, f, _ := firewallModel(t, i18n.English, 0, firewalldContainersJSON("off", "iptables", ""), "")
	send(m, "e")
	s := flat(m.render())
	for _, w := range []string{"Let firewalld decide for the ports of containers too?", "inet qhost", "published by Docker"} {
		if m.modal == nil || !strings.Contains(s, w) {
			t.Fatalf("question lacks %q:\n%s", w, s)
		}
	}
	send(m, "y")
	if !askedApply(f, hostchange.ActionFirewallContainers) {
		t.Fatalf("no apply request: %v", f.reqs)
	}
}

func TestFirewallPageCannotTurnOnContainersUnderFirewalldWithNftablesDocker(t *testing.T) {
	m, _, _ := firewallModel(t, i18n.English, 0, firewalldContainersJSON("off", "nftables", ""), "")
	if s := flat(m.render()); !strings.Contains(s, "Docker writes its rules with nftables here") || strings.Contains(s, "Press E") {
		t.Errorf("%s", s)
	}
}
