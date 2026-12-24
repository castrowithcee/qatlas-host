package hostchange

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// tkWorld is an invented host below a temporary root whose other firewall is described by its takeover, as package
// firewall would read it. It plays ufw, systemctl, nft and iptables: the commands change the files of ufw, the units
// and the parts of the other firewall that are there, and nothing else.
type tkWorld struct {
	root      string
	calls     []string
	stdins    map[string]string
	ufwActive bool
	units     map[string]string
	sshPorts  []int
	tk        hostfirewall.Takeover
	present   []hostfirewall.Removal
	failOn    string
	// ownNetwork plays a process in a network namespace of its own, as the root helper runs.
	ownNetwork bool
}

func (w *tkWorld) path(p string) string { return filepath.Join(w.root, p) }

func (w *tkWorld) read(_ context.Context, _ hostfirewall.Env, kind string) hostfirewall.Takeover {
	t := w.tk
	t.Kind = kind
	t.Remove = slices.Clone(w.present)
	return t
}

func (w *tkWorld) Run(_ context.Context, c Command) ([]byte, error) {
	d := c.Display()
	w.calls = append(w.calls, d)
	if len(c.Secret) > 0 && !c.Builtin {
		w.stdins[d] = string(c.Secret)
	}
	if d == w.failOn {
		return []byte("demo failure"), errors.New("exit status 1")
	}
	a := c.Argv
	switch {
	case c.Builtin:
		return nil, runFileStep(c, fileOps{chown: func(int, int, int) error { return nil }, chownLink: func(int, string, int, int) error { return nil }})
	case a[0] == "ufw" && a[1] == "allow":
		w.addUFWRule(a[2], a[4])
	case a[0] == "ufw":
		on := map[string]string{"enable": "yes", "disable": "no"}[a[2]]
		return nil, os.WriteFile(w.path("etc/ufw/ufw.conf"), []byte("ENABLED="+on+"\n"), 0o644)
	case a[0] == "systemctl":
		w.units[a[len(a)-1]] = map[string]string{"enable": "enabled", "disable": "disabled", "stop": w.units[a[len(a)-1]]}[a[1]]
		w.ufwActive = w.ufwActive || a[1] == "enable" && a[2] == "--now"
	default:
		w.runFirewall(a, string(c.Secret))
	}
	return nil, nil
}

// runFirewall plays nft and iptables on the parts of the other firewall.
func (w *tkWorld) runFirewall(a []string, stdin string) {
	switch {
	case a[0] == "nft" && a[1] == "-f":
		w.putBack(func(r hostfirewall.Removal) bool { return r.Restore == stdin })
	case a[0] == "nft":
		w.present = slices.DeleteFunc(w.present, func(r hostfirewall.Removal) bool {
			return a[1] == "flush chain "+r.Family+" "+r.Table+" "+r.Chain+"; delete chain "+r.Family+" "+r.Table+" "+r.Chain
		})
	case a[1] == "-D":
		w.present = slices.DeleteFunc(w.present, func(r hostfirewall.Removal) bool { return r.Program == a[0] && slices.Equal(r.Rule, a[3:]) })
	case a[1] == "-I":
		w.putBack(func(r hostfirewall.Removal) bool { return r.Program == a[0] && slices.Equal(r.Rule, a[4:]) })
	}
}

func (w *tkWorld) putBack(match func(hostfirewall.Removal) bool) {
	if i := slices.IndexFunc(w.tk.Remove, match); i >= 0 {
		w.present = append(w.present, w.tk.Remove[i])
	}
}

func (w *tkWorld) addUFWRule(spec, comment string) {
	a, _ := hostfirewall.ParseAllow(spec)
	port := strings.Replace(strings.TrimSuffix(spec, "/"+a.Protocol), "-", ":", 1)
	for _, f := range []string{"etc/ufw/user.rules", "etc/ufw/user6.rules"} {
		data, _ := os.ReadFile(w.path(f))
		data = append(data, "### tuple ### allow "+a.Protocol+" "+port+" 0.0.0.0/0 any 0.0.0.0/0 in comment="+hex.EncodeToString([]byte(comment))+"\n"...)
		_ = os.WriteFile(w.path(f), data, 0o640)
	}
}

