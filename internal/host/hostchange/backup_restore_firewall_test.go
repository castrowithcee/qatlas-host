package hostchange

import (
	"context"
	"encoding/hex"
	"errors"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// ufwLine is a rule for everyone as ufw writes it into user.rules.
func ufwLine(action, proto, port, comment string) string {
	return "### tuple ### " + action + " " + proto + " " + port + " 0.0.0.0/0 any 0.0.0.0/0 in comment=" + hex.EncodeToString([]byte(comment)) + "\n"
}

// restoreFirewallFixture is a host whose firewall is of the kind and a snapshot of a server with ufw, or with the
// reasons that qhost keeps for firewalld when old is not ufw.
func restoreFirewallFixture(t *testing.T, kind, old string) (*fwWorld, *Runner, *restoreWorld) {
	t.Helper()
	snap := newRestoreWorld(t)
	var w *fwWorld
	var r *Runner
	if kind == fwFirewalld {
		w, r = newFirewalldFixture(t)
	} else {
		w, r = newReasonFixture(t, kind)
	}
	if err := RegisterFirewallRestoreAction(r.Registry, w.host()); err != nil {
		t.Fatal(err)
	}
	r.OrderRevert = func(context.Context, string, time.Time, bool) error { return nil }
	if old == fwUFW {
		snap.snapshot["/etc/ufw/ufw.conf"] = "ENABLED=yes\n"
		snap.snapshot["/etc/ufw/user.rules"] = ufwLine("allow", "tcp", "443", "web of the demo shop") +
			ufwLine("allow", "udp", "6000:6010", "it's the demo game") + ufwLine("allow", "tcp", "8080", "bad\x1b[2J text")
	} else {
		snap.snapshot[hostfirewall.ReasonsFile] = string(hostfirewall.ReasonsFileContent([]hostfirewall.PortReason{
			{Port: 443, Protocol: "tcp", Reason: "web of the demo shop"}}))
	}
	return w, r, snap
}

func restoreArgs(ports ...string) []string { return append([]string{"disk", "0123abcd"}, ports...) }

func applyRestore(t *testing.T, r *Runner, ports ...string) Entry {
	t.Helper()
	res, err := r.Apply(t.Context(), ActionBackupRestoreFirewall, restoreArgs(ports...), nil)
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed || !res.Entry.RevertOpen() {
		t.Fatalf("%+v %v", res.Entry, err)
	}
	return res.Entry
}

// takeBack lets the deadline of the entry pass and plays the root helper.
func takeBack(t *testing.T, r *Runner, e Entry) Result {
	t.Helper()
	r.Now = func() time.Time { return e.RevertAt.Add(time.Second) }
	res, err := r.RevertDue(t.Context(), e.ID)
	if err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("%+v %v", res.Entry, err)
	}
	return res
}

