package cli

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/hostdescription"
	"github.com/castrowithcee/qatlas-host/internal/security/firewall"
)

// useRestoreFirewall gives the command a snapshot of an old server and a demo of the action. The new server has every port
// open once open is set.
func useRestoreFirewall(t *testing.T, open *bool) *changeFixture {
	t.Helper()
	f := newChangeFixture(t, 0)
	changeEnv.unitDir = t.TempDir()
	reg := changeEnv.registry()
	if err := reg.Register(hostchange.Definition{ID: hostchange.ActionBackupRestoreFirewall,
		Plan: func(args []string, _ []byte) (hostchange.Plan, error) {
			return hostchange.Plan{Sentence: "Open the demo ports.", RevertAfter: hostchange.RestoreFirewallRevertAfter,
				Commands: []hostchange.Command{{Argv: []string{"demo-set", strings.Join(args[2:], ","), "alpha"}}}}, nil
		},
		Inverse: func(json.RawMessage) (hostchange.Plan, error) { return hostchange.Plan{Sentence: "Close them."}, nil }}); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(hostdescription.Description{Format: 1, Network: hostdescription.Network{Firewall: &hostdescription.Firewall{Tool: "nftables",
		Rules: &firewall.RuleList{IPv4: &firewall.FamilyRules{Default: "block", Rules: []firewall.Rule{
			{Action: "allow", Protocol: "tcp", Ports: []string{"22", "443", "8080"}}, {Action: "block", Protocol: "udp", Ports: []string{"53"}}}}}}}})
	if err != nil {
		t.Fatal(err)
	}
	useCompare(t, hostchange.SnapshotRecord{Description: data}, nil)
	oldOld, oldCheck := restoreOldFirewall, restoreFirewall
	t.Cleanup(func() { restoreOldFirewall, restoreFirewall = oldOld, oldCheck })
	restoreOldFirewall = func(context.Context, string, string) (hostchange.OldFirewall, error) {
		return hostchange.OldFirewall{}, nil
	}
	restoreFirewall = func(_ context.Context, _ hostchange.OldFirewall, _ []int, openings []hostchange.OldOpening) ([]hostchange.RestoreCheck, error) {
		var out []hostchange.RestoreCheck
		for _, o := range openings {
			out = append(out, hostchange.RestoreCheck{ID: o.String(), Kind: hostchange.RestoreGroupOpening, Off: o.Low == 22, Present: *open && o.Low != 22})
		}
		return out, nil
	}
	return f
}

func TestBackupRestoreFirewallListsConfirmsAndNamesTheDeadline(t *testing.T) {
	open := false
	f := useRestoreFirewall(t, &open)
	args := []string{"backup", "restore-firewall", "disk", "0123abcd", "--output", "json"}
	code, stdout, stderr := run(t, append(args, "--revert-after", "5m")...)
	for _, want := range []string{"443/tcp", "add it with --add 22/tcp", "it blocks, and this step only opens ports"} {
		if code != 2 || !strings.Contains(stdout, want) {
			t.Errorf("code %d, stdout lacks %q: %q", code, want, stdout)
		}
	}
	if !strings.Contains(stderr, "within 5m0s") || len(f.w.calls) != 0 {
		t.Errorf("preview: stderr %q, ran %v", stderr, f.w.calls)
	}
	code, stdout, stderr = run(t, append(args, "--skip", "8080/tcp", "--confirm")...)
	if code != 0 || len(f.w.calls) == 0 || f.w.calls[0] != "demo-set 443/tcp alpha" ||
		!strings.Contains(stdout, hostchange.RestoreApplied) || !strings.Contains(stderr, "sudo qhost host confirm ") {
		t.Errorf("code %d, ran %v, stdout %q, stderr %q", code, f.w.calls, stdout, stderr)
	}
	open, f.w.calls = true, nil
	if code, stdout, stderr = run(t, append(args, "--confirm")...); code != 0 || len(f.w.calls) != 0 || !strings.Contains(stdout, hostchange.RestorePresent) {
		t.Errorf("second run: code %d, ran %v, stdout %q, stderr %q", code, f.w.calls, stdout, stderr)
	}
}
