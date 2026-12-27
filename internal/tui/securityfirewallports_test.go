package tui

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/security/firewall"
)

// fwReasonJSON is an invented report with rules read: SSH, a web port opened with a reason, a database port blocked.
const fwReasonJSON = `{"kind":"ufw","control":"can-lead","active":true,"rules":"read","notes":[],
"ports":[
{"protocol":"tcp","address":"0.0.0.0","port":22,"origin":"host","service":"sshd","user":"root","reach":"open"},
{"protocol":"tcp","address":"0.0.0.0","port":8443,"origin":"host","service":"demo-web","user":"www","reach":"open","reason":"web server of the demo shop"},
{"protocol":"tcp","address":"192.0.2.10","port":5432,"origin":"host","service":"postgres","user":"postgres","reach":"blocked"},
{"protocol":"tcp","address":"any","port":9090,"origin":"firewall","reach":"open","reason":"demo cache, not running yet"}]}`

const fwForeignJSON = `{"kind":"plesk","control":"foreign","active":true,"rules":"unsupported","notes":[],"ports":[
{"protocol":"tcp","address":"0.0.0.0","port":8443,"origin":"host","service":"demo-web","user":"www","reach":"open"}]}`

func fwOpenForm(t *testing.T, lang i18n.Lang, report string, steps ...string) (*Model, *fakeRoot) {
	t.Helper()
	m, f, _ := firewallModel(t, lang, 0, report, "")
	send(m, steps...)
	return m, f
}

func askedApply(f *fakeRoot, action string) bool {
	return slices.ContainsFunc(f.reqs, func(r HostRequest) bool { return slices.Contains(r.Args, action) })
}

func TestFirewallPageShowsTheReasonOfAPort(t *testing.T) {
	m, _ := fwOpenForm(t, i18n.English, fwReasonJSON)
	if s := flat(m.render()); !strings.Contains(s, "open in the firewall, nothing listens") || !strings.Contains(s, "why: web server of the demo shop") || !strings.Contains(s, "open port") {
		t.Fatalf("no reason or button:\n%s", s)
	}
}

func TestFirewallOpenFormAsksWithTheReasonAndTheCommand(t *testing.T) {
	m, f := fwOpenForm(t, i18n.English, fwReasonJSON, seq(keys("n"), typed("8080"), keys("tab", "tab"), typed("demo blog"), keys("ctrl+s"))...)
	s := flat(m.render())
	for _, w := range []string{"Open port 8080 (tcp) in the firewall (ufw) for everyone?", "Reason: demo blog", "ufw allow 8080/tcp", "demo blog"} {
		if m.modal == nil || !strings.Contains(s, w) {
			t.Fatalf("question lacks %q:\n%s", w, s)
		}
	}
	if askedApply(f, hostchange.ActionFirewallOpen) {
		t.Fatal("ran before the answer")
	}
	send(m, "y")
	if !askedApply(f, hostchange.ActionFirewallOpen) {
		t.Fatalf("no apply request: %v", f.reqs)
	}
}

func TestFirewallOpenFormRefusesAMissingReasonAndABadPortAtTheField(t *testing.T) {
	m, _ := fwOpenForm(t, i18n.English, fwReasonJSON, seq(keys("n"), typed("8080"), keys("ctrl+s"))...)
	if s := flat(m.render()); m.modal != nil || !strings.Contains(s, "a reason is required") {
		t.Fatalf("a missing reason was not refused:\n%s", s)
	}
	m, _ = fwOpenForm(t, i18n.English, fwReasonJSON, seq(keys("n"), typed("99999"), keys("ctrl+s"))...)
	if s := flat(m.render()); m.modal != nil || !strings.Contains(s, "port number from 1 to 65535") {
		t.Fatalf("a bad port was not refused:\n%s", s)
	}
}

func TestFirewallCloseFormOffersTheOpenPortsWithoutSSH(t *testing.T) {
	m, f := fwOpenForm(t, i18n.English, fwReasonJSON, "d")
	s := flat(m.render())
	if !strings.Contains(s, "8443/tcp: web server of the demo shop") || strings.Contains(s, "22/tcp: ") || strings.Contains(s, "5432/tcp: ") {
		t.Fatalf("wrong ports offered:\n%s", s)
	}
	send(m, "ctrl+s")
	if s := flat(m.render()); m.modal == nil || !strings.Contains(s, "Close port 8443 (tcp)") || !strings.Contains(s, "delete allow 8443/tcp") {
		t.Fatalf("no question:\n%s", s)
	}
	send(m, "y")
	if !askedApply(f, hostchange.ActionFirewallClose) {
		t.Fatalf("no apply request: %v", f.reqs)
	}
}

func TestFirewallCloseFormOffersAPortNothingListensOn(t *testing.T) {
	m, f := fwOpenForm(t, i18n.English, fwReasonJSON, "d", "pick:next", "ctrl+s")
	if s := flat(m.render()); m.modal == nil || !strings.Contains(s, "Close port 9090 (tcp)") {
		t.Fatalf("the open-only port is not offered:\n%s", s)
	}
	send(m, "y")
	if !askedApply(f, hostchange.ActionFirewallClose) {
		t.Fatalf("no apply request: %v", f.reqs)
	}
}

