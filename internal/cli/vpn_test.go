package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// useVPNFixture registers demo versions of the actions, so the commands run no real change, and an invented host.
func useVPNFixture(t *testing.T, wg bool, state string) *changeFixture {
	t.Helper()
	f := newChangeFixture(t, 0)
	reg := hostchange.NewRegistry()
	for _, id := range []string{hostchange.ActionRecipeInstall, hostchange.ActionVPNHubSetup, hostchange.ActionVPNHubRemove,
		hostchange.ActionVPNMemberInvite, hostchange.ActionVPNMemberAdd, hostchange.ActionVPNMemberRemove, hostchange.ActionVPNJoin, hostchange.ActionVPNTakeOver} {
		id := id
		if err := reg.Register(hostchange.Definition{ID: id, Plan: func(args []string, _ []byte) (hostchange.Plan, error) {
			return hostchange.Plan{Sentence: "Demo " + id + " " + strings.Join(args, " ") + ".", NotReversible: "demo",
				Commands: []hostchange.Command{{Argv: []string{"demo-" + id}}}}, nil
		}}); err != nil {
			t.Fatal(err)
		}
	}
	changeEnv.registry = func() *hostchange.Registry { return reg }
	path := filepath.Join(t.TempDir(), "vpn.json")
	if state != "" {
		if err := os.WriteFile(path, []byte(state), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	old := vpnEnv
	t.Cleanup(func() { vpnEnv = old })
	vpnEnv = vpnEnvironment{statePath: path, wireGuardInstalled: func() bool { return wg },
		hubFirewall: func(context.Context) error { return nil },
		unit:        func(context.Context) (string, error) { return "active", nil },
		interfaceUp: func() bool { return true },
		handshakes:  func(context.Context) map[string]int64 { return nil }}
	return f
}

func TestVPNHubSetupInstallsTheRecipeFirstAndShowsBothPlans(t *testing.T) {
	f := useVPNFixture(t, false, "")
	code, _, errOut := run(t, "vpn", "hub", "setup", "vpn.example.org")
	if code != 2 || !strings.Contains(errOut, "recipe.install wireguard") || !strings.Contains(errOut, "vpn.hub-setup vpn.example.org 10.99.0.0/24 51820") || len(f.w.calls) != 0 {
		t.Fatalf("preview: code %d, stderr %q, ran %v", code, errOut, f.w.calls)
	}
	code, _, errOut = run(t, "vpn", "hub", "setup", "vpn.example.org", "--port", "51999", "--confirm")
	if code != 0 || strings.Join(f.w.calls, ",") != "demo-recipe.install,demo-vpn.hub-setup" {
		t.Fatalf("code %d, stderr %q, ran %v", code, errOut, f.w.calls)
	}
}

func TestVPNHubSetupOnAHostWithoutUFWInstallsNothing(t *testing.T) {
	f := useVPNFixture(t, false, "")
	vpnEnv.hubFirewall = func(context.Context) error { return hostchange.Refusef("the hub needs firewalld") }
	for _, confirm := range [][]string{nil, {"--confirm"}} {
		code, _, errOut := run(t, append([]string{"vpn", "hub", "setup", "vpn.example.org"}, confirm...)...)
		if code == 0 || !strings.Contains(errOut, "the hub needs firewalld") || strings.Contains(errOut, "recipe.install") || len(f.w.calls) != 0 {
			t.Errorf("%v: code %d, stderr %q, ran %v", confirm, code, errOut, f.w.calls)
		}
	}
}

func TestVPNHubSetupWithWireGuardAndBadInput(t *testing.T) {
	f := useVPNFixture(t, true, "")
	if code, _, _ := run(t, "vpn", "hub", "setup", "vpn.example.org", "--confirm"); code != 0 || strings.Join(f.w.calls, ",") != "demo-vpn.hub-setup" {
		t.Fatalf("code %d, ran %v", code, f.w.calls)
	}
	if code, _, errOut := run(t, "vpn", "hub", "setup", "203.0.113.5", "--confirm"); code == 0 || !strings.Contains(errOut, "IP address") {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
}

func TestVPNHubShow(t *testing.T) {
	useVPNFixture(t, true, "")
	code, out, _ := run(t, "vpn", "hub", "show", "--output", "json")
	if code != 0 || decode(t, out)["hub"] != false {
		t.Fatalf("code %d, out %q", code, out)
	}
	useVPNFixture(t, true, `{"format":1,"hub":{"interface":"qhost0","dns_name":"vpn.example.org","network":"10.99.0.0/24","address":"10.99.0.1","port":51820}}`)
	code, out, _ = run(t, "vpn", "hub", "show", "--output", "json")
	m := decode(t, out)
	if code != 0 || m["dns_name"] != "vpn.example.org" || m["running"] != true || m["port"] != float64(51820) {
		t.Fatalf("code %d, out %q", code, out)
	}
}

func TestVPNHubRemovePreviewsAndRuns(t *testing.T) {
	f := useVPNFixture(t, true, "")
	if code, _, _ := run(t, "vpn", "hub", "remove"); code != 2 || len(f.w.calls) != 0 {
		t.Fatalf("code %d, ran %v", code, f.w.calls)
	}
	if code, _, _ := run(t, "vpn", "hub", "remove", "--confirm"); code != 0 || len(f.w.calls) != 1 {
		t.Fatalf("code %d, ran %v", code, f.w.calls)
	}
}