func readWorld(t *testing.T, w *fwWorld, p string) string {
	t.Helper()
	data, err := os.ReadFile(w.path(p))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestRestoreFirewallFromUFWToUFWAndBackAfterTheDeadline(t *testing.T) {
	w, r, _ := restoreFirewallFixture(t, fwUFW, fwUFW)
	before := readWorld(t, w, "etc/ufw/user.rules")
	e := applyRestore(t, r, "443/tcp", "6000:6010/udp", "8080/tcp")
	want := []string{"ufw allow 6000:6010/udp comment 'it’s the demo game'", "ufw allow 443/tcp comment 'web of the demo shop'",
		"ufw allow 8080/tcp comment 'open on the old server'"}
	if !slices.Equal(w.calls[:3], want) {
		t.Errorf("commands %q", w.calls)
	}
	if e.RevertAt.Sub(e.Time) < RestoreFirewallRevertAfter {
		t.Errorf("deadline %v for a change at %v", e.RevertAt, e.Time)
	}
	if got := w.list(t); len(got) != 3 || got[0].Reason != "web of the demo shop" || got[1].Port != 2222 {
		t.Errorf("list %+v", got)
	}
	// Nothing is done twice.
	if _, err := r.Apply(t.Context(), ActionBackupRestoreFirewall, restoreArgs("443/tcp"), nil); err == nil || !strings.Contains(err.Error(), "already open") {
		t.Errorf("second run: %v", err)
	}
	// A rule that somebody adds meanwhile stays.
	other := ufwLine("allow", "tcp", "9000", "added by hand")
	if err := os.WriteFile(w.path("etc/ufw/user.rules"), []byte(readWorld(t, w, "etc/ufw/user.rules")+other), 0o600); err != nil {
		t.Fatal(err)
	}
	takeBack(t, r, e)
	if got := readWorld(t, w, "etc/ufw/user.rules"); got != before+other {
		t.Errorf("rules after the deadline:\n%s", got)
	}
	if got := w.list(t); len(got) != 2 || got[0].Port != 2222 || got[1].Port != 9000 {
		t.Errorf("list after the deadline %+v", got)
	}
}

func TestRestoreFirewallToFirewalldAndBackAfterTheDeadline(t *testing.T) {
	for name, reasons := range map[string]string{
		"no reasons before": "",
		"reasons before":    string(hostfirewall.ReasonsFileContent([]hostfirewall.PortReason{{Port: 443, Protocol: "tcp", Reason: "kept from before"}, {Port: 2222, Protocol: "tcp", Reason: "SSH server"}})),
	} {
		w, r, _ := restoreFirewallFixture(t, fwFirewalld, fwUFW)
		if reasons != "" {
			if err := os.WriteFile(w.path(hostfirewall.ReasonsFile), []byte(reasons), 0o640); err != nil {
				t.Fatal(err)
			}
		}
		// 443 is open in the running firewall only, so only the other configuration is changed and taken back.
		w.firewalld.ports[layerRuntime] = append(w.firewalld.ports[layerRuntime], "443/tcp")
		before := map[string][]string{layerRuntime: slices.Clone(w.firewalld.ports[layerRuntime]), layerPermanent: slices.Clone(w.firewalld.ports[layerPermanent])}
		e := applyRestore(t, r, "443/tcp", "6000:6010/udp")
		want := []string{"firewall-cmd --zone=public --add-port=6000-6010/udp", "firewall-cmd --permanent --zone=public --add-port=6000-6010/udp",
			"firewall-cmd --permanent --zone=public --add-port=443/tcp"}
		if got := w.firewallCmds(); !slices.Equal(got, want) {
			t.Errorf("%s: commands %q", name, got)
		}
		if got := w.reasons(t); !slices.Contains(got, hostfirewall.PortReason{Port: 443, Protocol: "tcp", Reason: "web of the demo shop"}) {
			t.Errorf("%s: reasons %+v", name, got)
		}
		takeBack(t, r, e)
		for layer, ports := range before {
			if !slices.Equal(w.firewalld.ports[layer], ports) {
				t.Errorf("%s: %s after the deadline: %v", name, layer, w.firewalld.ports[layer])
			}
		}
		if got, err := os.ReadFile(w.path(hostfirewall.ReasonsFile)); string(got) != reasons || (reasons == "") != errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s: reasons after the deadline %q %v", name, got, err)
		}
	}
}

func TestRestoreFirewallFromFirewalldToUFW(t *testing.T) {
	w, r, _ := restoreFirewallFixture(t, fwUFW, fwFirewalld)
	applyRestore(t, r, "443/tcp", "8443/tcp")
	if want := []string{"ufw allow 443/tcp comment 'web of the demo shop'", "ufw allow 8443/tcp comment 'open on the old server'"}; !slices.Equal(w.calls[:2], want) {
		t.Errorf("commands %q", w.calls)
	}
}

func TestRestoreFirewallWritesTheRulesForContainers(t *testing.T) {
	w, r := newContainerFixture(t)
	newRestoreWorld(t)
	if err := RegisterFirewallRestoreAction(r.Registry, w.host()); err != nil {
		t.Fatal(err)
	}
	r.OrderRevert = func(context.Context, string, time.Time, bool) error { return nil }
	if res, err := r.Apply(t.Context(), ActionFirewallContainers, nil, nil); err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("%+v %v", res.Entry, err)
	}
	before := readWorld(t, w, "etc/ufw/after.rules")
	e := applyRestore(t, r, "443/tcp")
	if got := readWorld(t, w, "etc/ufw/after.rules"); got == before || !strings.Contains(got, "443") {
		t.Errorf("the rules for containers lack the port:\n%s", got)
	}
	takeBack(t, r, e)
	if got := readWorld(t, w, "etc/ufw/after.rules"); got != before {
		t.Errorf("the rules for containers after the deadline:\n%s", got)
	}
}

func TestRestoreFirewallTakesAFailedChangeBack(t *testing.T) {
	w, r, _ := restoreFirewallFixture(t, fwUFW, fwUFW)
	before := readWorld(t, w, "etc/ufw/user.rules")
	w.failWrite = true
	res, err := r.Apply(t.Context(), ActionBackupRestoreFirewall, restoreArgs("443/tcp", "8080/tcp"), nil)
	if err != nil || res.Entry.Result != ResultRestored || readWorld(t, w, "etc/ufw/user.rules") != before {
		t.Errorf("%+v %v", res.Entry, err)
	}
	w, r, _ = restoreFirewallFixture(t, fwFirewalld, fwUFW)
	w.firewalld.keepNothing = true
	res, err = r.Apply(t.Context(), ActionBackupRestoreFirewall, restoreArgs("443/tcp"), nil)
	if err != nil || res.Entry.Result != ResultRestored || res.Entry.RevertOpen() {
		t.Errorf("a firewall that keeps nothing: %+v %v", res.Entry, err)
	}
	if _, err := os.Stat(w.path(hostfirewall.ReasonsFile)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the reasons stay behind: %v", err)
	}
}