func TestFirewallPageOffersNoButtonsWhenQhostDoesNotLeadAndSaysWhy(t *testing.T) {
	m, _ := fwOpenForm(t, i18n.English, strings.Replace(fwForeignJSON, `"kind":"plesk","control":"foreign"`, `"kind":"none","control":"can-lead"`, 1))
	s := flat(m.render())
	if strings.Contains(s, "open port") || !strings.Contains(s, "only in ufw or firewalld, and only where it leads the firewall") {
		t.Fatalf("buttons or no reason:\n%s", s)
	}
	send(m, "n", "d", "e")
	if m.set.form != nil {
		t.Fatal("a form opened")
	}
}

func TestFirewallPageOffersTheReasonFormWhereQhostDoesNotLead(t *testing.T) {
	m, f := fwOpenForm(t, i18n.English, fwForeignJSON)
	s := shown(m)
	if !strings.Contains(s, "port reason") || !strings.Contains(s, "Qatlas Host does not lead this firewall") || strings.Contains(s, "open port") {
		t.Fatalf("wrong buttons or text:\n%s", s)
	}
	send(m, "n", "d")
	if m.set.form != nil {
		t.Fatal("a form of ufw opened")
	}
	send(m, seq(keys("e"), keys("tab"), typed("panel of the demo host"), keys("ctrl+s"))...)
	s = shown(m)
	for _, w := range []string{"Save the reason for port 8443 (tcp)? Reason: panel of the demo host", "file-write /etc/qhost/port-reasons.json"} {
		if m.modal == nil || !strings.Contains(s, w) {
			t.Fatalf("question lacks %q:\n%s", w, s)
		}
	}
	send(m, "y")
	if !askedApply(f, hostchange.ActionFirewallReasonSet) {
		t.Fatalf("no apply request: %v", f.reqs)
	}
}

func TestFirewallReasonFormRefusesAMissingReasonAtTheField(t *testing.T) {
	m, _ := fwOpenForm(t, i18n.English, fwForeignJSON, "e", "ctrl+s")
	if s := flat(m.render()); m.modal != nil || !strings.Contains(s, "a reason is required") {
		t.Fatalf("a missing reason was not refused:\n%s", s)
	}
}

func TestFirewallPageShowsTheKeptReasonAndSpeaksGerman(t *testing.T) {
	m, _ := fwOpenForm(t, i18n.German, strings.Replace(fwForeignJSON, `"reach":"open"`, `"reach":"open","reason":"Panel des Demo-Hosts"`, 1))
	if s := flat(m.render()); !strings.Contains(s, "Grund: Panel des Demo-Hosts") || !strings.Contains(s, "Port-Grund") {
		t.Fatalf("no reason or button:\n%s", s)
	}
}

func TestGoldenSecurityFirewallForms(t *testing.T) {
	for _, tc := range []struct {
		name  string
		steps []string
	}{
		{"security.firewall.open", seq(keys("n"), typed("8080"), keys("tab", "tab"), typed("demo blog"))},
		{"security.firewall.open.confirm", seq(keys("n"), typed("8080"), keys("tab", "tab"), typed("demo blog"), keys("ctrl+s"))},
		{"security.firewall.close", keys("d")},
	} {
		for lname, lang := range goldenLangs {
			for size, dim := range goldenFormSizes {
				t.Run(tc.name+"."+lname+"."+size, func(t *testing.T) {
					m := newTestModel(t, lang, demoBackend(), dim[0], dim[1])
					m.euid = func() int { return 0 }
					m.root = (&fakeRoot{root: true}).hook()
					m.sec.fw.src = func(context.Context, Backend) firewall.Report { return decodeReport(t, fwReasonJSON) }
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

func TestFirewallPageLeadsFirewalldLikeUfw(t *testing.T) {
	report := strings.Replace(fwReasonJSON, `"kind":"ufw"`, `"kind":"firewalld","docker_backend":"iptables","container_firewall":"off"`, 1)
	m, _ := fwOpenForm(t, i18n.English, report, "n")
	if s := flat(m.render()); !strings.Contains(s, "default zone of the firewall (firewalld)") || !strings.Contains(s, "/etc/qhost/port-reasons.json") {
		t.Fatalf("no lead for firewalld:\n%s", s)
	}
	send(m, seq(typed("8080"), keys("tab", "tab"), typed("demo blog"), keys("ctrl+s"))...)
	if s := flat(m.render()); m.modal == nil || !strings.Contains(s, "Open port 8080 (tcp) in the firewall (firewalld)") {
		t.Fatalf("no question:\n%s", s)
	}
	m, _ = fwOpenForm(t, i18n.German, report, "d")
	if s := flat(m.render()); !strings.Contains(s, "Standardzone von firewalld") {
		t.Fatalf("no German lead for closing:\n%s", s)
	}
	// The firewall for containers is offered under firewalld as under ufw, with its own question.
	m, _ = fwOpenForm(t, i18n.English, report, "e")
	if s := flat(m.render()); m.modal == nil || !strings.Contains(s, "Let firewalld decide for the ports of containers too?") {
		t.Fatalf("the firewall for containers was not offered under firewalld:\n%s", s)
	}
}