func (w *tkWorld) host() TakeoverHost {
	return TakeoverHost{Read: w.read, SameNetwork: func() bool { return !w.ownNetwork }, FirewallHost: FirewallHost{
		Root: w.root,
		Env: hostfirewall.Env{FS: os.DirFS(w.root), IsRoot: func() bool { return true },
			Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
				switch {
				case args[0] == "is-active" && strings.HasPrefix(args[1], "ufw") && w.ufwActive:
					return []byte("active\n"), nil
				case args[0] == "is-enabled" && w.units[args[1]] != "":
					return []byte(w.units[args[1]] + "\n"), nil
				}
				return []byte("inactive\n"), errors.New("exit status 3")
			}},
		SSHPorts: func(context.Context) ([]int, error) { return w.sshPorts, nil },
	}}
}

const ufwRulesHead = "*filter\n:ufw-user-input - [0:0]\n### RULES ###\n"

func nftTakeover() hostfirewall.Takeover {
	return hostfirewall.Takeover{
		Allows:   []hostfirewall.Allow{{Protocol: "tcp", Low: 22, High: 22}, {Protocol: "tcp", Low: 6000, High: 6010}},
		Remove:   []hostfirewall.Removal{{Program: "nft", Family: "inet", Table: "filter", Chain: "input", Restore: "table inet filter { demo }\n"}},
		Policies: []hostfirewall.Policy{{Program: "iptables", Chain: "FORWARD", Target: "DROP"}},
		Sources:  hostfirewall.TakeoverSources{Nft: "table inet filter { demo }"},
	}
}

