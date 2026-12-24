package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

// firewallDriftModel is the Profiles page of a profile with a firewall after its comparison with sudo, which answers drift.
func firewallDriftModel(t *testing.T, lang i18n.Lang, status, message, steps string) (*Model, *fakeRoot) {
	t.Helper()
	m, f, _ := profileModel(t, lang, map[profile.Layer]string{profile.LayerBase: "format: 1\nfirewall: {ports: []}\n"})
	m.hostReg = hostchange.Default()
	m.alerts.compare = &fakeCompare{res: control.ProfileCompareResult{Blocks: []control.ProfileDrift{drift("firewall", profile.StatusNeedsRoot, "demo")}}}
	f.reports = func(argv []string) string {
		if slices.Contains(argv, "compare") {
			return `[{"block":"firewall","layer":"base","status":"` + status + `","message":"` + message + `","steps":[` + steps + `]}]`
		}
		return appliedReport(hostchange.ActionFirewallClose)
	}
	send(m, "R")
	send(m, "v")
	return m, f
}

func TestProfilesPageNamesAPortBeforeItClosesIt(t *testing.T) {
	step := `{"action":"firewall.close","args":["8080","tcp"],"port":{"reason":"demo\u001b[31mshop","listening":["demo-web"],"docker":true}}`
	message := profile.FirewallExtra + `8080/tcp (reason \"x\"); ` + profile.FirewallKept + "22/tcp (SSH)"
	for _, tt := range []struct {
		lang      i18n.Lang
		page, ask []string
	}{
		{i18n.English, []string{"The host differs: Port 8080/tcp is open, but not in the profile.", "Stays open although the profile does not name it: 22/tcp (SSH)."},
			[]string{"Port 8080 (tcp) can no longer be reached from outside.", `Reason in the firewall: demo\x1b[31mshop`, "Listening on it: demo-web", "Docker publishes this port for a container."}},
		{i18n.German, []string{"Der Host weicht ab: Port 8080/tcp ist offen, aber nicht im Profil.", "Bleibt offen, obwohl das Profil es nicht nennt: 22/tcp (SSH)."},
			[]string{"Port 8080 (tcp) ist danach von außen nicht mehr erreichbar.", "Begründung in der Firewall: demo", "Darauf lauscht: demo-web", "Docker veröffentlicht diesen Port"}},
	} {
		m, f := firewallDriftModel(t, tt.lang, "differs", message, step)
		contains(t, m, tt.page...)
		send(m, "e")
		contains(t, m, tt.ask...)
		before := len(f.reqs)
		send(m, "y")
		if got := askedArgs(f); len(f.reqs) == before || !strings.Contains(got, "firewall.close 8080 tcp") {
			t.Errorf("command %q", got)
		}
	}
}

func TestProfilesPageShowsTheNotesOfAFirewallThatMatchesAndTurnsOneOnWithItsDeadline(t *testing.T) {
	m, _ := firewallDriftModel(t, i18n.English, "fits", "fits; "+profile.FirewallKept+"51820/udp (VPN); "+profile.FirewallPublished+"8080/tcp", "")
	contains(t, m, "The host matches.", "51820/udp (VPN).", "Docker publishes it for a container: 8080/tcp.")
	if strings.Contains(m.render(), "e match host") {
		t.Error("a change is offered for a firewall that matches")
	}
	m, f := firewallDriftModel(t, i18n.English, "differs", profile.FirewallOff, `{"action":"firewall.enable","args":[]}`)
	contains(t, m, "The host differs: the firewall is off.")
	send(m, "e")
	contains(t, m, "The port of SSH is opened first", "Unless a new login confirms the change within 10m")
	send(m, "y")
	if got := askedArgs(f); !strings.Contains(got, "firewall.enable") || !strings.Contains(got, "--revert-after 10m") {
		t.Errorf("command %q", got)
	}
}
