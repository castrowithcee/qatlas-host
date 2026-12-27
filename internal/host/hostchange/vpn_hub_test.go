package hostchange

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/netip"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

// vpnWorld is an invented host below a temporary root. It runs the built-in steps for real and plays ufw, sysctl and
// systemd for the commands it receives, nothing else, so no real firewall, key or service is touched.
type vpnWorld struct {
	fw         *fwWorld
	calls      []string
	forward    string
	active     bool
	enabled    bool
	wgThere    bool
	routes     []netip.Prefix
	keys       []string          // the private keys that were made
	failUfw    bool              // the next ufw command fails once
	failReload bool              // systemctl reload fails
	peers      map[string]string // the peers that wg set gave the running interface, by key
	nat        []string          // the NAT rules on the running interface; stopping it deletes them (PreDown)
}

func (w *vpnWorld) Run(ctx context.Context, c Command) ([]byte, error) {
	w.calls = append(w.calls, c.Display())
	switch {
	case c.Builtin && c.Argv[0] == stepVPNHub:
		return nil, runVPNHubStep(c)
	case c.Builtin:
		return w.runOther(ctx, c)
	case c.Argv[0] == "ufw" && w.failUfw:
		w.failUfw = false
		return []byte("ERROR: demo failure"), errors.New("exit status 1")
	case c.Argv[0] == "sysctl":
		w.forward = strings.TrimPrefix(c.Argv[2], forwardingKey+"=")
	case c.Argv[0] == "systemctl" && c.Argv[1] != "reload":
		w.active, w.enabled = c.Argv[1] == "enable", c.Argv[1] == "enable"
		iface := w.fw.path("sys/class/net/" + vpnhub.Interface)
		if w.active {
			return nil, os.MkdirAll(iface, 0o755)
		}
		w.nat = nil
		return nil, os.RemoveAll(iface)
	case c.Argv[0] == "ufw" && c.Argv[1] == "route" && c.Argv[2] == "delete":
		w.setRoute(false, append([]string{"route"}, c.Argv[3:]...))
	case c.Argv[0] == "ufw" && c.Argv[1] == "route":
		w.setRoute(true, c.Argv[1:])
	default:
		return w.runOther(ctx, c)
	}
	return nil, nil
}

// runOther runs the steps of the members and plays wg set, and hands everything else to the firewall.
func (w *vpnWorld) runOther(ctx context.Context, c Command) ([]byte, error) {
	switch {
	case c.Builtin && c.Argv[0] == stepVPNMember:
		return nil, runVPNMemberStep(c)
	case c.Builtin && c.Argv[0] == stepVPNFirewalld:
		return nil, runVPNFirewalldStep(c)
	case c.Builtin && c.Argv[0] == stepVPNMove:
		return runVPNMoveStep(c)
	case c.Builtin && c.Argv[0] == stepVPNDevice:
		return runVPNDeviceStep(c)
	case c.Argv[0] == "systemctl":
		return w.reload()
	case c.Argv[0] == "iptables":
		return w.iptables(c.Argv)
	case c.Argv[0] == "wg" && c.Argv[5] == "remove":
		delete(w.peers, c.Argv[4])
	case c.Argv[0] == "wg":
		w.peers[c.Argv[4]] = c.Argv[6]
	default:
		return w.fw.Run(ctx, c)
	}
	return nil, nil
}

// setRoute writes or removes the line that ufw keeps for "route allow in on I out on I from N to N" or "route allow in on
// I from N".
func (w *vpnWorld) setRoute(add bool, a []string) {
	line := "### tuple ### route:allow any any 0.0.0.0/0 any " + a[6] + " in_" + a[4]
	if a[5] != "from" {
		line = "### tuple ### route:allow any any " + a[9] + " any " + a[11] + " in_" + a[4] + "!out_" + a[7]
	}
	path := w.fw.path("etc/ufw/user.rules")
	data, _ := os.ReadFile(path)
	var keep []string
	for _, l := range strings.Split(string(data), "\n") {
		if l != "" && !strings.HasPrefix(l, line) {
			keep = append(keep, l)
		}
	}
	if add {
		keep = append(keep, line+" comment="+hex.EncodeToString([]byte(vpnhub.RouteComment)))
	}
	_ = os.WriteFile(path, []byte(strings.Join(keep, "\n")+"\n"), 0o600)
}

