package hostchange

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// enableWorld plays a Debian host without a firewall, apt and the commands of ufw that the action runs, below a
// temporary root. Nothing real is touched.
type enableWorld struct {
	*fwWorld
	installed bool // the package ufw is installed
	on        bool // ufw is turned on
	started   bool // the unit of ufw was started
	unit      string
	iptables  string // answer of iptables -S INPUT
	orders    []time.Duration
}

const (
	demoOSRelease = "ID=debian\n"
	demoDpkg      = "Package: ufw\nStatus: install ok installed\n\n"
)

func (w *enableWorld) Run(ctx context.Context, c Command) ([]byte, error) {
	if c.Builtin {
		return w.fwWorld.Run(ctx, c)
	}
	line := strings.Join(c.Argv, " ")
	if !w.installed && (c.Argv[0] == "ufw" || c.Argv[0] == "systemctl" || slices.Contains(c.Argv, "remove")) {
		return nil, errors.New("ufw is not installed")
	}
	switch {
	case strings.Contains(line, "apt-get") && slices.Contains(c.Argv, "install"):
		w.calls = append(w.calls, c.Display())
		w.installed = true
		return nil, w.setup()
	case strings.Contains(line, "apt-get") && slices.Contains(c.Argv, "remove"):
		w.calls = append(w.calls, c.Display())
		w.installed = false
		for _, f := range []string{"etc/ufw/ufw.conf", "etc/default/ufw", "etc/ufw/user.rules", "etc/ufw/user6.rules"} {
			_ = os.Remove(w.path(f))
		}
		return nil, os.Remove(w.path("var/lib/dpkg/status"))
	case line == "ufw default deny incoming":
		w.calls = append(w.calls, line)
		return nil, os.WriteFile(w.path("etc/default/ufw"), []byte("DEFAULT_INPUT_POLICY=\"DROP\"\n"), 0o644)
	case line == "ufw --force enable", line == "ufw --force disable":
		w.calls = append(w.calls, line)
		w.on = strings.HasSuffix(line, "enable")
		state := map[bool]string{true: "yes", false: "no"}[w.on]
		return nil, os.WriteFile(w.path("etc/ufw/ufw.conf"), []byte("ENABLED="+state+"\n"), 0o644)
	case len(c.Argv) > 1 && c.Argv[0] == "systemctl":
		w.calls = append(w.calls, line)
		w.unit = c.Argv[1] + "d"
		// The package of Debian enables its unit but does not start it.
		w.started = slices.Contains(c.Argv, "--now")
		return nil, nil
	}
	return w.fwWorld.Run(ctx, c)
}

