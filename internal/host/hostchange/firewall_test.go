package hostchange

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// fwWorld is an invented host below a temporary root. It runs the file steps for real and plays ufw: the commands
// it receives change user.rules the way ufw would, and only those commands, so no real firewall is touched.
type fwWorld struct {
	root      string
	calls     []string
	kind      string // "ufw", "firewalld", "none" or "plesk"
	sshPorts  []int
	sshErr    error
	ufwBroken bool // ufw commands fail
	failWrite bool // the next write of a file fails, once
	// containers plays iptables and Docker for the firewall for containers (firewall_containers_test.go).
	containers containerWorld
	// firewalld plays firewall-cmd while kind is "firewalld" (firewall_firewalld_test.go).
	firewalld firewalldWorld
	// table plays nft, systemd and Docker for the table of the firewall for containers (firewall_containers_table_test.go).
	table tableWorld
}

func (w *fwWorld) path(p string) string { return filepath.Join(w.root, p) }

func (w *fwWorld) Run(_ context.Context, c Command) ([]byte, error) {
	w.calls = append(w.calls, c.Display())
	if out, done, err := w.runContainers(c); done {
		return out, err
	}
	if done, err := w.runTable(c); done {
		return nil, err
	}
	if c.Argv[0] == hostfirewall.FirewallCmd {
		return w.firewalld.run(c.Argv[1:], true)
	}
	if c.Builtin && w.failWrite {
		w.failWrite = false
		return nil, errors.New("demo write failure")
	}
	if c.Builtin {
		return nil, runFileStep(c, fileOps{
			chown:     func(int, int, int) error { return nil },
			chownLink: func(int, string, int, int) error { return nil },
		})
	}
	if w.ufwBroken {
		return []byte("ERROR: demo failure"), errors.New("exit status 1")
	}
	rules := w.path("etc/ufw/user.rules")
	data, _ := os.ReadFile(rules)
	switch {
	case c.Argv[1] == "allow":
		spec := strings.Split(c.Argv[2], "/")
		line := fmt.Sprintf("### tuple ### allow %s %s 0.0.0.0/0 any 0.0.0.0/0 in", spec[1], spec[0])
		if len(c.Argv) == 5 {
			// ufw gives a rule that is there the new comment, or none for an empty one.
			data = dropUFWLine(data, line)
			if c.Argv[4] != "" {
				line += " comment=" + hex.EncodeToString([]byte(c.Argv[4]))
			}
		}
		data = addUFWLine(data, line)
	case c.Argv[1] == "--force" && c.Argv[2] == "delete":
		spec := strings.Split(c.Argv[4], "/")
		data = dropUFWLine(data, fmt.Sprintf("### tuple ### allow %s %s 0.0.0.0/0 any 0.0.0.0/0 in", spec[1], spec[0])) // ufw deletes the rule for everyone only
	}
	return nil, os.WriteFile(rules, data, 0o600)
}

// dropUFWLine removes the rule, whatever its comment.
func dropUFWLine(rules []byte, prefix string) []byte {
	var keep []string
	for _, l := range strings.Split(string(rules), "\n") {
		if l != "" && !strings.HasPrefix(l, prefix) {
			keep = append(keep, l)
		}
	}
	return []byte(strings.Join(keep, "\n") + "\n")
}

// addUFWLine adds a rule at the end; ufw skips one that is there.
func addUFWLine(rules []byte, line string) []byte {
	if strings.Contains("\n"+string(rules), "\n"+line+"\n") {
		return rules
	}
	return append(rules, line+"\n"...)
}

func (w *fwWorld) host() FirewallHost {
	return FirewallHost{
		Root: w.root,
		Env: hostfirewall.Env{
			FS:     os.DirFS(w.root),
			IsRoot: func() bool { return true },
			Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
				if out, ok := w.containers.read(name, args); ok {
					return out, nil
				}
				if out, ok, err := w.table.read(name, args); ok {
					return out, err
				}
				if name == "systemctl" && args[1] == w.kind && (w.kind == "ufw" || w.kind == "firewalld") {
					return []byte("active\n"), nil
				}
				if name == hostfirewall.FirewallCmd && w.kind == "firewalld" {
					return w.firewalld.run(args, false)
				}
				return []byte("inactive\n"), errors.New("exit status 3")
			},
		},
		SSHPorts: func(context.Context) ([]int, error) { return w.sshPorts, w.sshErr },
	}
}

