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

// sshPortJSON is `host ssh` of an invented host: SSH on the given ports, the suggestion 24680 and the login on login.
func sshPortJSON(ports string, ufw bool, login int) string {
	return sshTrialJSON(ports, ufw, login, "")
}

// sshTrialJSON is sshPortJSON with the change trial of ssh.port to 40222 waiting, unless trial is empty.
func sshTrialJSON(ports string, ufw bool, login int, trial string) string {
	led := `""`
	if ufw {
		led = `"ufw"`
	}
	return `{"password_authentication":"no","kbd_interactive_authentication":"no","permit_root_login":"no","pubkey_authentication":"yes","hardened":true,` +
		`"ports":[` + ports + `],"port_changed":` + map[bool]string{true: "true", false: "false"}[ports != `"22"`] + `,"suggested_port":24680,"firewall_leads":` + led +
		`,"login_port":` + map[bool]string{true: "40222", false: "0"}[login != 0] +
		`,"port_trial_id":"` + trial + `","port_trial":` + map[bool]string{true: "40222", false: "0"}[trial != ""] + `}`
}

// sshPortModel is the page SSH, read, with the orders the source gives.
func sshPortModel(t *testing.T, lang i18n.Lang, read string, orders []roothelper.OpenOrder) (*Model, *fakeRoot) {
	t.Helper()
	m, f := securityModel(t, lang, read)
	m.orders = func() ([]roothelper.OpenOrder, error) { return orders, nil }
	send(m, "R")
	return m, f
}

// stuckOrder is the order of the invented change that does not stand, with the id revertID.
func stuckOrder() []roothelper.OpenOrder {
	return []roothelper.OpenOrder{{ID: revertID, Made: testNow, At: testNow.Add(4 * time.Minute)}}
}

func TestSSHPortChangeThatDoesNotStandLeadsToTheJournal(t *testing.T) {
	// An order of an earlier release does not say that its change does not stand: the journal decides.
	read := strings.TrimSuffix(sshTrialJSON(`"22","40222"`, true, 40222, revertID), "}") + `,"port_trial_unfinished":true}`
	m, f := sshPortModel(t, i18n.English, read, stuckOrder())
	s := flat(m.render())
	lacks(t, "page", s, "change did not finish", "The host takes it back at", "Host > Changes", "open journal")
	fsHasNot(t, "page", s, "host confirm", "confirm port change", "waits for confirmation")
	send(m, "n")
	if m.modal != nil || len(applyActions(f)) != 0 || m.area != areaSystem || m.sys.page != pageChanges {
		t.Errorf("modal %v, page %s/%s", m.modal, m.area, m.sys.page)
	}
}

func applyActions(f *fakeRoot) []string {
	var out []string
	for _, r := range f.reqs {
		if i := slices.Index(r.Args, "--"); i >= 0 && r.Args[0] == "host" && r.Args[1] == "apply" {
			out = append(out, strings.Join(r.Args[i+1:], " "))
		}
	}
	return out
}

func lacks(t *testing.T, what, screen string, words ...string) {
	t.Helper()
	for _, w := range words {
		if !strings.Contains(screen, w) {
			t.Errorf("%s lacks %q:\n%s", what, w, screen)
		}
	}
}

func TestSSHPortWithUFWOpensTheFirewallThenMovesSSH(t *testing.T) {
	m, f := sshPortModel(t, i18n.English, sshPortJSON(`"22"`, true, 0), nil)
	s := flat(m.render())
	lacks(t, "page", s, "SSH listens on port: 22", "Suggested new port: 24680", "firewall of your provider", "change port")
	if strings.Contains(s, "does not lead the firewall") || strings.Contains(s, "finish port change") {
		t.Errorf("page shows the wrong note or step:\n%s", s)
	}
	send(m, "n")
	if s := flat(m.render()); !strings.Contains(s, "Move SSH to another port") || !strings.Contains(s, "24680") {
		t.Fatalf("no form with the suggestion:\n%s", s)
	}
	send(m, "ctrl+s")
	s = flat(m.render())
	if m.modal == nil {
		t.Fatalf("no question:\n%s", s)
	}
	lacks(t, "question", s, "Open port 24680 in the firewall", "ufw allow 24680/tcp", "00-qhost-port.conf", "within 10m")
	if len(applyActions(f)) != 0 {
		t.Fatal("ran before the answer")
	}
	send(m, "y")
	want := []string{hostchange.ActionFirewallOpen + " 24680 tcp " + hostchange.SSHPortReason, hostchange.ActionSSHPort + " 24680"}
	if got := applyActions(f); !slices.Equal(got, want) {
		t.Fatalf("applied %q, want %q", got, want)
	}
	if !slices.ContainsFunc(f.reqs, func(r HostRequest) bool {
		return slices.Contains(r.Args, "--revert-after") && slices.Contains(r.Args, hostchange.ActionSSHPort)
	}) {
		t.Errorf("ssh.port runs without a deadline: %v", f.reqs)
	}
	s = flat(m.render())
	lacks(t, "result", s, "connection through port 24680", "20261102T090000-0001")
}