func TestRestoreFirewallNeedsAFirewallThatStands(t *testing.T) {
	w, r, _ := restoreFirewallFixture(t, "none", fwUFW)
	if err := os.WriteFile(w.path("etc/ufw/ufw.conf"), []byte("ENABLED=no\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Apply(t.Context(), ActionBackupRestoreFirewall, restoreArgs("443/tcp"), nil); err == nil || !strings.Contains(err.Error(), ActionFirewallEnable) {
		t.Errorf("without a firewall: %v", err)
	}
	w, r, _ = restoreFirewallFixture(t, fwUFW, fwUFW)
	now := r.Now()
	waiting := Entry{ID: "20300102T030405.000000Z-abcdef", Time: now, Action: ActionFirewallEnable, Result: ResultApplied, RevertAt: now.Add(time.Hour)}
	if err := r.Journal.Write(waiting); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Apply(t.Context(), ActionBackupRestoreFirewall, restoreArgs("443/tcp"), nil); err == nil || !strings.Contains(err.Error(), "host confirm "+waiting.ID) {
		t.Errorf("while the firewall waits for its confirmation: %v", err)
	}
	if len(w.calls) > 0 {
		t.Errorf("ran %v", w.calls)
	}
}

func TestRestoreFirewallKeepsSSHOpen(t *testing.T) {
	w, r, _ := restoreFirewallFixture(t, fwUFW, fwUFW)
	e := applyRestore(t, r, "443/tcp", "8080/tcp")
	w.sshErr = errors.New("demo: sshd does not answer")
	confirmed := e
	confirmed.ConfirmedAt = r.Now()
	if err := r.Journal.Write(confirmed); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Undo(t.Context(), e.ID); err == nil || !strings.Contains(err.Error(), "SSH server") {
		t.Errorf("an undo without the ports of SSH: %v", err)
	}
	// SSH moved to a port of the change, and only the change opens it.
	w.sshErr, w.sshPorts = nil, []int{443}
	res, err := r.Undo(t.Context(), e.ID)
	if err != nil || res.Entry.Result != ResultApplied || !strings.Contains(res.Warning, "443/tcp") {
		t.Fatalf("%+v %q %v", res.Entry, res.Warning, err)
	}
	if rules := readWorld(t, w, "etc/ufw/user.rules"); !strings.Contains(rules, " 443 ") || strings.Contains(rules, " 8080 ") || !strings.Contains(rules, " 2222 ") {
		t.Errorf("rules:\n%s", rules)
	}

	// The deadline takes back also while sshd does not answer: the state before let the admin in.
	w, r, _ = restoreFirewallFixture(t, fwUFW, fwUFW)
	e = applyRestore(t, r, "443/tcp")
	w.sshErr = errors.New("demo: sshd does not answer")
	takeBack(t, r, e)
	if rules := readWorld(t, w, "etc/ufw/user.rules"); strings.Contains(rules, " 443 ") || !strings.Contains(rules, " 2222 ") {
		t.Errorf("rules after the deadline:\n%s", rules)
	}
}

func oldOpenings(t *testing.T, ports ...string) []OldOpening {
	t.Helper()
	out := make([]OldOpening, len(ports))
	for i, p := range ports {
		a, ok := hostfirewall.ParseAllow(p)
		if !ok {
			t.Fatal(p)
		}
		out[i].Allow = a
	}
	return out
}

func TestRestoreFirewallChecksAgainstThisServer(t *testing.T) {
	type want struct {
		present, off bool
		problem      string
	}
	for name, tc := range map[string]struct {
		kind, rules string
		zone        []string
		openings    map[string]want
	}{
		"ufw": {kind: fwUFW, rules: ufwLine("deny", "tcp", "8443", "") + ufwLine("allow", "tcp", "80,443", ""), openings: map[string]want{
			"22/tcp": {off: true}, "2222/tcp": {present: true}, "443/tcp": {present: true}, "8443/tcp": {problem: "blocks 8443/tcp"},
			"8440:8450/tcp": {problem: "blocks 8443/tcp"}, "81/tcp": {}, "20:30/tcp": {off: true}}},
		"firewalld": {kind: fwFirewalld, zone: []string{"2222/tcp", "6000-6010/udp"}, openings: map[string]want{
			"22/tcp": {off: true}, "6005/udp": {present: true}, "6005:6020/udp": {problem: "firewalld would merge"}, "81/tcp": {},
			"9000:9010/tcp": {}, "9001/tcp": {off: true}}},
	} {
		w, _, _ := restoreFirewallFixture(t, tc.kind, fwUFW)
		w.firewalld.ports = map[string][]string{layerRuntime: tc.zone, layerPermanent: tc.zone}
		if tc.rules != "" {
			if err := os.WriteFile(w.path("etc/ufw/user.rules"), []byte(readWorld(t, w, "etc/ufw/user.rules")+tc.rules), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		openings := oldOpenings(t, slices.Collect(maps.Keys(tc.openings))...)
		got, err := w.host().checkRestore(t.Context(), OldFirewall{}, []int{22}, openings)
		if err != nil || len(got) != len(openings) {
			t.Fatalf("%s: %+v %v", name, got, err)
		}
		for _, c := range got {
			if x := tc.openings[c.ID]; c.Present != x.present || c.Off != x.off || (c.Problem == "") != (x.problem == "") || !strings.Contains(c.Problem, x.problem) {
				t.Errorf("%s: %s: %+v", name, c.ID, c)
			}
		}
	}
}

// A port of SSH here that is not open for everyone, such as behind a VPN, is never opened.
func TestRestoreFirewallNeverOpensSSH(t *testing.T) {
	w, r, _ := restoreFirewallFixture(t, fwUFW, fwUFW)
	w.sshPorts = []int{8022}
	got, err := w.host().checkRestore(t.Context(), OldFirewall{}, []int{22}, oldOpenings(t, "8022/tcp", "8000:8100/tcp"))
	if err != nil || got[0].Problem == "" || got[1].Problem == "" {
		t.Errorf("%+v %v", got, err)
	}
	if _, err := r.Apply(t.Context(), ActionBackupRestoreFirewall, restoreArgs("8022/tcp"), nil); err == nil || len(w.calls) > 0 {
		t.Errorf("the action opens it: %v %v", err, w.calls)
	}
}

func TestRestoreFirewallRefusesUnsafeValues(t *testing.T) {
	w, r, snap := restoreFirewallFixture(t, fwUFW, fwUFW)
	for _, port := range []string{"443", "443/tcp;reboot", "--force", "443/icmp", "0/tcp", "70000/tcp", "10:5/tcp", "443-445/tcp", "any", "", "0443/tcp", "443/tcp\n"} {
		if _, err := r.Registry.Preview(ActionBackupRestoreFirewall, restoreArgs(port)); err == nil {
			t.Errorf("%q accepted", port)
		}
	}
	for _, args := range [][]string{restoreArgs(), restoreArgs("443/tcp", "443/tcp"), {"disk", "../etc", "443/tcp"}} {
		if _, err := r.Registry.Preview(ActionBackupRestoreFirewall, args); err == nil {
			t.Errorf("%q accepted", args)
		}
	}
	// No comment of the old server reaches a command unless it is a plain reason.
	for _, comment := range []string{"--force", "a\nufw disable", strings.Repeat("x", MaxFirewallReason+1), "\u202egnp", "\xff\xfe"} {
		snap.snapshot["/etc/ufw/user.rules"] = ufwLine("allow", "tcp", "443", comment)
		snap.snapshot[hostfirewall.ReasonsFile] = "{ not json"
		old, err := ReadOldFirewall(t.Context(), "disk", "0123abcd")
		if a, _ := hostfirewall.ParseAllow("443/tcp"); err != nil || old.reason(fwUFW, a) != restoredReason {
			t.Errorf("%q: %q %v", comment, old.reason(fwUFW, a), err)
		}
	}
	if len(w.calls) > 0 {
		t.Errorf("ran %v", w.calls)
	}
	for name, st := range map[string]string{
		"port":     `{"firewall":"ufw","openings":[{"port":"443/tcp; reboot","reason":"x"}]}`,
		"zone":     `{"firewall":"firewalld","zone":"--panic-on","openings":[]}`,
		"layers":   `{"firewall":"firewalld","zone":"public","openings":[{"port":"443/tcp","reason":"x","layers":["other"]}]}`,
		"file":     `{"firewall":"ufw","openings":[],"list":{"path":"/etc/shadow","existed":false}}`,
		"firewall": `{"firewall":"nftables","openings":[]}`,
	} {
		if _, err := w.host().inverseOpenings([]byte(st)); err == nil {
			t.Errorf("recorded state with a bad %s accepted", name)
		}
	}
}