func newTakeoverFixture(t *testing.T, tk hostfirewall.Takeover) (*tkWorld, *Runner) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w := &tkWorld{root: filepath.Join(dir, "host"), stdins: map[string]string{}, ufwActive: true, sshPorts: []int{22}, tk: tk,
		present: slices.Clone(tk.Remove), units: map[string]string{"ufw.service": "enabled", "nftables.service": "enabled"}}
	for _, d := range []string{"etc/ufw", "etc/default"} {
		if err := os.MkdirAll(w.path(d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, content := range map[string]string{"etc/ufw/ufw.conf": "ENABLED=no\n", "etc/default/ufw": "IPV6=yes\n",
		"etc/ufw/user.rules": ufwRulesHead, "etc/ufw/user6.rules": ufwRulesHead} {
		if err := os.WriteFile(w.path(name), []byte(content), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	reg := NewRegistry()
	if err := RegisterFirewallTakeoverActions(reg, w.host()); err != nil {
		t.Fatal(err)
	}
	j, err := OpenJournal(filepath.Join(dir, "state", "journal"), os.Getuid())
	if err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	return w, &Runner{Registry: reg, Journal: j, Exec: w, SudoUID: 1000, Now: func() time.Time { clock = clock.Add(time.Second); return clock },
		OrderRevert: func(context.Context, string, time.Time, bool) error { return nil }}
}

var takeoverArgs = []string{"nftables", "22/tcp", "6000:6010/tcp"}

func TestTakeoverSetupTurnsUFWOnBesideTheOtherAndUndoesExactly(t *testing.T) {
	w, r := newTakeoverFixture(t, nftTakeover())
	res, err := r.Apply(t.Context(), ActionFirewallTakeoverSetup, takeoverArgs, nil)
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed {
		t.Fatalf("%+v %v", res.Entry, err)
	}
	sameList(t, "commands", w.calls, []string{"ufw allow 22/tcp comment 'taken over from nftables'",
		"ufw allow 6000:6010/tcp comment 'taken over from nftables'", "ufw --force enable"})
	if len(w.present) != 1 {
		t.Fatal("setup touched the other firewall")
	}
	stored, err := r.Journal.Get(res.Entry.ID)
	var st takeoverSetupState
	if err != nil || json.Unmarshal(stored.Previous, &st) != nil || st.Sources.Nft != "table inet filter { demo }" ||
		st.Units["nftables.service"].Enabled != "enabled" || len(st.Files) != 3 {
		t.Fatalf("journal lacks the previous state: %s %v", stored.Previous, err)
	}
	w.calls = nil
	if _, err := r.Undo(t.Context(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	sameList(t, "undo", w.calls, []string{"ufw --force disable", "[builtin] file-restore " + w.path("etc/ufw/user.rules") + " < <previous content>",
		"[builtin] file-restore " + w.path("etc/ufw/user6.rules") + " < <previous content>",
		"[builtin] file-restore " + w.path("etc/ufw/ufw.conf") + " < <previous content>", "iptables -P FORWARD DROP"})
	for name, want := range map[string]string{"etc/ufw/user.rules": ufwRulesHead, "etc/ufw/ufw.conf": "ENABLED=no\n"} {
		if got, _ := os.ReadFile(w.path(name)); string(got) != want {
			t.Errorf("%s after undo: %q", name, got)
		}
	}
}

func TestTakeoverSetupStartsUFWAtBootWhereItDoesNot(t *testing.T) {
	w, r := newTakeoverFixture(t, nftTakeover())
	w.units["ufw.service"], w.ufwActive = "disabled", false
	res, err := r.Apply(t.Context(), ActionFirewallTakeoverSetup, takeoverArgs, nil)
	if err != nil || res.Entry.Result != ResultApplied || w.calls[len(w.calls)-1] != "systemctl enable --now ufw.service" {
		t.Fatalf("%+v %v %q", res.Entry, err, w.calls)
	}
	w.calls = nil
	if _, err := r.Undo(t.Context(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(w.calls, "systemctl disable ufw.service") || !slices.Contains(w.calls, "systemctl stop ufw.service") {
		t.Errorf("undo %q", w.calls)
	}
}

func TestTakeoverSetupRefusesBeforeAnyChange(t *testing.T) {
	cases := map[string]struct {
		change func(w *tkWorld)
		args   []string
		want   string
	}{
		"ssh port not let in": {func(w *tkWorld) { w.sshPorts = []int{2222} }, takeoverArgs, "port 2222, the port of the SSH server"},
		"ssh port unknown":    {func(w *tkWorld) { w.sshPorts = nil }, takeoverArgs, "cannot read the port of the SSH server"},
		"rules changed":       {func(*tkWorld) {}, []string{"nftables", "22/tcp"}, "let in 22/tcp, 6000:6010/tcp now, not 22/tcp"},
		"unclear rule": {func(w *tkWorld) {
			w.tk.Rules = []hostfirewall.TakeoverRule{{Place: "nftables inet filter input", Existing: "jump demo", Unclear: "a jump"}}
		}, takeoverArgs, `without guessing: nftables inet filter input "jump demo": a jump`},
		"ufw on":           {func(w *tkWorld) { _ = os.WriteFile(w.path("etc/ufw/ufw.conf"), []byte("ENABLED=yes\n"), 0o644) }, takeoverArgs, "ufw is on already"},
		"ufw without ipv6": {func(w *tkWorld) { _ = os.WriteFile(w.path("etc/default/ufw"), []byte("IPV6=no\n"), 0o644) }, takeoverArgs, "IPV6"},
		"ufw empties every chain": {func(w *tkWorld) {
			_ = os.WriteFile(w.path("etc/default/ufw"), []byte("IPV6=yes\nMANAGE_BUILTINS=yes\n"), 0o644)
		}, takeoverArgs, "MANAGE_BUILTINS=yes"},
		"ufw with rules": {func(w *tkWorld) { w.addUFWRule("80/tcp", "demo") }, takeoverArgs, "ufw holds rules already"},
		"plesk leads": {func(w *tkWorld) {
			_ = os.MkdirAll(w.path("usr/local/psa/var/modules/firewall"), 0o755)
		}, takeoverArgs, "take it over as plesk"},
		"no plesk": {func(*tkWorld) {}, []string{"plesk", hostfirewall.TakeoverPanelWord, "22/tcp", "6000:6010/tcp"}, "Plesk does not lead"},
	}
	for name, c := range cases {
		w, r := newTakeoverFixture(t, nftTakeover())
		c.change(w)
		_, err := r.Apply(t.Context(), ActionFirewallTakeoverSetup, c.args, nil)
		var refused *RefusedError
		if !errors.As(err, &refused) || !strings.Contains(err.Error(), c.want) || len(w.calls) != 0 {
			t.Errorf("%s: %v, calls %q", name, err, w.calls)
		}
	}
}

func TestTakeoverArgumentsAreChecked(t *testing.T) {
	reg := NewRegistry()
	if err := RegisterFirewallTakeoverActions(reg, TakeoverHost{}); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{nil, {"nftables"}, {"firewalld", "22/tcp"}, {"plesk", "22/tcp"}, {"nftables", "22"}, {"nftables", "22/tcp", "22/tcp"}} {
		var arg *ArgumentError
		if _, err := reg.Preview(ActionFirewallTakeoverSetup, args); !errors.As(err, &arg) {
			t.Errorf("%q: %v", args, err)
		}
	}
	p, err := reg.Preview(ActionFirewallTakeoverSetup, []string{"plesk", hostfirewall.TakeoverPanelWord, "22/tcp"})
	if err != nil || !strings.Contains(p.Sentence, "Plesk leads this firewall now; after the takeover it no longer does") {
		t.Errorf("%v %q", err, p.Sentence)
	}
	if _, err := reg.Preview(ActionFirewallTakeoverOff, []string{"nftables", "22/tcp"}); err == nil {
		t.Error("ports accepted by the second step")
	}
	p, err = reg.Preview(ActionFirewallTakeoverOff, []string{"nftables"})
	if err != nil || !p.NeedsRevertAfter || CheckRevertAfter(p) == nil || !strings.Contains(displays(p.Commands)[0], "<family> <table> <chain>") {
		t.Fatalf("%+v %v", p, err)
	}
	if p.RevertAfter = 10 * time.Minute; CheckRevertAfter(p) != nil {
		t.Error("deadline refused")
	}
}

// setUpStep1 applies the setup so that ufw is on with the taken over rules.
func setUpStep1(t *testing.T, w *tkWorld, r *Runner, args []string) Entry {
	t.Helper()
	res, err := r.Apply(t.Context(), ActionFirewallTakeoverSetup, args, nil)
	if err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("setup: %+v %v", res.Entry, err)
	}
	w.calls = nil
	return res.Entry
}

func TestTakeoverOffNeedsADeadlineAndIsTakenBackAfterIt(t *testing.T) {
	w, r := newTakeoverFixture(t, nftTakeover())
	setup := setUpStep1(t, w, r, takeoverArgs)
	var arg *ArgumentError
	if _, err := r.Apply(t.Context(), ActionFirewallTakeoverOff, []string{"nftables"}, nil); !errors.As(err, &arg) || len(w.calls) != 0 {
		t.Fatalf("without a deadline: %v %q", err, w.calls)
	}
	r.RevertAfter = 10 * time.Minute
	res, err := r.Apply(t.Context(), ActionFirewallTakeoverOff, []string{"nftables"}, nil)
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.RevertAt.IsZero() || len(w.present) != 0 {
		t.Fatalf("%+v %v present %v", res.Entry, err, w.present)
	}
	sameList(t, "commands", w.calls, []string{"nft 'flush chain inet filter input; delete chain inet filter input'", "systemctl disable nftables.service"})
	r.RevertAfter = 0
	if _, err := r.Undo(t.Context(), setup.ID); err == nil || !strings.Contains(err.Error(), "take back step 2") {
		t.Fatalf("step 1 undone while the other firewall is off: %v", err)
	}
	takeBackAfterDeadline(t, w, r, res.Entry)
}

// takeBackAfterDeadline lets the deadline of the entry pass and takes the change back as the root helper does, which
// refuses in a network namespace of its own.
func takeBackAfterDeadline(t *testing.T, w *tkWorld, r *Runner, e Entry) {
	t.Helper()
	clock := e.RevertAt.Add(time.Minute)
	r.Now = func() time.Time { clock = clock.Add(time.Second); return clock }
	w.calls, w.ownNetwork = nil, true
	if _, err := r.RevertDue(t.Context(), e.ID); err == nil || !strings.Contains(err.Error(), "network namespace of its own") || len(w.calls) != 0 {
		t.Fatalf("taken back without the network of the host: %v %q", err, w.calls)
	}
	w.ownNetwork = false
	if _, err := r.RevertDue(t.Context(), e.ID); err != nil {
		t.Fatal(err)
	}
	sameList(t, "take back", w.calls, []string{"nft -f - < <the recorded chain inet filter input>", "systemctl enable nftables.service"})
	if w.stdins["nft -f - < <the recorded chain inet filter input>"] != "table inet filter { demo }\n" || len(w.present) != 1 || w.units["nftables.service"] != "enabled" {
		t.Errorf("not back: %v %v", w.present, w.units)
	}
}

func TestTakeoverOffRefusesWithoutStep1OrSSH(t *testing.T) {
	for name, c := range map[string]struct {
		change func(w *tkWorld, r *Runner)
		want   string
	}{
		"ufw off": {func(*tkWorld, *Runner) {}, "step 1 of the takeover is not set up"},
		"ufw lacks a port": {func(w *tkWorld, r *Runner) {
			setUpStep1(t, w, r, takeoverArgs)
			w.tk.Allows = append(w.tk.Allows, hostfirewall.Allow{Protocol: "udp", Low: 51820, High: 51820})
		}, "ufw does not let in 51820/udp"},
		"ssh port":     {func(w *tkWorld, r *Runner) { setUpStep1(t, w, r, takeoverArgs); w.sshPorts = []int{2222} }, "port 2222"},
		"nothing left": {func(w *tkWorld, r *Runner) { setUpStep1(t, w, r, takeoverArgs); w.present = nil }, "nothing of nftables is left"},
	} {
		w, r := newTakeoverFixture(t, nftTakeover())
		c.change(w, r)
		r.RevertAfter = 10 * time.Minute
		_, err := r.Apply(t.Context(), ActionFirewallTakeoverOff, []string{"nftables"}, nil)
		if err == nil || !strings.Contains(err.Error(), c.want) || len(w.calls) != 0 {
			t.Errorf("%s: %v %q", name, err, w.calls)
		}
	}
}

func TestTakeoverOffOfIptablesPutsTheRulesBackInPlace(t *testing.T) {
	tk := nftTakeover()
	tk.Remove = []hostfirewall.Removal{
		{Program: "iptables", Rule: []string{"-p", "tcp", "-m", "tcp", "--dport", "22", "-m", "comment", "--comment", "demo ssh", "-j", "ACCEPT"}, Position: 2},
		{Program: "ip6tables", Rule: []string{"-p", "tcp", "-m", "tcp", "--dport", "22", "-j", "ACCEPT"}, Position: 1},
	}
	w, r := newTakeoverFixture(t, tk)
	w.units["netfilter-persistent.service"] = "enabled"
	setUpStep1(t, w, r, []string{"iptables", "22/tcp", "6000:6010/tcp"})
	w.failOn = "ip6tables -D INPUT -p tcp -m tcp --dport 22 -j ACCEPT"
	r.RevertAfter = 10 * time.Minute
	res, err := r.Apply(t.Context(), ActionFirewallTakeoverOff, []string{"iptables"}, nil)
	if err != nil || res.Entry.Result != ResultRestored {
		t.Fatalf("%+v %v", res.Entry, err)
	}
	sameList(t, "commands and restore", w.calls, []string{"iptables -D INPUT -p tcp -m tcp --dport 22 -m comment --comment 'demo ssh' -j ACCEPT",
		"ip6tables -D INPUT -p tcp -m tcp --dport 22 -j ACCEPT",
		"iptables -I INPUT 2 -p tcp -m tcp --dport 22 -m comment --comment 'demo ssh' -j ACCEPT", "systemctl enable netfilter-persistent.service"})
	if len(w.present) != 2 {
		t.Errorf("present %v", w.present)
	}
}

func TestSameNetworkWithoutTheRightToReadTheNamespaceOfProcessOne(t *testing.T) {
	lo, eth := net.Interface{Name: "lo", Flags: net.FlagLoopback}, net.Interface{Name: "eth0"}
	links := func(self, init string, initErr error) func(string) (string, error) {
		return func(p string) (string, error) {
			if p == "/proc/1/ns/net" {
				return init, initErr
			}
			return self, nil
		}
	}
	ifs := func(l ...net.Interface) func() ([]net.Interface, error) {
		return func() ([]net.Interface, error) { return l, nil }
	}
	for name, tc := range map[string]struct {
		read func(string) (string, error)
		list func() ([]net.Interface, error)
		want bool
	}{
		"readable, same":            {links("net:[1]", "net:[1]", nil), ifs(), true},
		"readable, other":           {links("net:[1]", "net:[2]", nil), ifs(lo, eth), false},
		"denied, only the loopback": {links("net:[1]", "", fs.ErrPermission), ifs(lo), false},
		"denied, another interface": {links("net:[1]", "", fs.ErrPermission), ifs(lo, eth), true},
		"denied, no list":           {links("net:[1]", "", fs.ErrPermission), func() ([]net.Interface, error) { return nil, errors.New("x") }, false},
		"other error":               {links("net:[1]", "", fs.ErrNotExist), ifs(lo, eth), false},
	} {
		if got := sameNetwork(tc.read, tc.list); got != tc.want {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
}