// setup writes the files the package brings: ufw off, the default policy accepting.
func (w *enableWorld) setup() error {
	for _, d := range []string{"etc/ufw", "etc/default"} {
		if err := os.MkdirAll(w.path(d), 0o755); err != nil {
			return err
		}
	}
	for name, content := range map[string]string{
		"var/lib/dpkg/status": demoDpkg, "etc/ufw/ufw.conf": "ENABLED=no\n", "etc/default/ufw": "DEFAULT_INPUT_POLICY=\"ACCEPT\"\n",
		"etc/ufw/user.rules": "", "etc/ufw/user6.rules": "",
	} {
		if err := os.WriteFile(w.path(name), []byte(content), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func newEnableFixture(t *testing.T, installed bool) (*enableWorld, *Runner) {
	t.Helper()
	base, r := newFirewallFixture(t, "none")
	if err := os.RemoveAll(base.path("etc/ufw")); err != nil {
		t.Fatal(err)
	}
	w := &enableWorld{fwWorld: base, unit: "disabled", iptables: "-P INPUT ACCEPT\n"}
	if err := os.MkdirAll(w.path("var/lib/dpkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(w.path("etc/os-release"), []byte(demoOSRelease), 0o644); err != nil {
		t.Fatal(err)
	}
	if installed {
		if err := w.setup(); err != nil {
			t.Fatal(err)
		}
		w.installed = true
	}
	reg := NewRegistry()
	if err := RegisterFirewallActions(reg, w.enableHost()); err != nil {
		t.Fatal(err)
	}
	r.Registry, r.Exec = reg, w
	r.OrderRevert = func(_ context.Context, _ string, at time.Time, _ bool) error {
		w.orders = append(w.orders, time.Until(at))
		return nil
	}
	return w, r
}

// enableHost reads the world: whether ufw is on, the unit and the rules of iptables, and the rest as fwWorld does.
func (w *enableWorld) enableHost() FirewallHost {
	h := w.host()
	inner := h.Env.Run
	h.Env.Run = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		switch {
		case name == "systemctl" && args[0] == "is-active" && args[1] == "ufw":
			if w.on && w.started {
				return []byte("active\n"), nil
			}
			return []byte("inactive\n"), errors.New("exit status 3")
		case name == "systemctl" && args[0] == "is-enabled":
			return []byte(w.unit + "\n"), nil
		case name == "iptables" && len(args) == 2 && args[1] == "INPUT":
			return []byte(w.iptables), nil
		}
		return inner(ctx, name, args...)
	}
	return h
}

func TestFirewallEnableInstallsOpensSSHAndTurnsOn(t *testing.T) {
	w, r := newEnableFixture(t, false)
	res, err := r.Apply(t.Context(), ActionFirewallEnable, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed || !res.Entry.RevertOpen() {
		t.Fatalf("%+v", res.Entry)
	}
	want := []string{
		"env DEBIAN_FRONTEND=noninteractive NEEDRESTART_MODE=a apt-get -o DPkg::Lock::Timeout=600 -y -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold install --no-upgrade -- ufw",
		"ufw allow 2222/tcp comment 'SSH server'",
		"ufw default deny incoming",
		"systemctl enable --now -- ufw",
		"ufw --force enable",
	}
	if got := w.calls[:5]; !slices.Equal(got, want) {
		t.Errorf("commands\n%q\nwant\n%q", got, want)
	}
	if got := w.list(t); len(got) != 1 || got[0] != (hostfirewall.OpenPort{Port: 2222, Protocol: "tcp", Reason: SSHPortReason}) {
		t.Errorf("list %+v", got)
	}
	if len(w.orders) != 2 || w.orders[1] < FirewallEnableRevertAfter-time.Minute {
		t.Errorf("revert orders %v", w.orders)
	}
}

func TestFirewallEnableOpensEveryPortOfSSHAndSkipsInstalledPackage(t *testing.T) {
	w, r := newEnableFixture(t, true)
	w.sshPorts = []int{2222, 22, 22}
	if _, err := r.Apply(t.Context(), ActionFirewallEnable, nil, nil); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(w.calls, "\n"), "apt-get") {
		t.Errorf("an installed ufw is not installed again: %q", w.calls)
	}
	for _, c := range []string{"ufw allow 22/tcp comment 'SSH server'", "ufw allow 2222/tcp comment 'SSH server'"} {
		if !slices.Contains(w.calls, c) {
			t.Errorf("missing %q in %q", c, w.calls)
		}
	}
	if i, j := slices.Index(w.calls, "ufw allow 2222/tcp comment 'SSH server'"), slices.Index(w.calls, "ufw --force enable"); i > j {
		t.Errorf("the SSH ports must be open before ufw is turned on: %q", w.calls)
	}
}

func TestFirewallEnableRefusals(t *testing.T) {
	for name, tc := range map[string]struct {
		set  func(w *enableWorld)
		want string
	}{
		"ufw on already": {func(w *enableWorld) {
			w.installed, w.on, w.started = true, true, true
			_ = w.setup()
			_ = os.WriteFile(w.path("etc/ufw/ufw.conf"), []byte("ENABLED=yes\n"), 0o644)
		}, "already"},
		"firewalld": {func(w *enableWorld) { w.kind = "firewalld" }, "firewalld"},
		"plesk": {func(w *enableWorld) {
			_ = os.MkdirAll(w.path("usr/local/psa"), 0o755)
			_ = os.MkdirAll(w.path("opt/psa/var/modules/firewall"), 0o755)
		}, "Plesk"},
		"iptables by hand": {func(w *enableWorld) { w.iptables = "-P INPUT DROP\n-A INPUT -p tcp --dport 22 -j ACCEPT\n" }, "iptables"},
		"unknown ssh port": {func(w *enableWorld) { w.sshErr = errors.New("sshd not found") }, "SSH server"},
		"no ssh port":      {func(w *enableWorld) { w.sshPorts = nil }, "SSH server"},
		"neither apt nor dnf": {func(w *enableWorld) {
			_ = os.WriteFile(w.path("etc/os-release"), []byte("ID=alpine\n"), 0o644)
		}, "is neither"},
	} {
		t.Run(name, func(t *testing.T) {
			w, r := newEnableFixture(t, false)
			tc.set(w)
			_, err := r.Apply(t.Context(), ActionFirewallEnable, nil, nil)
			var ref *RefusedError
			if !errors.As(err, &ref) || !strings.Contains(ref.Msg, tc.want) {
				t.Fatalf("got %v, want a refusal with %q", err, tc.want)
			}
			if len(w.calls) != 0 {
				t.Errorf("nothing may run: %q", w.calls)
			}
		})
	}
}

func TestFirewallEnableAllowsFirewallRulesOfBanLists(t *testing.T) {
	w, r := newEnableFixture(t, false)
	w.iptables = "-P INPUT ACCEPT\n-A INPUT -p tcp -j f2b-sshd\n"
	if _, err := r.Apply(t.Context(), ActionFirewallEnable, nil, nil); err != nil {
		t.Fatal(err)
	}
}

// opensPublishedPort tells whether a call names the published port 8080 as a word of its own; the paths in the calls
// hold the random number of the temporary folder.
func opensPublishedPort(call string) bool {
	return slices.ContainsFunc(strings.Fields(call), func(w string) bool { return w == "8080" || w == "8080/tcp" })
}

func TestOpensPublishedPortIgnoresPaths(t *testing.T) {
	for call, want := range map[string]bool{
		"ufw allow 8080/tcp": true, "ufw allow proto tcp to any port 8080": true, "ufw allow 22/tcp": false,
		"[builtin] file-write /tmp/TestFirewall451880802/001/host/etc/ufw/user.rules": false,
	} {
		if got := opensPublishedPort(call); got != want {
			t.Errorf("%q: %v, want %v", call, got, want)
		}
	}
}

func TestFirewallEnableLeavesContainerPortsToTheContainerFirewall(t *testing.T) {
	w, r := newEnableFixture(t, true)
	w.containers = containerWorld{
		chains: map[string]string{"iptables": "-N DOCKER-USER\n-A DOCKER-USER -j RETURN\n", "ip6tables": "-N DOCKER-USER\n"},
		nat:    map[string]string{"iptables": demoNat, "ip6tables": "-N DOCKER\n"},
	}
	for name, content := range map[string]string{"etc/ufw/after.rules": demoAfter, "etc/ufw/after6.rules": demoAfter6, "etc/docker/daemon.json": "{}\n"} {
		if err := os.MkdirAll(filepath.Dir(w.path(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(w.path(name), []byte(content), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	plan, err := r.Registry.Preview(ActionFirewallEnable, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(plan.Sentence, ActionFirewallContainers) {
		t.Errorf("the sentence must name %s:\n%s", ActionFirewallContainers, plan.Sentence)
	}
	if _, err := r.Apply(t.Context(), ActionFirewallEnable, nil, nil); err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(w.calls, opensPublishedPort) {
		t.Errorf("published ports are opened by %s, not here: %q", ActionFirewallContainers, w.calls)
	}
	// ufw is on now, so the firewall for containers can open what Docker publishes.
	res, err := r.Apply(t.Context(), ActionFirewallContainers, nil, nil)
	if err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("%v %+v", err, res.Entry)
	}
}

func TestFirewallEnableUndoInstalledPackage(t *testing.T) {
	w, r := newEnableFixture(t, false)
	res, err := r.Apply(t.Context(), ActionFirewallEnable, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	w.calls = nil
	if undo, err := r.Undo(t.Context(), res.Entry.ID); err != nil || undo.Entry.Result != ResultApplied {
		t.Fatalf("%v %s", err, undo.Entry.Error)
	}
	if w.on || w.installed {
		t.Errorf("ufw on %v, installed %v", w.on, w.installed)
	}
	if w.calls[0] != "ufw --force disable" || !strings.Contains(w.calls[len(w.calls)-1], "remove -- ufw") {
		t.Errorf("ufw is turned off first and the package removed last: %q", w.calls)
	}
	if _, err := os.Stat(w.path(hostfirewall.PortsFile)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the list of open ports did not exist before: %v", err)
	}
}

func TestFirewallEnableUndoPutsBackFilesAndUnit(t *testing.T) {
	w, r := newEnableFixture(t, true)
	before := w.read(t, "etc/default/ufw")
	res, err := r.Apply(t.Context(), ActionFirewallEnable, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	w.calls = nil
	if undo, err := r.Undo(t.Context(), res.Entry.ID); err != nil || undo.Entry.Result != ResultApplied {
		t.Fatalf("%v %s", err, undo.Entry.Error)
	}
	if got := w.read(t, "etc/default/ufw"); got != before {
		t.Errorf("default policy %q, want %q", got, before)
	}
	if got := w.read(t, "etc/ufw/ufw.conf"); got != "ENABLED=no\n" {
		t.Errorf("ufw.conf %q", got)
	}
	if w.unit != "disabled" || !w.installed || w.on {
		t.Errorf("unit %q installed %v on %v", w.unit, w.installed, w.on)
	}
	if strings.Contains(strings.Join(w.calls, "\n"), "remove") {
		t.Errorf("a package that was there is not removed: %q", w.calls)
	}
}

func TestFirewallEnablePreviewNeedsNoHost(t *testing.T) {
	for _, fw := range []FirewallHost{{}, DefaultFirewallHost()} {
		plan, err := DefaultWithFirewall(fw).Preview(ActionFirewallEnable, nil)
		if err != nil || plan.RevertAfter != FirewallEnableRevertAfter {
			t.Fatalf("%v %+v", err, plan)
		}
	}
	if _, err := DefaultWithFirewall(FirewallHost{}).Preview(ActionFirewallEnable, []string{"x"}); err == nil {
		t.Error("an argument must be refused")
	}
}
