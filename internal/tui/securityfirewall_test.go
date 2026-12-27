package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/security/firewall"
)

// fwJSON is an invented report as the sudo command prints it: ufw led by qhost, SSH let through, a database port
// blocked, a container port that Docker publishes past the rules, and a port whose verdict is unknown.
const fwJSON = `{"kind":"ufw","control":"can-lead","active":true,"rules":"read","docker_backend":"iptables","notes":["containers of Docker engines without a deploy service are not read"],
"ports":[
{"protocol":"tcp","address":"0.0.0.0","port":22,"origin":"host","service":"sshd","user":"root","reach":"open"},
{"protocol":"tcp","address":"192.0.2.10","port":5432,"origin":"host","service":"postgres","user":"postgres","reach":"blocked"},
{"protocol":"tcp","address":"0.0.0.0","port":8080,"origin":"container","engine":"docker","container":"web","reach":"open"},
{"protocol":"udp","address":"::","port":5353,"origin":"host","user":"avahi","reach":"unknown"}]}`

// fwLocalJSON is what the same host shows without root: the rules are not read, so no port has a verdict.
const fwLocalJSON = `{"kind":"ufw","control":"can-lead","active":true,"rules":"needs-root","docker_backend":"iptables",
"notes":[],"note_items":[{"code":"needs-root"},{"code":"engine-failed","args":["rootless:alice","connection refused"]},{"code":"bare-engines"}],
"ports":[
{"protocol":"tcp","address":"0.0.0.0","port":22,"origin":"host","service":"sshd","user":"root","reach":"unknown"},
{"protocol":"tcp","address":"0.0.0.0","port":8080,"origin":"container","engine":"docker","container":"web","reach":"unknown"}]}`

func decodeReport(t *testing.T, s string) firewall.Report {
	t.Helper()
	var r firewall.Report
	if err := json.Unmarshal([]byte(s), &r); err != nil {
		t.Fatal(err)
	}
	return r
}

// firewallModel opens the page. local is what the process reads on its own; root says the process has root.
func firewallModel(t *testing.T, lang i18n.Lang, euid int, local, sudo string) (*Model, *fakeRoot, *int) {
	t.Helper()
	m := newTestModel(t, lang, demoBackend(), wideWidth, 40)
	m.euid = func() int { return euid }
	f := &fakeRoot{report: sudo, root: euid == 0}
	m.root = f.hook()
	reads := new(int)
	m.sec.fw.src = func(context.Context, Backend) firewall.Report { *reads++; return decodeReport(t, local) }
	send(m, "tab:security/firewall")
	return m, f, reads
}

func TestFirewallPageShowsWhatIsSeenWithoutRootAndSaysSo(t *testing.T) {
	m, f, reads := firewallModel(t, i18n.English, 1000, fwLocalJSON, fwJSON)
	if *reads != 1 || len(f.reqs) != 0 || m.modal != nil {
		t.Fatalf("reads %d, requests %v, modal %v: the page must read on its own without sudo", *reads, f.reqs, m.modal)
	}
	openCards(m)
	screen := flat(m.render())
	for _, w := range []string{"ufw", "Qatlas Host can lead it", "not read, they need root", "22/tcp", "container web (docker)", "unknown",
		"The rules of the firewall are not read yet.", "Only root can read them", "Ports of containers are missing here.",
		"The deploy service of the rootless:alice engine could not be asked (connection refused)", "Containers of Docker engines without a deploy service are not read."} {
		if !strings.Contains(screen, w) {
			t.Errorf("the page lacks %q:\n%s", w, screen)
		}
	}
}

func TestFirewallPageReadsTheRulesAfterTheQuestionWithTheExactCommand(t *testing.T) {
	m, f, _ := firewallModel(t, i18n.English, 1000, fwLocalJSON, fwJSON)
	send(m, "R")
	if m.modal == nil || !strings.Contains(flat(m.render()), "$ sudo qhost host firewall --output json") || len(f.reqs) != 0 {
		t.Fatalf("no question with the exact command:\n%s", m.render())
	}
	send(m, "y")
	want := []string{"host", "firewall", "--output", "json"}
	if !slices.ContainsFunc(f.reqs, func(r HostRequest) bool { return slices.Equal(r.Args, want) }) {
		t.Fatalf("requests %v, want one with %q", f.reqs, want)
	}
	screen := flat(m.render())
	for _, w := range []string{"let through", "blocked", "Docker uses: iptables"} {
		if !strings.Contains(screen, w) {
			t.Errorf("the page lacks %q:\n%s", w, screen)
		}
	}
	if strings.Contains(screen, "can be read as root only") {
		t.Errorf("the page still asks for root after the rules were read:\n%s", screen)
	}
}

