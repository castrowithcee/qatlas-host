package cli

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

func TestHostSSHShowsTheEffectiveValues(t *testing.T) {
	f := newChangeFixture(t, 0)
	j, err := hostchange.OpenJournal(f.dir, os.Getuid())
	if err != nil {
		t.Fatal(err)
	}
	// The newer change of ssh.port waits; the older one was confirmed, and another action's deadline does not count.
	at := time.Date(2030, 1, 2, 3, 0, 0, 0, time.UTC)
	for _, e := range []hostchange.Entry{
		{ID: "20300102T020000.000000Z-aaaaaa", Action: hostchange.ActionSSHPort, Args: []string{"21111"}, Result: hostchange.ResultApplied, RevertAt: at, ConfirmedAt: at},
		{ID: "20300102T021000.000000Z-bbbbbb", Action: hostchange.ActionSSHPort, Args: []string{"23456"}, Result: hostchange.ResultApplied, RevertAt: at},
		{ID: "20300102T022500.000000Z-dddddd", Action: hostchange.ActionSSHCloseExternal, Args: []string{"192.0.2.0/24"}, Result: hostchange.ResultApplied, RevertAt: at},
		{ID: "20300102T022000.000000Z-cccccc", Action: "user.add-key", Args: []string{"demo-user"}, Result: hostchange.ResultApplied, RevertAt: at},
	} {
		if err := j.Write(e); err != nil {
			t.Fatal(err)
		}
	}
	old, oldSuggest, oldLed, oldExternal := sshEffective, suggestSSHPort, sshLedFirewall, sshExternalState
	t.Cleanup(func() {
		sshEffective, suggestSSHPort, sshLedFirewall, sshExternalState = old, oldSuggest, oldLed, oldExternal
	})
	sshExternalState = func(context.Context) (hostchange.SSHExternal, string) {
		return hostchange.SSHExternalVPN, "192.0.2.0/24"
	}
	sshLedFirewall = func(context.Context) string { return "ufw" }
	sshEffective = func(context.Context) (hostadmin.SSHEffective, error) {
		return hostadmin.SSHEffective{PasswordAuthentication: "no", KbdInteractiveAuthentication: "no",
			PermitRootLogin: "no", PubkeyAuthentication: "yes", Ports: []int{22, 23456}}, nil
	}
	suggestSSHPort = func() (int, error) { return 17171, nil }
	code, out, errOut := run(t, "host", "ssh", "--output", "json")
	compact := strings.ReplaceAll(out, " ", "")
	for _, want := range []string{`"hardened":true`, `"ports":["22","23456"]`, `"port_changed":true`, `"suggested_port":17171`, `"ufw_leads":true`, `"firewall_leads":"ufw"`, `"login_port":0`,
		`"port_trial_id":"20300102T021000.000000Z-bbbbbb"`, `"port_trial":23456`,
		`"ssh_external":"vpn"`, `"vpn_network":"192.0.2.0/24"`, `"ssh_close_id":"20300102T022500.000000Z-dddddd"`} {
		if code != 0 || errOut != "" || !strings.Contains(compact, want) {
			t.Fatalf("code %d, stdout %q, stderr %q, want %s", code, out, errOut, want)
		}
	}
}

func TestHostSSHNeedsRoot(t *testing.T) {
	useHostFixture(t, 1000)
	if code, _, errOut := run(t, "host", "ssh"); code == 0 || !strings.Contains(errOut, "must run as root") {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
}