func (w *vpnWorld) show(_ context.Context, argv []string) ([]byte, []byte, error) {
	if !w.active && !w.enabled && !strings.Contains(strings.Join(w.calls, "|"), "systemctl") {
		return []byte("LoadState=not-found\nActiveState=inactive\n"), nil, nil
	}
	active, boot := "inactive", "disabled"
	if w.active {
		active = "active"
	}
	if w.enabled {
		boot = "enabled"
	}
	return []byte("LoadState=loaded\nActiveState=" + active + "\nSubState=exited\nUnitFileState=" + boot + "\nType=oneshot\n"), nil, nil
}

func (w *vpnWorld) host() VPNHost {
	return VPNHost{
		Firewall: w.fw.host(), Services: hostservices.Reader{Exec: w.show},
		Routes:             func() ([]netip.Prefix, error) { return w.routes, nil },
		WireGuardInstalled: func() bool { return w.wgThere },
		Forwarding:         func() (string, error) { return w.forward, nil },
		HasNAT: func(_ context.Context, n netip.Prefix) (bool, error) {
			return slices.Contains(w.nat, strings.Join(vpnhub.NATArgv(n, "-C")[5:], " ")), nil
		},
	}
}

func newVPNFixture(t *testing.T) (*vpnWorld, *Runner) {
	t.Helper()
	fw, fr := newFirewallFixture(t, "ufw")
	for _, d := range []string{"etc/qhost", "etc/sysctl.d", "etc/wireguard", "sys/class/net"} {
		if err := os.MkdirAll(fw.path(d), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	// A real wg genkey is not run; the key is made here at run time, never kept in the repository.
	oldRoot, oldGen := vpnRoot, wgGenKey
	w := &vpnWorld{fw: fw, forward: "0", wgThere: true, peers: map[string]string{}, routes: []netip.Prefix{netip.MustParsePrefix("192.168.0.0/24")}}
	vpnRoot = fw.root
	wgGenKey = func() (string, error) {
		raw := make([]byte, 32)
		_, _ = rand.Read(raw)
		key := base64.StdEncoding.EncodeToString(raw)
		w.keys = append(w.keys, key)
		return key, nil
	}
	t.Cleanup(func() { vpnRoot, wgGenKey = oldRoot, oldGen })
	reg := NewRegistry()
	if err := RegisterFirewallActions(reg, fw.host()); err != nil {
		t.Fatal(err)
	}
	if err := RegisterVPNActions(reg, w.host()); err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	return w, &Runner{Registry: reg, Journal: fr.Journal, Exec: w, SudoUID: 1000,
		Now: func() time.Time { clock = clock.Add(time.Second); return clock }}
}

func (w *vpnWorld) read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(w.fw.path(p))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func (w *vpnWorld) exists(p string) bool {
	_, err := os.Lstat(w.fw.path(p))
	return err == nil
}

var setupArgs = []string{"vpn.example.org", "", ""}

func applyVPN(t *testing.T) (*vpnWorld, Entry) {
	t.Helper()
	w, r := newVPNFixture(t)
	res, err := r.Apply(t.Context(), ActionVPNHubSetup, setupArgs, nil)
	if err != nil {
		t.Fatal(err)
	}
	if e := res.Entry; e.Result != ResultApplied || e.Check != CheckPassed || !e.Reversible {
		t.Fatalf("%+v", e)
	}
	return w, res.Entry
}

func TestVPNHubSetupFiles(t *testing.T) {
	w, _ := applyVPN(t)
	conf := w.read(t, vpnhub.ConfigPath)
	if len(w.keys) != 1 || !strings.Contains(conf, "PrivateKey = "+w.keys[0]) || !strings.Contains(conf, "Address = 10.99.0.1/24") {
		t.Errorf("config:\n%s", conf)
	}
	if fi, _ := os.Stat(w.fw.path(vpnhub.ConfigPath)); fi.Mode().Perm() != 0o600 {
		t.Errorf("config mode %v", fi.Mode().Perm())
	}
	if got := w.read(t, vpnhub.SysctlPath); got != vpnhub.SysctlContent || w.forward != "1" {
		t.Errorf("sysctl file %q forward %q", got, w.forward)
	}
	st, err := vpnhub.Read(w.fw.path(vpnhub.StatePath))
	if err != nil || st.Hub == nil || st.Hub.DNSName != "vpn.example.org" || st.Hub.Port != 51820 {
		t.Fatalf("state %+v %v", st, err)
	}
	if !w.active || !w.enabled {
		t.Error("interface is not on")
	}
	if strings.Contains(w.read(t, vpnhub.StatePath), "port_kept") {
		t.Error("a hub that qhost set up keeps no port")
	}
}

func TestVPNHubSetupFirewall(t *testing.T) {
	w, _ := applyVPN(t)
	if !strings.Contains(w.read(t, "etc/ufw/user.rules"), "route:allow any any 10.99.0.0/24 any 10.99.0.0/24 in_qhost0!out_qhost0") {
		t.Error("no forwarding rule in ufw")
	}
	want := hostfirewall.OpenPort{Port: 51820, Protocol: "udp", Reason: "WireGuard"}
	if !slices.Contains(w.fw.list(t), want) {
		t.Errorf("port list %+v", w.fw.list(t))
	}
	for _, c := range w.calls {
		for _, forbidden := range []string{"before.rules", "after.rules", "iptables", "DEFAULT_FORWARD"} {
			if strings.Contains(c, forbidden) {
				t.Errorf("touches what ufw keeps: %s", c)
			}
		}
	}
}

func TestVPNHubKeyStaysInItsFile(t *testing.T) {
	w, e := applyVPN(t)
	for _, where := range append([]string{w.read(t, vpnhub.StatePath), strings.Join(w.calls, "\n"), e.Sentence, string(e.Previous)}, e.Commands...) {
		if strings.Contains(where, w.keys[0]) {
			t.Fatalf("the private key appears outside its file: %.80s", where)
		}
	}
}

func TestVPNHubSetupUndoRestoresTheHost(t *testing.T) {
	w, r := newVPNFixture(t)
	rulesBefore := w.read(t, "etc/ufw/user.rules")
	listBefore, _ := os.ReadFile(w.fw.path(hostfirewall.PortsFile)) // absent before the first opening
	res, err := r.Apply(t.Context(), ActionVPNHubSetup, []string{"vpn.example.org", "192.168.77.0/24", "51999"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	undone, err := r.Undo(t.Context(), res.Entry.ID)
	if err != nil || undone.Entry.Result != ResultApplied {
		t.Fatalf("undo: %v %s", err, undone.Entry.Error)
	}
	for _, p := range []string{vpnhub.ConfigPath, vpnhub.SysctlPath, vpnhub.StatePath} {
		if w.exists(p) {
			t.Errorf("%s is still there after the undo", p)
		}
	}
	if w.forward != "0" || w.active || w.enabled {
		t.Errorf("forward %q active %v enabled %v", w.forward, w.active, w.enabled)
	}
	if got := w.read(t, "etc/ufw/user.rules"); got != rulesBefore {
		t.Errorf("ufw rules differ after the undo:\n%s", got)
	}
	if got, _ := os.ReadFile(w.fw.path(hostfirewall.PortsFile)); string(got) != string(listBefore) {
		t.Errorf("list of ports differs after the undo:\n%s", got)
	}
}

func TestVPNHubSetupKeepsForwardingThatWasOn(t *testing.T) {
	w, r := newVPNFixture(t)
	w.forward = "1"
	res, err := r.Apply(t.Context(), ActionVPNHubSetup, setupArgs, nil)
	if err != nil {
		t.Fatal(err)
	}
	undone, err := r.Undo(t.Context(), res.Entry.ID)
	if err != nil || undone.Entry.Result != ResultApplied {
		t.Fatalf("undo: %v %s", err, undone.Entry.Error)
	}
	if w.forward != "1" {
		t.Errorf("the undo switched forwarding off although it was on before")
	}
}

func TestVPNHubSetupRefusesBeforeAnythingChanges(t *testing.T) {
	cases := map[string]struct {
		prepare func(*vpnWorld)
		args    []string
		want    string
	}{
		"no wireguard":    {func(w *vpnWorld) { w.wgThere = false }, setupArgs, "install the recipe wireguard"},
		"overlap":         {func(w *vpnWorld) { w.routes = append(w.routes, netip.MustParsePrefix("10.99.0.0/16")) }, setupArgs, "overlaps the route"},
		"config is there": {func(w *vpnWorld) { _ = os.WriteFile(w.fw.path(vpnhub.ConfigPath), []byte("x"), 0o600) }, setupArgs, "not overwritten"},
		"other firewall":  {func(w *vpnWorld) { w.fw.kind = "none" }, setupArgs, "ufw is not turned on"},
		"port is open": {func(w *vpnWorld) {
			_ = os.WriteFile(w.fw.path("etc/ufw/user.rules"), []byte("### tuple ### allow udp 51820 0.0.0.0/0 any 0.0.0.0/0 in\n"), 0o600)
		}, setupArgs, "already open"},
		"rule is there": {func(w *vpnWorld) { w.setRoute(true, routeSpec(netip.MustParsePrefix("10.99.0.0/24"))) }, setupArgs, "does not take over"},
		"no dns name":   {func(*vpnWorld) {}, []string{"", "", ""}, "DNS name"},
		"public net":    {func(*vpnWorld) {}, []string{"vpn.example.org", "8.8.8.0/24", ""}, "not a private network"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			w, r := newVPNFixture(t)
			c.prepare(w)
			_, err := r.Apply(t.Context(), ActionVPNHubSetup, c.args, nil)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err %v, want %q", err, c.want)
			}
			for _, call := range w.calls {
				if !strings.HasPrefix(call, "[builtin] ") || strings.Contains(call, stepVPNHub) {
					t.Errorf("a command ran: %s", call)
				}
			}
			if w.exists(vpnhub.StatePath) || w.exists(vpnhub.SysctlPath) || w.forward != "0" {
				t.Error("the host changed")
			}
		})
	}
}

func TestVPNHubSetupTwiceIsRefused(t *testing.T) {
	_, r := newVPNFixture(t)
	if _, err := r.Apply(t.Context(), ActionVPNHubSetup, setupArgs, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Apply(t.Context(), ActionVPNHubSetup, setupArgs, nil); err == nil || !strings.Contains(err.Error(), "already") {
		t.Fatalf("second setup: %v", err)
	}
}

func TestVPNHubSetupFailureIsTakenBack(t *testing.T) {
	w, r := newVPNFixture(t)
	w.failUfw = true // the first ufw command fails after the config, the file and the forwarding changed
	if res, err := r.Apply(t.Context(), ActionVPNHubSetup, setupArgs, nil); err != nil || res.Entry.Result != ResultRestored {
		t.Fatalf("a failing ufw: %v %+v", err, res.Entry.Result)
	}
	for _, p := range []string{vpnhub.ConfigPath, vpnhub.SysctlPath, vpnhub.StatePath} {
		if w.exists(p) {
			t.Errorf("%s is left behind", p)
		}
	}
	if w.forward != "0" {
		t.Errorf("forwarding stays %q", w.forward)
	}
}

func TestVPNHubRemove(t *testing.T) {
	w, r := newVPNFixture(t)
	if _, err := r.Apply(t.Context(), ActionVPNHubRemove, nil, nil); err == nil || !strings.Contains(err.Error(), "not the hub") {
		t.Fatalf("remove without a hub: %v", err)
	}
	rulesBefore := w.read(t, "etc/ufw/user.rules")
	if _, err := r.Apply(t.Context(), ActionVPNHubSetup, setupArgs, nil); err != nil {
		t.Fatal(err)
	}
	res, err := r.Apply(t.Context(), ActionVPNHubRemove, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Entry.Reversible || res.Entry.Check != CheckPassed {
		t.Errorf("%+v", res.Entry)
	}
	if w.exists(vpnhub.ConfigPath) || w.exists(vpnhub.SysctlPath) || w.exists(vpnhub.StatePath) {
		t.Error("a file of the hub is still there")
	}
	if w.active || w.enabled || w.forward != "1" {
		t.Errorf("active %v enabled %v forward %q (forwarding stays on)", w.active, w.enabled, w.forward)
	}
	if got := w.read(t, "etc/ufw/user.rules"); got != rulesBefore {
		t.Errorf("ufw rules after the removal:\n%s", got)
	}
}

func TestVPNHubRemovePassesOverAPortRuleTakenAwayByHand(t *testing.T) {
	w, r := newVPNFixture(t)
	if _, err := r.Apply(t.Context(), ActionVPNHubSetup, setupArgs, nil); err != nil {
		t.Fatal(err)
	}
	// Another rule stays; only the rule of the hub is removed by hand.
	other, err := r.Apply(t.Context(), ActionFirewallOpen, []string{"8443", "tcp", "Demo"}, nil)
	if err != nil || other.Entry.Result != ResultApplied {
		t.Fatalf("%v %+v", err, other.Entry)
	}
	if _, err := r.Apply(t.Context(), ActionFirewallClose, []string{"51820", "udp"}, nil); err != nil {
		t.Fatal(err)
	}
	rulesBefore := w.read(t, "etc/ufw/user.rules")
	w.calls = nil
	res, err := r.Apply(t.Context(), ActionVPNHubRemove, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed || w.exists(vpnhub.StatePath) {
		t.Errorf("%+v", res.Entry)
	}
	for _, c := range w.calls {
		if strings.Contains(c, "ufw delete") || strings.Contains(c, "ufw --force delete 51820") {
			t.Errorf("a port rule was deleted: %s", c)
		}
	}
	if got := w.read(t, "etc/ufw/user.rules"); strings.Contains(rulesBefore, "8443") && !strings.Contains(got, "8443") {
		t.Errorf("another rule was touched:\n%s", got)
	}
}

func TestVPNHubSetupAfterRemoveMakesANewKey(t *testing.T) {
	w, r := newVPNFixture(t)
	for _, action := range []string{ActionVPNHubSetup, ActionVPNHubRemove, ActionVPNHubSetup} {
		args := setupArgs
		if action == ActionVPNHubRemove {
			args = nil
		}
		if _, err := r.Apply(t.Context(), action, args, nil); err != nil {
			t.Fatal(err)
		}
	}
	if len(w.keys) != 2 || w.keys[0] == w.keys[1] || !w.exists(vpnhub.StatePath) {
		t.Errorf("keys %d", len(w.keys))
	}
}

func TestVPNHubRemovePlanNamesTheRecordedHub(t *testing.T) {
	w, r := newVPNFixture(t)
	if _, err := r.Apply(t.Context(), ActionVPNHubSetup, []string{"vpn.example.org", "192.168.77.0/24", "51999"}, nil); err != nil {
		t.Fatal(err)
	}
	p, err := r.Registry.Describe(ActionVPNHubRemove, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var shown []string
	for _, c := range p.Commands {
		shown = append(shown, c.Display())
	}
	all := strings.Join(shown, "\n")
	// The syntax of ufw 0.36 (Debian 12): a route rule is deleted with "route delete", not "delete route".
	for _, want := range []string{"51999/udp", "disable --now",
		"ufw route delete allow in on qhost0 out on qhost0 from 192.168.77.0/24 to 192.168.77.0/24"} {
		if !strings.Contains(all, want) {
			t.Errorf("plan lacks %q:\n%s", want, all)
		}
	}
	if p.NotReversible == "" || !strings.Contains(p.NotReversible, "private key") {
		t.Errorf("reason %q", p.NotReversible)
	}
	if _, err := r.Registry.Describe(ActionVPNHubRemove, []string{"x"}, nil); err == nil {
		t.Error("an argument was accepted")
	}
	_ = w
}

func TestVPNHubPlanArguments(t *testing.T) {
	_, r := newVPNFixture(t)
	if _, err := r.Registry.Describe(ActionVPNHubSetup, []string{"vpn.example.org"}, nil); err == nil {
		t.Error("too few arguments")
	}
	p, err := r.Registry.Describe(ActionVPNHubSetup, setupArgs, nil)
	if err != nil {
		t.Fatal(err)
	}
	var cmds []string
	for _, c := range p.Commands {
		cmds = append(cmds, c.Display())
	}
	for _, want := range []string{
		"[builtin] vpn-hub config-write 10.99.0.1/24 51820",
		"ufw route allow in on qhost0 out on qhost0 from 10.99.0.0/24 to 10.99.0.0/24 comment 'WireGuard VPN forwarding'",
		"ufw allow 51820/udp comment WireGuard",
		"systemctl enable --now -- " + vpnhub.Unit,
	} {
		if !strings.Contains(strings.Join(cmds, "\n"), want) {
			t.Errorf("plan lacks %q:\n%s", want, strings.Join(cmds, "\n"))
		}
	}
	if !strings.Contains(p.Sentence, "WireGuard") || p.NotReversible != "" {
		t.Errorf("sentence %q, not reversible %q", p.Sentence, p.NotReversible)
	}
}

func TestVPNInverseRefusesDamagedState(t *testing.T) {
	_, r := newVPNFixture(t)
	for _, prev := range []string{`{}`, `{"parts":[{"kind":"vpn-forward-now","state":{"was":"7"}}]}`, `{"parts":[{"kind":"other"}]}`,
		`{"parts":[{"kind":"vpn-route","state":{"network":"8.8.8.0/24"}}]}`} {
		def, _ := r.Registry.Lookup(ActionVPNHubSetup)
		if p, err := def.Inverse([]byte(prev)); err == nil && prev != `{}` {
			t.Errorf("accepted %s: %+v", prev, p)
		}
	}
}

func TestVPNStepRefusesWrongArguments(t *testing.T) {
	for _, argv := range [][]string{
		{stepVPNHub}, {stepVPNHub, "config-write", "10.99.0.1/24"}, {stepVPNHub, "config-write", "fd00::1/64", "51820"},
		{stepVPNHub, "config-write", "10.99.0.1/24", "0"}, {stepVPNHub, "remove-file", "/etc/passwd"},
	} {
		if err := runVPNHubStep(Command{Argv: argv, Builtin: true}); err == nil {
			t.Errorf("accepted %v", argv)
		}
	}
}

func TestVPNHubIsRefusedOnTheRHELFamilyWithoutAFirewall(t *testing.T) {
	for name, c := range map[string]struct {
		kind, osRelease string
		refused         bool
	}{
		"firewalld leads":                   {"firewalld", "ID=rocky\nVERSION_ID=\"9.4\"\n", false},
		"RHEL family without a firewall":    {"none", "ID=rocky\nVERSION_ID=\"9.4\"\n", true},
		"RHEL family with ufw":              {"ufw", "ID=rocky\nVERSION_ID=\"9.4\"\n", false},
		"another system without a firewall": {"none", "ID=debian\n", false},
	} {
		t.Run(name, func(t *testing.T) {
			w, r := newVPNFixture(t)
			w.fw.kind = c.kind
			files := map[string]string{"etc/os-release": c.osRelease}
			if c.kind != "ufw" {
				files["etc/ufw/ufw.conf"] = "ENABLED=no\n"
			}
			for p, content := range files {
				if err := os.WriteFile(w.fw.path(p), []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			_, err := r.Registry.Describe(ActionVPNHubSetup, setupArgs, nil)
			if refused := err != nil && strings.Contains(err.Error(), "needs firewalld"); refused != c.refused {
				t.Errorf("refused %v, want %v: %v", refused, c.refused, err)
			}
		})
	}
}
