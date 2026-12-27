package tui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
)

// sshVPNJSON is `host ssh` of an invented host on the VPN 192.0.2.0/24, with who can reach SSH and the waiting closing.
func sshVPNJSON(external, closeID string) string {
	base := sshPortJSON(`"22"`, true, 0)
	return strings.TrimSuffix(base, "}") + `,"ssh_external":"` + external + `","vpn_network":"192.0.2.0/24","ssh_close_id":"` + closeID + `"}`
}

func TestSSHVPNClosesWithAWarningAndADeadline(t *testing.T) {
	m, f := sshPortModel(t, i18n.English, sshVPNJSON("everyone", ""), nil)
	lacks(t, "page", flat(m.render()), "SSH from outside", "open to everyone", "SSH via VPN only", "192.0.2.0/24")
	send(m, "O")
	s := flat(m.render())
	lacks(t, "question", s, "Let only your VPN (192.0.2.0/24) reach SSH?", "only the console of your provider", "NEW SSH login through the VPN", "within 10m", "ufw allow from 192.0.2.0/24")
	if len(applyActions(f)) != 0 {
		t.Fatal("ran before the answer")
	}
	send(m, "y")
	if got := applyActions(f); len(got) != 1 || got[0] != hostchange.ActionSSHCloseExternal+" 192.0.2.0/24" {
		t.Fatalf("applied %q", got)
	}
	if !hasRevertAfter(f, hostchange.ActionSSHCloseExternal) {
		t.Errorf("closing runs without a deadline: %v", f.reqs)
	}
}

func hasRevertAfter(f *fakeRoot, action string) bool {
	return slices.ContainsFunc(f.reqs, func(r HostRequest) bool {
		return slices.Contains(r.Args, "--revert-after") && slices.Contains(r.Args, action)
	})
}

func TestSSHVPNOpensAtAnyTimeWithoutADeadline(t *testing.T) {
	orders := []roothelper.OpenOrder{{ID: revertID, Made: testNow, At: testNow.Add(7 * time.Minute)}}
	m, f := sshPortModel(t, i18n.English, sshVPNJSON("vpn", revertID), orders)
	tall(m)
	s := shown(m)
	lacks(t, "page", s, "closed, waits for confirmation", "Time left: 7 min left", "Open a new SSH login through the VPN, start Qatlas Host there", "open SSH to everyone")
	send(m, "O", "y")
	if got := applyActions(f); len(got) != 1 || got[0] != hostchange.ActionSSHOpenExternal+" 192.0.2.0/24" {
		t.Fatalf("applied %q", got)
	}
	if hasRevertAfter(f, hostchange.ActionSSHOpenExternal) {
		t.Errorf("opening runs with a deadline: %v", f.reqs)
	}
}

func TestSSHVPNConfirmedClosingShowsOnlyThroughTheVPNInGerman(t *testing.T) {
	m, _ := sshPortModel(t, i18n.German, sshVPNJSON("vpn", ""), nil)
	s := flat(m.render())
	lacks(t, "page", s, "SSH von außen", "nur über das VPN", "SSH für alle öffnen", "Konsole deines Anbieters")
	if strings.Contains(s, "wartet auf Bestätigung") {
		t.Errorf("a confirmed closing still waits:\n%s", s)
	}
}

func TestSSHVPNIsNotOfferedWithoutAVPNOrWithUnknownState(t *testing.T) {
	for name, read := range map[string]string{"no VPN": sshPortJSON(`"22"`, true, 0), "unknown": sshVPNJSON("", "")} {
		m, _ := sshPortModel(t, i18n.English, read, nil)
		s := flat(m.render())
		if strings.Contains(s, "SSH via VPN only") || strings.Contains(s, "open SSH to everyone") {
			t.Errorf("%s: the key is offered:\n%s", name, s)
		}
		send(m, "O")
		if m.modal != nil {
			t.Errorf("%s: a question opened", name)
		}
	}
}

func TestSSHVPNClosingThatDoesNotStandIsNotConfirmed(t *testing.T) {
	for _, external := range []string{"vpn", "everyone"} {
		read := strings.TrimSuffix(sshVPNJSON(external, revertID), "}") + `,"ssh_close_unfinished":true}`
		m, _ := sshPortModel(t, i18n.German, read, stuckOrder())
		tall(m)
		s := shown(m)
		lacks(t, "page", s, "Änderung nicht abgeschlossen", "Der Host nimmt sie um", "Host > Änderungen")
		fsHasNot(t, "page", s, "host confirm", "wartet auf Bestätigung", "Restzeit")
	}
}