func newFirewallFixture(t *testing.T, kind string) (*fwWorld, *Runner) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w := &fwWorld{root: filepath.Join(dir, "host"), kind: kind, sshPorts: []int{2222}}
	for _, d := range []string{"etc/ufw", "etc/qhost-deploy"} {
		if err := os.MkdirAll(w.path(d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{
		"etc/ufw/ufw.conf":   "ENABLED=yes\n",
		"etc/ufw/user.rules": "### tuple ### allow tcp 2222 0.0.0.0/0 any 0.0.0.0/0 in comment=" + hex.EncodeToString([]byte("demo ssh")) + "\n",
	}
	for name, content := range files {
		if err := os.WriteFile(w.path(name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	reg := NewRegistry()
	if err := RegisterFirewallActions(reg, w.host()); err != nil {
		t.Fatal(err)
	}
	j, err := OpenJournal(filepath.Join(dir, "state", "journal"), os.Getuid())
	if err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	return w, &Runner{Registry: reg, Journal: j, Exec: w, SudoUID: 1000,
		Now: func() time.Time { clock = clock.Add(time.Second); return clock }}
}

func (w *fwWorld) list(t *testing.T) []hostfirewall.OpenPort {
	t.Helper()
	ports, ok, err := hostfirewall.ReadPortsFile(w.path(hostfirewall.PortsFile))
	if err != nil || !ok {
		t.Fatalf("ports file: ok=%v err=%v", ok, err)
	}
	return ports
}

func TestFirewallOpenCommandsAndList(t *testing.T) {
	w, r := newFirewallFixture(t, "ufw")
	res, err := r.Apply(t.Context(), ActionFirewallOpen, []string{"8080", "tcp", "web server of the demo shop"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed || !res.Entry.Reversible {
		t.Fatalf("%+v", res.Entry)
	}
	if got, want := w.calls[0], "ufw allow 8080/tcp comment 'web server of the demo shop'"; got != want {
		t.Errorf("command %q, want %q", got, want)
	}
	if got := w.list(t); len(got) != 2 || got[1] != (hostfirewall.OpenPort{Port: 8080, Protocol: "tcp", Reason: "web server of the demo shop"}) {
		t.Errorf("list %+v", got)
	}
	info, err := os.Stat(w.path(hostfirewall.PortsFile))
	if err != nil || info.Mode().Perm() != 0o644 {
		t.Errorf("the list must be mode 0644: %v %v", info, err)
	}
	body, _ := os.ReadFile(w.path(hostfirewall.PortsFile))
	if !strings.Contains(string(body), `"format": 2`) {
		t.Errorf("no format number:\n%s", body)
	}
}

func TestFirewallOpenRefusesWithoutAReasonAndUnsafeText(t *testing.T) {
	w, r := newFirewallFixture(t, "ufw")
	for name, args := range map[string][]string{
		"no reason":      {"8080", "tcp"},
		"empty reason":   {"8080", "tcp", ""},
		"blank reason":   {"8080", "tcp", "  \t "},
		"line break":     {"8080", "tcp", "demo\nufw allow 22"},
		"tab":            {"8080", "tcp", "demo\tshop"},
		"dash":           {"8080", "tcp", "--force"},
		"too long":       {"8080", "tcp", strings.Repeat("x", MaxFirewallReason+1)},
		"bad utf8":       {"8080", "tcp", "demo\xff"},
		"bad port":       {"0", "tcp", "demo"},
		"zero padded":    {"080", "tcp", "demo"},
		"high port":      {"65536", "tcp", "demo"},
		"text as port":   {"http", "tcp", "demo"},
		"bad protocol":   {"8080", "icmp", "demo"},
		"too many words": {"8080", "tcp", "demo", "extra"},
	} {
		var ae *ArgumentError
		if _, err := r.Apply(t.Context(), ActionFirewallOpen, args, nil); !errors.As(err, &ae) {
			t.Errorf("%s: got %v, want an argument error", name, err)
		}
	}
	if len(w.calls) != 0 {
		t.Errorf("nothing may run: %v", w.calls)
	}
}

func TestFirewallReasonIsOneArgumentNotAShellLine(t *testing.T) {
	_, r := newFirewallFixture(t, "ufw")
	plan, err := r.Registry.Preview(ActionFirewallOpen, []string{"8080", "tcp", "it's a demo; ufw allow 22"})
	if err != nil {
		t.Fatal(err)
	}
	argv := plan.Commands[0].Argv
	if len(argv) != 5 || argv[4] != "it's a demo; ufw allow 22" {
		t.Errorf("argv %q", argv)
	}
}

func TestFirewallCloseDeletesTheRuleAndKeepsTheSSHPort(t *testing.T) {
	w, r := newFirewallFixture(t, "ufw")
	if _, err := r.Apply(t.Context(), ActionFirewallOpen, []string{"8080", "tcp", "demo shop"}, nil); err != nil {
		t.Fatal(err)
	}
	w.calls = nil
	res, err := r.Apply(t.Context(), ActionFirewallClose, []string{"8080", "tcp"}, nil)
	if err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("%v %+v", err, res.Entry)
	}
	if got, want := w.calls[0], "ufw --force delete allow 8080/tcp"; got != want {
		t.Errorf("command %q, want %q", got, want)
	}
	if got := w.list(t); len(got) != 1 || got[0].Port != 2222 {
		t.Errorf("list %+v", got)
	}
	w.calls = nil
	_, err = r.Apply(t.Context(), ActionFirewallClose, []string{"2222", "tcp"}, nil)
	var ref *RefusedError
	if !errors.As(err, &ref) || !strings.Contains(ref.Msg, "SSH") {
		t.Fatalf("got %v, want a refusal that names SSH", err)
	}
	if len(w.calls) != 0 {
		t.Errorf("nothing may run: %v", w.calls)
	}
}

func TestFirewallCloseRefusesWhenTheSSHPortIsUnknown(t *testing.T) {
	w, r := newFirewallFixture(t, "ufw")
	w.sshErr = errors.New("sshd not found")
	var ref *RefusedError
	if _, err := r.Apply(t.Context(), ActionFirewallClose, []string{"2222", "tcp"}, nil); !errors.As(err, &ref) {
		t.Fatalf("got %v, want a refusal", err)
	}
}

func TestFirewallRefusals(t *testing.T) {
	for name, tc := range map[string]struct {
		kind   string
		action string
		args   []string
		want   string
	}{
		"no firewall":       {"none", ActionFirewallOpen, []string{"8080", "tcp", "demo"}, "ufw is not turned on"},
		"foreign firewall":  {"plesk", ActionFirewallOpen, []string{"8080", "tcp", "demo"}, "another tool"},
		"already open":      {"ufw", ActionFirewallOpen, []string{"2222", "tcp", "demo"}, "already open"},
		"nothing to close":  {"ufw", ActionFirewallClose, []string{"9999", "tcp"}, "nothing to close"},
		"other protocol":    {"ufw", ActionFirewallClose, []string{"2222", "udp"}, "nothing to close"},
		"close with no ufw": {"none", ActionFirewallClose, []string{"2222", "tcp"}, "ufw is not turned on"},
	} {
		t.Run(name, func(t *testing.T) {
			w, r := newFirewallFixture(t, tc.kind)
			if tc.kind == "plesk" {
				w.kind = "ufw"
				if err := os.MkdirAll(w.path("usr/local/psa"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.MkdirAll(w.path("opt/psa/var/modules/firewall"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			var ref *RefusedError
			_, err := r.Apply(t.Context(), tc.action, tc.args, nil)
			if !errors.As(err, &ref) || !strings.Contains(ref.Msg, tc.want) {
				t.Fatalf("got %v, want a refusal with %q", err, tc.want)
			}
			if len(w.calls) != 0 {
				t.Errorf("nothing may run: %v", w.calls)
			}
		})
	}
}

func TestFirewallRefusesWithoutTheConfigFolder(t *testing.T) {
	w, r := newFirewallFixture(t, "ufw")
	if err := os.Remove(w.path("etc/qhost-deploy")); err != nil {
		t.Fatal(err)
	}
	var ref *RefusedError
	if _, err := r.Apply(t.Context(), ActionFirewallOpen, []string{"8080", "tcp", "demo"}, nil); !errors.As(err, &ref) {
		t.Fatalf("got %v", err)
	}
}

func TestFirewallUndoOfOpenClosesAndRewritesTheList(t *testing.T) {
	w, r := newFirewallFixture(t, "ufw")
	res, err := r.Apply(t.Context(), ActionFirewallOpen, []string{"8080", "tcp", "demo shop"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	// A later change that the undo must not erase from the list.
	if _, err := r.Apply(t.Context(), ActionFirewallOpen, []string{"9090", "udp", "demo metrics"}, nil); err != nil {
		t.Fatal(err)
	}
	w.calls = nil
	u, err := r.Undo(t.Context(), res.Entry.ID)
	if err != nil || u.Entry.Result != ResultApplied {
		t.Fatalf("undo: %v %+v", err, u.Entry)
	}
	if w.calls[0] != "ufw --force delete allow 8080/tcp" {
		t.Errorf("calls %v", w.calls)
	}
	got := w.list(t)
	if len(got) != 2 || got[0].Port != 2222 || got[1].Port != 9090 {
		t.Errorf("list %+v", got)
	}
}

func TestFirewallFailedUndoReportsAndChangesNothingElse(t *testing.T) {
	for _, action := range []string{ActionFirewallOpen, ActionFirewallClose} {
		w, r := newFirewallFixture(t, "ufw")
		args := []string{"8080", "tcp", "demo shop"}
		if action == ActionFirewallClose {
			if _, err := r.Apply(t.Context(), ActionFirewallOpen, args, nil); err != nil {
				t.Fatal(err)
			}
			args = args[:2]
		}
		res, err := r.Apply(t.Context(), action, args, nil)
		if err != nil {
			t.Fatal(err)
		}
		entry := res.Entry.ID
		w.failWrite = true
		list, _ := os.ReadFile(w.path(hostfirewall.PortsFile))
		w.calls = nil
		u, err := r.Undo(t.Context(), entry)
		if err != nil || u.Entry.Result != ResultFailed || u.Entry.Restored {
			t.Fatalf("%s: %v result %q restored %v error %q", action, err, u.Entry.Result, u.Entry.Restored, u.Entry.Error)
		}
		if got, _ := os.ReadFile(w.path(hostfirewall.PortsFile)); string(got) != string(list) {
			t.Errorf("%s: the list changed:\n%s\nwas\n%s", action, got, list)
		}
		if len(w.calls) != 2 {
			t.Errorf("%s: calls after the failed write: %v", action, w.calls)
		}
	}
}

func TestFirewallUndoOfCloseOpensWithTheSameReason(t *testing.T) {
	w, r := newFirewallFixture(t, "ufw")
	if _, err := r.Apply(t.Context(), ActionFirewallOpen, []string{"8080", "tcp", "demo shop"}, nil); err != nil {
		t.Fatal(err)
	}
	res, err := r.Apply(t.Context(), ActionFirewallClose, []string{"8080", "tcp"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	w.calls = nil
	if u, err := r.Undo(t.Context(), res.Entry.ID); err != nil || u.Entry.Result != ResultApplied {
		t.Fatalf("undo: %v %+v", err, u.Entry)
	}
	if w.calls[0] != "ufw allow 8080/tcp comment 'demo shop'" {
		t.Errorf("calls %v", w.calls)
	}
	if got := w.list(t); len(got) != 2 || got[1].Reason != "demo shop" {
		t.Errorf("list %+v", got)
	}
}

func TestFirewallFailedCommandChangesNothing(t *testing.T) {
	w, r := newFirewallFixture(t, "ufw")
	w.ufwBroken = true
	res, err := r.Apply(t.Context(), ActionFirewallOpen, []string{"8080", "tcp", "demo"}, nil)
	if err != nil || res.Entry.Result != ResultFailed {
		t.Fatalf("%v %+v", err, res.Entry)
	}
	if _, statErr := os.Stat(w.path(hostfirewall.PortsFile)); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("the list must not exist: %v", statErr)
	}
}

func TestFirewallFailedCheckRestoresRuleAndList(t *testing.T) {
	w, r := newFirewallFixture(t, "ufw")
	// ufw accepts the command but keeps no rule, as when another tool reverts it: the check fails.
	r.Exec = keepNoRule{w}
	res, err := r.Apply(t.Context(), ActionFirewallOpen, []string{"8080", "tcp", "demo"}, nil)
	if err != nil || res.Entry.Result != ResultRestored {
		t.Fatalf("%v %+v", err, res.Entry)
	}
	if _, statErr := os.Stat(w.path(hostfirewall.PortsFile)); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("the list must be removed again: %v", statErr)
	}
	if !slices.Contains(w.calls, "ufw --force delete allow 8080/tcp") {
		t.Errorf("the restore must close the port: %v", w.calls)
	}
}

func TestFirewallListFileFormatNumber(t *testing.T) {
	w, r := newFirewallFixture(t, "ufw")
	if _, ok, err := hostfirewall.ReadPortsFile(w.path(hostfirewall.PortsFile)); ok || err != nil {
		t.Fatalf("a missing file is no list: ok=%v err=%v", ok, err)
	}
	if _, err := r.Apply(t.Context(), ActionFirewallOpen, []string{"8080", "tcp", "demo"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(w.path(hostfirewall.PortsFile), []byte(`{"format": 3, "ports": []}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := hostfirewall.ReadPortsFile(w.path(hostfirewall.PortsFile)); !errors.Is(err, formatnum.ErrFormat) {
		t.Errorf("got %v, want a format number refusal", err)
	}
	var ref *RefusedError
	if _, err := r.Apply(t.Context(), ActionFirewallOpen, []string{"9090", "tcp", "demo"}, nil); !errors.As(err, &ref) {
		t.Errorf("a list of an unknown format must not be overwritten: %v", err)
	}
	if body, _ := os.ReadFile(w.path(hostfirewall.PortsFile)); !strings.Contains(string(body), `"format": 3`) {
		t.Errorf("the list was changed:\n%s", body)
	}
}

// keepNoRule plays ufw that accepts a command and keeps no rule.
type keepNoRule struct{ w *fwWorld }

func (k keepNoRule) Run(ctx context.Context, c Command) ([]byte, error) {
	if !c.Builtin {
		k.w.calls = append(k.w.calls, c.Display())
		return nil, nil
	}
	return k.w.Run(ctx, c)
}