func TestSSHPortWithoutUFWWarnsAndOnlyMovesSSH(t *testing.T) {
	m, f := sshPortModel(t, i18n.German, sshPortJSON(`"22"`, false, 0), nil)
	if s := flat(m.render()); !strings.Contains(s, "Qatlas Host führt die Firewall dieses Hosts nicht") || !strings.Contains(s, "Firewall deines Anbieters") || !strings.Contains(s, "Port ändern") {
		t.Fatalf("notes missing:\n%s", s)
	}
	send(m, "n", "ctrl+s", "y")
	if got := applyActions(f); !slices.Equal(got, []string{hostchange.ActionSSHPort + " 24680"}) {
		t.Fatalf("applied %q", got)
	}
}

func TestSSHPortWaitingShowsTheTimeAndTheWayAndConfirmsWithTheOverview(t *testing.T) {
	orders := []roothelper.OpenOrder{{ID: revertID, Made: testNow, At: testNow.Add(7 * time.Minute)}}
	m, f := sshPortModel(t, i18n.English, sshTrialJSON(`"22","40222"`, true, 0, revertID), orders)
	s := flat(m.render())
	for _, w := range []string{"change waits for confirmation", "Time left: 7 min left", "The move of SSH to port 40222 waits for your confirmation.",
		"Open a new SSH login through port 40222, start Qatlas Host there", "confirm port change (n)", "firewall of your provider"} {
		if !strings.Contains(s, w) {
			t.Errorf("page lacks %q:\n%s", w, s)
		}
	}
	if strings.Contains(s, "finish port change") {
		t.Errorf("the finish is offered before the confirmation:\n%s", s)
	}
	send(m, "n")
	if s := flat(m.render()); m.modal == nil || !strings.Contains(s, "qhost host confirm "+revertID) {
		t.Fatalf("no confirmation question:\n%s", s)
	}
	_ = f
}

func TestSSHPortFinishIsOfferedOnlyAfterTheConfirmationFromTheNewPort(t *testing.T) {
	// No order is left and the login came in on 40222: confirmed.
	m, f := sshPortModel(t, i18n.English, sshPortJSON(`"22","40222"`, true, 40222), nil)
	if s := flat(m.render()); !strings.Contains(s, "finish port change") || !strings.Contains(s, "The new port 40222 works and the change is confirmed.") {
		t.Fatalf("finish not offered:\n%s", s)
	}
	send(m, "n")
	s := flat(m.render())
	for _, w := range []string{"Finish moving SSH to port 40222", "closes the old port 22 in the firewall"} {
		if m.modal == nil || !strings.Contains(s, w) {
			t.Fatalf("question lacks %q:\n%s", w, s)
		}
	}
	send(m, "y")
	want := []string{hostchange.ActionSSHPortFinish + " 40222", hostchange.ActionFirewallClose + " 22 tcp"}
	if got := applyActions(f); !slices.Equal(got, want) {
		t.Fatalf("applied %q, want %q", got, want)
	}
}

func TestSSHPortFinishIsNotOfferedFromAnotherLoginOrWhileWaiting(t *testing.T) {
	m, _ := sshPortModel(t, i18n.English, sshPortJSON(`"22","40222"`, true, 0), nil)
	if s := flat(m.render()); strings.Contains(s, "finish port change") || !strings.Contains(s, "open Qatlas Host in an SSH login that came in on the new port") {
		t.Fatalf("finish offered from a login on no listed port:\n%s", s)
	}
	orders := []roothelper.OpenOrder{{ID: revertID, Made: testNow, At: testNow.Add(7 * time.Minute)}}
	m, _ = sshPortModel(t, i18n.English, sshTrialJSON(`"22","40222"`, true, 40222, revertID), orders)
	if s := flat(m.render()); strings.Contains(s, "finish port change") {
		t.Fatalf("finish offered while a change waits:\n%s", s)
	}
}

func TestSSHPortWaitsOnlyForTheChangeOfSSHPort(t *testing.T) {
	// Another change waits for its confirmation, the one of ssh.port was confirmed: the move goes on.
	orders := []roothelper.OpenOrder{{ID: revertID, Made: testNow, At: testNow.Add(7 * time.Minute)}}
	m, _ := sshPortModel(t, i18n.English, sshPortJSON(`"22","40222"`, true, 40222), orders)
	if s := flat(m.render()); !strings.Contains(s, "finish port change") || strings.Contains(s, "confirm port change") {
		t.Fatalf("another change counts as the one of the port:\n%s", s)
	}
	// The deadline of the change of ssh.port passed: the page names its port and asks for no confirmation.
	orders = []roothelper.OpenOrder{{ID: revertID, Made: testNow.Add(-11 * time.Minute), At: testNow.Add(-time.Minute)}}
	m, _ = sshPortModel(t, i18n.English, sshTrialJSON(`"22","40222"`, true, 0, revertID), orders)
	if s := flat(m.render()); !strings.Contains(s, "The move of SSH to port 40222 is being taken back.") {
		t.Fatalf("no late note with the port of the change:\n%s", s)
	}
	send(m, "n")
	if m.modal != nil {
		t.Fatalf("a confirmation is asked for a change that is being taken back:\n%s", flat(m.render()))
	}
	// Its order is gone, as after a confirmation: the change no longer waits.
	m, _ = sshPortModel(t, i18n.English, sshTrialJSON(`"22","40222"`, true, 40222, revertID), nil)
	if s := flat(m.render()); !strings.Contains(s, "finish port change") {
		t.Fatalf("the change still waits without its order:\n%s", s)
	}
}
