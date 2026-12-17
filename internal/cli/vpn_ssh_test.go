package cli

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

const sshHubState = `{"format":1,"hub":{"interface":"qhost0","dns_name":"vpn.example.org","network":"10.99.0.0/24","address":"10.99.0.1","port":51820}}`

// useSSHFixture is the fixture of the VPN commands with the real plans of the SSH actions, which are only shown here.
func useSSHFixture(t *testing.T, state string) *changeFixture {
	t.Helper()
	f := useVPNFixture(t, true, state)
	changeEnv.registry = func() *hostchange.Registry { return hostchange.DefaultWithFirewall(hostchange.FirewallHost{}) }
	return f
}

func TestVPNSSHClosePreviewsTheConsequencesAndTheDeadline(t *testing.T) {
	f := useSSHFixture(t, sshHubState)
	code, _, errOut := run(t, "vpn", "ssh", "close")
	for _, want := range []string{"console of your provider", "qhost host confirm", "ufw allow from 10.99.0.0/24 to any port SSH_PORT proto tcp comment 'SSH from the VPN only'",
		"ufw --force delete allow SSH_PORT/tcp", "within 10m0s, the root helper takes the change back"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("the preview lacks %q:\n%s", want, errOut)
		}
	}
	if code != 2 || len(f.w.calls) != 0 {
		t.Fatalf("code %d, ran %v", code, f.w.calls)
	}
	if code, _, errOut := run(t, "vpn", "ssh", "close", "--revert-after", "20m"); code != 2 || !strings.Contains(errOut, "within 20m0s") {
		t.Errorf("own deadline: code %d, %s", code, errOut)
	}
	if code, _, errOut := run(t, "vpn", "ssh", "close", "--revert-after", "5s", "--confirm"); code != 2 || !strings.Contains(errOut, "between") || len(f.w.calls) != 0 {
		t.Errorf("a deadline that is too short: code %d, %s", code, errOut)
	}
}

func TestVPNSSHCloseNeedsTheVPN(t *testing.T) {
	f := useSSHFixture(t, "")
	code, _, errOut := run(t, "vpn", "ssh", "close", "--confirm")
	if code == 0 || !strings.Contains(errOut, "neither the hub nor a member") || len(f.w.calls) != 0 {
		t.Fatalf("code %d, err %q, ran %v", code, errOut, f.w.calls)
	}
}

func TestVPNSSHOpenNeedsNoDeadline(t *testing.T) {
	f := useSSHFixture(t, sshHubState)
	code, _, errOut := run(t, "vpn", "ssh", "open")
	if code != 2 || !strings.Contains(errOut, "ufw allow SSH_PORT/tcp comment 'SSH server'") ||
		!strings.Contains(errOut, "delete allow from 10.99.0.0/24 to any port SSH_PORT proto tcp") || strings.Contains(errOut, "takes the change back") || len(f.w.calls) != 0 {
		t.Fatalf("code %d, err %q, ran %v", code, errOut, f.w.calls)
	}
}

func TestVPNSSHOpenWithoutVPNNeedsTheNetwork(t *testing.T) {
	useSSHFixture(t, "")
	if code, _, errOut := run(t, "vpn", "ssh", "open"); code == 0 || !strings.Contains(errOut, "--network") {
		t.Errorf("code %d, err %q", code, errOut)
	}
	if code, _, errOut := run(t, "vpn", "ssh", "open", "--network", "10.99.0.0/24"); code != 2 || !strings.Contains(errOut, "delete allow from 10.99.0.0/24") {
		t.Errorf("code %d, err %q", code, errOut)
	}
}
