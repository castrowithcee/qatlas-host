package cli

import (
	"context"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
)

func TestHostSSHShowsTheEffectiveValues(t *testing.T) {
	useHostFixture(t, 0)
	old, oldSuggest, oldUFW := sshEffective, suggestSSHPort, sshUFWLeads
	t.Cleanup(func() { sshEffective, suggestSSHPort, sshUFWLeads = old, oldSuggest, oldUFW })
	sshUFWLeads = func(context.Context) bool { return true }
	sshEffective = func(context.Context) (hostadmin.SSHEffective, error) {
		return hostadmin.SSHEffective{PasswordAuthentication: "no", KbdInteractiveAuthentication: "no",
			PermitRootLogin: "no", PubkeyAuthentication: "yes", Ports: []int{22, 23456}}, nil
	}
	suggestSSHPort = func() (int, error) { return 17171, nil }
	code, out, errOut := run(t, "host", "ssh", "--output", "json")
	compact := strings.ReplaceAll(out, " ", "")
	for _, want := range []string{`"hardened":true`, `"ports":["22","23456"]`, `"port_changed":true`, `"suggested_port":17171`, `"ufw_leads":true`, `"login_port":0`} {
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