func TestFirewallPageReadsAgainInProcessAsRootAndAnswersGerman(t *testing.T) {
	m, f, reads := firewallModel(t, i18n.German, 0, fwJSON, "")
	send(m, "R")
	if *reads != 2 || len(f.reqs) != 0 || m.modal != nil {
		t.Fatalf("reads %d, requests %v: root reads in the process, without sudo", *reads, f.reqs)
	}
	screen := flat(m.render())
	for _, w := range []string{"Wer sie führt: Qatlas Host kann sie führen", "Container web (docker)", "Erreichbare Ports", "durchgelassen"} {
		if !strings.Contains(screen, w) {
			t.Errorf("the page lacks %q:\n%s", w, screen)
		}
	}
}

func TestFirewallNotesAreShownInGermanWithTheirValues(t *testing.T) {
	m, _, _ := firewallModel(t, i18n.German, 1000, fwLocalJSON, "")
	openCards(m)
	screen := flat(m.render())
	for _, w := range []string{"Der Deploy-Dienst der Engine rootless:alice konnte nicht gefragt werden (connection refused)",
		"Container von Docker-Engines ohne Deploy-Dienst werden nicht gelesen.", "darum ist unbekannt, welche Ports die Firewall durchlässt"} {
		if !strings.Contains(screen, w) {
			t.Errorf("the page lacks %q:\n%s", w, screen)
		}
	}
	if strings.Contains(screen, "could not be asked") {
		t.Errorf("an English note shows in the German page:\n%s", screen)
	}
}

func TestFirewallPageSaysWhenNoneIsFoundAndOffersNoHardening(t *testing.T) {
	m, _, _ := firewallModel(t, i18n.English, 0, `{"kind":"none","control":"can-lead","active":false,"rules":"unsupported","notes":[],"note_items":[],"ports":[]}`, "")
	screen := flat(m.render())
	for _, w := range []string{"none found", "No port listens or is published."} {
		if !strings.Contains(screen, w) {
			t.Errorf("the page lacks %q:\n%s", w, screen)
		}
	}
	if strings.Contains(screen, "harden SSH") {
		t.Errorf("the firewall page offers the SSH hardening:\n%s", screen)
	}
}

// firewallPorts is a report of n ports that containers publish, from 8001 on.
func firewallPorts(n int) string {
	ports := make([]string, n)
	for i := range ports {
		ports[i] = fmt.Sprintf(`{"protocol":"tcp","address":"0.0.0.0","port":%d,"origin":"container","engine":"docker","container":"web-%d","reach":"open"}`, 8001+i, i+1)
	}
	return `{"kind":"ufw","control":"can-lead","active":true,"rules":"read","docker_backend":"iptables","notes":[],"ports":[` + strings.Join(ports, ",") + `]}`
}

func TestFirewallPageNamesItsKindOnceAndScrollsThroughEveryPort(t *testing.T) {
	for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
		m, _, _ := firewallModel(t, lang, 0, firewallPorts(60), "")
		if s := shown(m); strings.Count(s, "ufw") != 1 || !strings.Contains(s, "8001/tcp") || strings.Contains(s, "8060/tcp") {
			t.Fatalf("%s: the first screen:\n%s", lang, s)
		}
		send(m, "down", "down")
		seen := map[string]bool{}
		for range 60 {
			s := m.render()
			for i := range 60 {
				if p := fmt.Sprintf("%d/tcp", 8001+i); strings.Contains(s, p) {
					seen[p] = true
				}
			}
			send(m, "pgdown")
		}
		if len(seen) != 60 || !barShown(m) {
			t.Fatalf("%s: %d of 60 ports seen", lang, len(seen))
		}
		// Up at the first line leads out of the content.
		send(m, "home", "up")
		if top := offsetOf(m, &m.sec.fw.scroll); top != 0 || m.focus() == kittui.ZoneRows {
			t.Fatalf("%s: top %d, focus %v", lang, top, m.focus())
		}
	}
}

