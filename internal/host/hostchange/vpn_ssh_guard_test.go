package hostchange

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// TestVPNTakeDownIsRefusedWhileSSHIsOpenOnlyThroughTheVPN checks the removal of the hub and the undo of every change that
// sets the VPN up: refused while SSH is open only through the VPN, allowed once SSH is open for everyone.
func TestVPNTakeDownIsRefusedWhileSSHIsOpenOnlyThroughTheVPN(t *testing.T) {
	f := newSSHExtFixture(t)
	h := VPNHost{Firewall: f.w.host()}
	reg := NewRegistry()
	if err := RegisterVPNActions(reg, h); err != nil {
		t.Fatal(err)
	}
	f.apply(t, ActionSSHCloseExternal)
	takeDown := func() map[string]error {
		got := map[string]error{}
		def, _ := reg.Lookup(ActionVPNHubRemove)
		plan, err := def.Plan(nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, got[ActionVPNHubRemove] = plan.Capture(t.Context())
		for _, id := range []string{ActionVPNHubSetup, ActionVPNJoin, ActionVPNTakeOver, ActionVPNHubImport} {
			def, _ := reg.Lookup(id)
			plan, err := def.Inverse(json.RawMessage(`{"parts":[]}`))
			if err != nil {
				t.Fatal(err)
			}
			_, got[id] = plan.Capture(t.Context())
		}
		return got
	}
	for id, err := range takeDown() {
		if err == nil || !strings.Contains(err.Error(), "sudo qhost vpn ssh open") {
			t.Errorf("%s with SSH open only through the VPN: %v", id, err)
		}
	}
	f.apply(t, ActionSSHOpenExternal)
	if err := h.refuseWhileSSHViaVPN(t.Context()); err != nil {
		t.Errorf("SSH open for everyone: %v", err)
	}
}

func TestSSHExternalStateFindsTheRuleWithoutTheVPN(t *testing.T) {
	f := newSSHExtFixture(t)
	h := VPNHost{Firewall: f.w.host()}
	f.apply(t, ActionSSHCloseExternal)
	if err := os.Remove(f.w.path("etc/qhost/vpn.json")); err != nil {
		t.Fatal(err)
	}
	if got, network := h.SSHExternalState(t.Context()); got != SSHExternalVPN || network != vpnNet {
		t.Fatalf("closed host without a VPN: %q %q", got, network)
	}
}