func TestFirewallPageTakesTheWheel(t *testing.T) {
	m, _, _ := firewallModel(t, i18n.English, 0, firewallPorts(60), "")
	m.render()
	for _, p := range m.parts {
		if p.scroll != nil {
			p.scroll(1)
		}
	}
	if m.render(); offsetOf(m, &m.sec.fw.scroll) == 0 {
		t.Fatal("the wheel does not move the page")
	}
}

func TestFirewallContainersComeFromTheBackendWithTheirEngine(t *testing.T) {
	b := demoBackend()
	b.containers = control.ContainerListResult{Groups: []control.ContainerGroup{{Kind: control.ContainerKindOwn, Engine: "system", Name: "web",
		Containers: []control.ContainerSummary{
			{Name: "web-1", State: control.ContainerRunning}, {Name: "web-off", State: control.ContainerStopped}, {Name: "web-2", State: control.ContainerRunning}}}}}
	b.containersDown = []control.EngineNotChecked{{Engine: "rootless:alice", Reason: "down"}}
	b.containerDetails = map[string]control.ContainerDetail{
		"web-1": {Ports: []control.ContainerPort{{PrivatePort: 80, PublicPort: 8080, Protocol: "tcp", HostIP: "0.0.0.0"}}}}
	got, notes := firewallContainers(context.Background(), b)
	if len(got) != 1 || got[0].Engine != "system" || got[0].Name != "web-1" || len(got[0].Ports) != 1 {
		t.Fatalf("containers %+v", got)
	}
	var codes []string
	for _, n := range notes {
		codes = append(codes, n.Code)
	}
	want := []string{firewall.NoteEngineFailed, firewall.NotePortsFailed, firewall.NoteBareEngines}
	if !slices.Equal(codes, want) {
		t.Fatalf("note codes %v, want %v", codes, want)
	}
}

func TestGoldenSecurityFirewall(t *testing.T) {
	for name, lang := range goldenLangs {
		for size, dim := range goldenFormSizes {
			t.Run(name+"."+size, func(t *testing.T) {
				m := newTestModel(t, lang, demoBackend(), dim[0], dim[1])
				m.euid = func() int { return 1000 }
				m.sec.fw.src = func(context.Context, Backend) firewall.Report { return decodeReport(t, fwLocalJSON) }
				send(m, "tab:security/firewall")
				screen := m.render()
				checkScreen(t, screen, dim[0], dim[1])
				checkGolden(t, "security.firewall."+name+"."+size+".golden", screen+"\n")
			})
		}
	}
}

func TestFirewallPageTurnsTheFirewallOfTheSystemOn(t *testing.T) {
	none := `{"kind":"none","control":"can-lead","active":false,"rules":"read","can_enable":"firewalld","notes":[],"note_items":[],"ports":[` +
		`{"port":24680,"protocol":"tcp","origin":"host","service":"sshd","reach":"open"},{"port":24680,"protocol":"tcp","origin":"host","service":"sshd","reach":"open"}]}`
	m, _, _ := firewallModel(t, i18n.English, 1000, none, "")
	if screen := flat(m.render()); !strings.Contains(screen, "Press n to turn firewalld on") || strings.Contains(screen, "this page only reads") {
		t.Errorf("the page does not name the way:\n%s", screen)
	}
	send(m, "n")
	screen := flat(m.render())
	for _, w := range []string{"Turn on the firewall firewalld?", "SSH on port 24680", "If Docker runs, it is restarted", "taken back"} {
		if !strings.Contains(screen, w) {
			t.Errorf("the question lacks %q:\n%s", w, screen)
		}
	}
	m, _, _ = firewallModel(t, i18n.English, 1000, strings.Replace(none, `"can_enable":"firewalld",`, "", 1), "")
	if send(m, "n"); m.modal != nil {
		t.Error("the page offers to turn on a firewall this system does not have")
	}
}
