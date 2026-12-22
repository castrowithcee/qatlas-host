package hostchange

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/netip"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

// policyWorld plays firewalld with its two configurations: a policy is made and deleted in the permanent one only, and a
// reload replaces the running one by it.
type policyWorld struct {
	layers map[string]*policyLayer
	// drops is the policy DROP of the chain FORWARD of iptables, as Docker sets it.
	drops bool
	// failReload fails the next reload, once.
	failReload bool
	// version is that of firewalld.
	version string
	reloads int
}

type policyLayer struct {
	// objects are the zones ("--zone=<name>") and policies ("--policy=<name>") with their lists.
	objects map[string]map[string][]string
	direct  []string
}

func (l *policyLayer) clone() *policyLayer {
	c := &policyLayer{objects: map[string]map[string][]string{}, direct: slices.Clone(l.direct)}
	for o, items := range l.objects {
		c.objects[o] = map[string][]string{}
		for k, v := range items {
			if len(v) > 0 {
				c.objects[o][k] = slices.Clone(v)
			}
		}
	}
	return c
}

func (f *policyWorld) snapshot() map[string]*policyLayer {
	return map[string]*policyLayer{layerRuntime: f.layers[layerRuntime].clone(), layerPermanent: f.layers[layerPermanent].clone()}
}

func (f *policyWorld) run(args []string) ([]byte, error) {
	layer := layerRuntime
	if args[0] == "--permanent" {
		layer, args = layerPermanent, args[1:]
	}
	l := f.layers[layer]
	switch {
	case args[0] == "--reload":
		return nil, f.reload()
	case args[0] == "--version":
		return []byte(f.version + "\n"), nil
	case args[0] == "--get-default-zone":
		return []byte("public\n"), nil
	case args[0] == "--info-service=ssh":
		return []byte("ssh\n  ports: 22/tcp\n  includes: \n"), nil
	case args[0] == "--info-service=cockpit":
		return []byte("cockpit\n  ports: 9090/tcp\n"), nil
	case args[0] == "--list-all-zones":
		return l.list("--zone="), nil
	case args[0] == "--list-all-policies":
		return l.list("--policy="), nil
	case args[0] == "--direct":
		return l.directRule(args[1:])
	case len(args) == 1 && layer == layerPermanent:
		return nil, l.policy(args[0])
	case len(args) == 2 && l.objects[args[0]] != nil:
		return change(l.objects[args[0]], args[1])
	}
	return nil, fmt.Errorf("unexpected firewall-cmd %v", args)
}

// policy makes or deletes a policy; firewall-cmd does it in the permanent configuration only.
func (l *policyLayer) policy(option string) error {
	op, name, _ := strings.Cut(option, "=")
	object := "--policy=" + name
	switch there := l.objects[object] != nil; {
	case op == "--new-policy" && !there:
		l.objects[object] = map[string][]string{}
	case op == "--delete-policy" && there:
		delete(l.objects, object)
	default:
		return fmt.Errorf("unexpected firewall-cmd --permanent %s", option)
	}
	return nil
}

func (f *policyWorld) reload() error {
	if f.failReload {
		f.failReload = false
		return errors.New("demo: the reload failed")
	}
	f.reloads++
	interfaces := f.layers[layerRuntime].objects["--zone=public"]["interfaces"]
	f.layers[layerRuntime] = f.layers[layerPermanent].clone()
	public := f.layers[layerRuntime].objects["--zone=public"]
	for _, i := range interfaces { // firewalld keeps those itself
		if !slices.Contains(public["interfaces"], i) {
			public["interfaces"] = append(public["interfaces"], i)
		}
	}
	return nil
}

// list prints zones or policies as firewall-cmd does.
func (l *policyLayer) list(prefix string) []byte {
	var b strings.Builder
	for _, o := range slices.Sorted(maps.Keys(l.objects)) {
		name, ok := strings.CutPrefix(o, prefix)
		if !ok {
			continue
		}
		b.WriteString(name + " (active)\n")
		for k, v := range l.objects[o] {
			if k == "rich rules" {
				b.WriteString("  rich rules: \n\t" + strings.Join(v, "\n\t") + "\n")
				continue
			}
			b.WriteString("  " + k + ": " + strings.Join(v, " ") + "\n")
		}
		b.WriteString("\n")
	}
	return []byte(b.String())
}

func (l *policyLayer) directRule(args []string) ([]byte, error) {
	rule := strings.Join(args[1:], " ")
	switch args[0] {
	case "--get-all-rules":
		return []byte(strings.Join(l.direct, "\n") + "\n"), nil
	case "--add-rule":
		l.direct = append(l.direct, rule)
		return nil, nil
	case "--remove-rule":
		l.direct = slices.DeleteFunc(l.direct, func(r string) bool { return r == rule })
		return nil, nil
	}
	return nil, errors.New("unexpected direct option")
}

func change(items map[string][]string, option string) ([]byte, error) {
	name, value, _ := strings.Cut(option, "=")
	// firewalld splits a range around a removed port and joins it again when the port comes back.
	switch {
	case name == "--remove-port" && !slices.Contains(items["ports"], value):
		port, _, _ := hostfirewall.FirewalldPort(value)
		items["ports"] = withoutPort(items["ports"], port)
		return nil, nil
	case name == "--add-port" && value == "2222/tcp" && slices.Contains(items["ports"], "2000-2221/tcp"):
		items["ports"] = slices.DeleteFunc(items["ports"], func(p string) bool { return p == "2000-2221/tcp" || p == "2223-3000/tcp" })
		items["ports"] = append(items["ports"], "2000-3000/tcp")
		return nil, nil
	}
	switch name {
	case "--list-rich-rules":
		return []byte(strings.Join(items["rich rules"], "\n") + "\n"), nil
	case "--list-ports":
		return []byte(strings.Join(items["ports"], " ") + "\n"), nil
	case "--list-services":
		return []byte(strings.Join(items["services"], " ") + "\n"), nil
	case "--set-description", "--set-priority":
		items[strings.TrimPrefix(name, "--set-")] = []string{value}
		return nil, nil
	}
	for _, k := range append(slices.Clone(firewalldKinds), struct{ list, option string }{"interfaces", "interface"}) {
		switch name {
		case "--add-" + k.option:
			if !slices.Contains(items[k.list], value) {
				items[k.list] = append(items[k.list], value)
			}
			return nil, nil
		case "--remove-" + k.option:
			items[k.list] = slices.DeleteFunc(items[k.list], func(v string) bool { return v == value })
			return nil, nil
		}
	}
	return nil, fmt.Errorf("unexpected option %s", option)
}

const demoBan = `rule family="ipv4" source address="198.51.100.7" reject`

// firewalldHost makes firewalld lead the invented host in place of ufw: a zone with a ban that only the running firewall
// has, and a policy of somebody else.
func firewalldHost(t *testing.T, w *fwWorld, h VPNHost) (*policyWorld, VPNHost) {
	t.Helper()
	w.kind = "firewalld"
	f := &policyWorld{version: "1.3.4", layers: map[string]*policyLayer{}}
	for _, l := range []string{layerRuntime, layerPermanent} {
		f.layers[l] = &policyLayer{objects: map[string]map[string][]string{
			"--zone=public":     {"interfaces": {"eth0"}, "services": {"cockpit"}, "ports": {"2222/tcp"}, "forward": {"yes"}},
			"--policy=demo-out": {"ingress-zones": {"public"}, "egress-zones": {"HOST"}, "rich rules": {demoBan}},
		}}
	}
	f.layers[layerRuntime].objects["--zone=public"]["rich rules"] = []string{demoBan}
	w.firewalld.policies = f
	run := h.Firewall.Env.Run
	h.Firewall.Env.Run = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		if name == "iptables" && slices.Equal(args, []string{"-w", "-S", "FORWARD"}) {
			if f.drops {
				return []byte("-P FORWARD DROP\n-A FORWARD -j DOCKER-USER\n"), nil
			}
			return []byte("-P FORWARD ACCEPT\n"), nil
		}
		return run(ctx, name, args...)
	}
	old := vpnFirewalldEnv
	vpnFirewalldEnv = func() hostfirewall.Env {
		return hostfirewall.Env{Run: func(ctx context.Context, name string, args ...string) ([]byte, error) {
			if name == hostfirewall.FirewallCmd {
				return f.run(args)
			}
			return h.Firewall.Env.Run(ctx, name, args...)
		}}
	}
	t.Cleanup(func() { vpnFirewalldEnv = old })
	return f, h
}

func newVPNFirewalldFixture(t *testing.T) (*vpnWorld, *policyWorld, *Runner) {
	t.Helper()
	useInviteClock(t, inviteNowFixed)
	w, r := newVPNFixture(t)
	f, h := firewalldHost(t, w.fw, w.host())
	r.Registry = vpnRegistry(t, w.fw, h)
	return w, f, r
}

func vpnRegistry(t *testing.T, w *fwWorld, h VPNHost) *Registry {
	t.Helper()
	reg := NewRegistry()
	if err := errors.Join(RegisterFirewallActions(reg, w.host()), RegisterVPNActions(reg, h)); err != nil {
		t.Fatal(err)
	}
	return reg
}

func applyOK(t *testing.T, r *Runner, action string, args ...string) Entry {
	t.Helper()
	res, err := r.Apply(t.Context(), action, args, nil)
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed {
		t.Fatalf("%s: %v %+v", action, err, res.Entry)
	}
	return res.Entry
}

func undoOK(t *testing.T, r *Runner, id string) {
	t.Helper()
	if u, err := r.Undo(t.Context(), id); err != nil || u.Entry.Result != ResultApplied {
		t.Fatalf("undo: %v %+v", err, u.Entry)
	}
}

func assertSame(t *testing.T, step string, f *policyWorld, want map[string]*policyLayer) {
	t.Helper()
	for l, now := range f.snapshot() {
		if len(now.direct)+len(want[l].direct) > 0 && !slices.Equal(now.direct, want[l].direct) || !reflect.DeepEqual(now.objects, want[l].objects) {
			t.Errorf("%s: the %s configuration is %+v, want %+v", step, l, *now, *want[l])
		}
	}
}

var demoNetwork = netip.MustParsePrefix(vpnhub.DefaultNetwork)

// checkPolicyWorld wants the policy of the hub with exactly its rules in both configurations, and the direct rules where
// iptables drops.
func checkPolicyWorld(t *testing.T, step string, f *policyWorld, internet bool) {
	t.Helper()
	rules, direct := policyRules(demoNetwork, false), directRules(demoNetwork, false)
	if internet {
		rules, direct = append(rules, policyRules(demoNetwork, true)...), append(direct, directRules(demoNetwork, true)...)
	}
	if !f.drops {
		direct = nil
	}
	for l, now := range f.layers {
		p := now.objects["--policy="+vpnPolicy]
		if !slices.Equal(p["rich rules"], rules) || !slices.Equal(p["ingress-zones"], []string{"ANY"}) || !slices.Equal(p["egress-zones"], []string{"ANY"}) ||
			!slices.Equal(p["priority"], []string{vpnPolicyPriority}) {
			t.Errorf("%s: policy in the %s configuration: %v", step, l, p)
		}
		guard, guarded := now.objects["--policy="+vpnGuardPolicy]
		named := slices.Contains(now.objects["--zone=public"]["interfaces"], vpnhub.Interface)
		if want := f.version[0] != '1'; guarded != want || named != want {
			t.Errorf("%s: %s configuration of firewalld %s: guard %v, interface in the zone %v", step, l, f.version, guarded, named)
		} else if want && (!slices.Equal(guard["rich rules"], []string{guardRule(demoNetwork)}) || !slices.Equal(guard["ingress-zones"], []string{"public"}) ||
			!slices.Equal(guard["egress-zones"], []string{"public"})) {
			t.Errorf("%s: guard in the %s configuration: %v", step, l, guard)
		}
		if !slices.Equal(now.direct, direct) {
			t.Errorf("%s: direct rules in the %s configuration: %v, want %v", step, l, now.direct, direct)
		}
	}
}

func TestVPNHubUnderFirewalldAndItsUndo(t *testing.T) {
	for name, c := range map[string]struct {
		drops   bool
		version string
	}{"iptables accepts": {false, "1.3.4"}, "Docker drops": {true, "1.3.4"}, "firewalld 2": {true, "2.4.3"}} {
		t.Run(name, func(t *testing.T) {
			w, f, r := newVPNFirewalldFixture(t)
			f.drops, f.version = c.drops, c.version
			before := f.snapshot()
			e := applyOK(t, r, ActionVPNHubSetup, setupArgs...)
			checkPolicyWorld(t, "setup", f, false)
			if f.reloads != 1 || !w.active || w.forward != "1" || strings.Contains(strings.Join(w.calls, "\n"), "ufw") || strings.Contains(e.Sentence, "ufw") {
				t.Errorf("reloads %d, calls %v\n%s", f.reloads, w.calls, e.Sentence)
			}
			for l, now := range f.layers {
				if !slices.Contains(now.objects["--zone=public"]["ports"], "51820/udp") {
					t.Errorf("the port is not open in the %s configuration", l)
				}
			}
			if !slices.Contains(f.layers[layerRuntime].objects["--zone=public"]["rich rules"], demoBan) {
				t.Error("the reload lost the ban of the running firewall")
			}
			undoOK(t, r, e.ID)
			assertSame(t, "undo", f, before)
			if w.exists(vpnhub.ConfigPath) || w.exists(vpnhub.StatePath) || w.active {
				t.Error("the hub is still there after the undo")
			}
			applyOK(t, r, ActionVPNHubSetup, setupArgs...)
			applyOK(t, r, ActionVPNHubRemove)
			assertSame(t, "removal", f, before)
		})
	}
}

func TestVPNHubUnderFirewalldRefusesBeforeAnythingChanges(t *testing.T) {
	for name, c := range map[string]struct {
		prepare func(*policyWorld)
		want    string
	}{
		"policy is there": {func(f *policyWorld) { f.layers[layerPermanent].objects["--policy="+vpnPolicy] = map[string][]string{} }, "did not make"},
		"guard is there": {func(f *policyWorld) {
			f.layers[layerPermanent].objects["--policy="+vpnGuardPolicy] = map[string][]string{}
		}, "did not make"},
		"interface in a zone": {func(f *policyWorld) {
			f.layers[layerRuntime].objects["--zone=public"]["interfaces"] = []string{"eth0", vpnhub.Interface}
		}, "out of the zone first"},
		"port is open": {func(f *policyWorld) { f.open(layerRuntime, "51820/udp"); f.open(layerPermanent, "51820/udp") }, "already open"},
		"port in a range": {func(f *policyWorld) {
			f.open(layerRuntime, "51000-52000/udp")
			f.open(layerPermanent, "51000-52000/udp")
		}, "already open"},
		"range in one": {func(f *policyWorld) { f.open(layerPermanent, "51000-52000/udp") }, "in only one"},
	} {
		t.Run(name, func(t *testing.T) {
			w, f, r := newVPNFirewalldFixture(t)
			c.prepare(f)
			before := f.snapshot()
			if _, err := r.Apply(t.Context(), ActionVPNHubSetup, setupArgs, nil); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err %v, want %q", err, c.want)
			}
			assertSame(t, "refusal", f, before)
			if w.exists(vpnhub.ConfigPath) || w.forward != "0" {
				t.Error("the host changed")
			}
		})
	}
}

func (f *policyWorld) open(layer, port string) {
	z := f.layers[layer].objects["--zone=public"]
	z["ports"] = append(z["ports"], port)
}

func TestVPNHubUnderFirewalldAFailedReloadIsTakenBack(t *testing.T) {
	w, f, r := newVPNFirewalldFixture(t)
	before := f.snapshot()
	f.failReload = true
	res, err := r.Apply(t.Context(), ActionVPNHubSetup, setupArgs, nil)
	if err != nil || res.Entry.Result != ResultRestored {
		t.Fatalf("%v %+v", err, res.Entry)
	}
	assertSame(t, "failed reload", f, before)
	if w.exists(vpnhub.ConfigPath) || w.forward != "0" {
		t.Error("the hub is left behind")
	}
}

func TestVPNDeviceForTheInternetUnderFirewalld(t *testing.T) {
	w, f, r := newVPNFirewalldFixture(t)
	f.drops = true
	before := f.snapshot()
	applyOK(t, r, ActionVPNHubSetup, setupArgs...)
	first := addDeviceOK(t, r, "laptop", DeviceReachInternet, "192.0.2.53")
	checkPolicyWorld(t, "first internet device", f, true)
	if vpnhub.HasNAT([]byte(w.read(t, vpnhub.ConfigPath)), demoNetwork) || len(w.nat) != 0 || strings.Contains(first.Sentence, "ufw") || f.reloads != 1 {
		t.Errorf("NAT outside firewalld or a second reload (%d):\n%s", f.reloads, first.Sentence)
	}
	undoOK(t, r, first.ID)
	checkPolicyWorld(t, "undo of the first", f, false)
	addDeviceOK(t, r, "laptop", DeviceReachInternet, "192.0.2.53")
	last := applyOK(t, r, ActionVPNMemberRemove, "laptop")
	checkPolicyWorld(t, "last removed", f, false)
	undoOK(t, r, last.ID)
	checkPolicyWorld(t, "undo of the removal", f, true)
	applyOK(t, r, ActionVPNHubRemove)
	assertSame(t, "hub removed", f, before)
}

func TestVPNHubRemovalUnderFirewalldFailsAndRunsAgain(t *testing.T) {
	_, f, r := newVPNFirewalldFixture(t)
	before := f.snapshot()
	applyOK(t, r, ActionVPNHubSetup, setupArgs...)
	addDeviceOK(t, r, "laptop", DeviceReachInternet, "192.0.2.53")
	f.failReload = true
	res, err := r.Apply(t.Context(), ActionVPNHubRemove, nil, nil)
	if err == nil && res.Entry.Result == ResultApplied {
		t.Fatalf("a failed reload was not noticed: %+v", res.Entry)
	}
	// The state file is still there, so the removal runs again and finishes.
	applyOK(t, r, ActionVPNHubRemove)
	assertSame(t, "second removal", f, before)
}

func TestVPNHubRemovalUnderFirewalldPassesOverWhatIsGone(t *testing.T) {
	w, f, r := newVPNFirewalldFixture(t)
	before := f.snapshot()
	applyOK(t, r, ActionVPNHubSetup, setupArgs...)
	addDeviceOK(t, r, "laptop", DeviceReachInternet, "192.0.2.53")
	f.layers = map[string]*policyLayer{layerRuntime: before[layerRuntime].clone(), layerPermanent: before[layerPermanent].clone()} // by hand
	if _, err := r.Apply(t.Context(), ActionVPNMemberRemove, []string{"laptop"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Apply(t.Context(), ActionVPNDeviceAdd, []string{"laptop", DeviceReachInternet, "192.0.2.53"}, nil); err == nil || !strings.Contains(err.Error(), "is missing") {
		t.Errorf("a device for the internet without the policy: %v", err)
	}
	applyOK(t, r, ActionVPNHubRemove)
	assertSame(t, "removal", f, before)
	if w.exists(vpnhub.StatePath) {
		t.Error("the hub is still there")
	}
}

func TestVPNHubMoveToAHostWithFirewalld(t *testing.T) {
	_, pkg := oldHub(t)
	w, f, r := newVPNFirewalldFixture(t)
	before := f.snapshot()
	secret, _ := MoveSecret(pkg, []byte(movePassword))
	res, err := r.Apply(t.Context(), ActionVPNHubImport, importArgs(t, pkg), secret)
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed || strings.Contains(res.Entry.Sentence, "ufw") {
		t.Fatalf("import: %v %+v", err, res.Entry)
	}
	checkPolicyWorld(t, "import", f, true)
	if vpnhub.HasNAT([]byte(w.read(t, vpnhub.ConfigPath)), demoNetwork) {
		t.Error("the configuration translates too")
	}
	undoOK(t, r, res.Entry.ID)
	assertSame(t, "undo", f, before)
}

func TestVPNTakeOverUnderFirewalld(t *testing.T) {
	w, r := newTakeOverFixture(t, takeHubConf(takeKey()))
	h := w.host()
	h.Services.Exec = w.show
	h.LivePeers = func(context.Context, string) ([]string, error) { return nil, nil }
	f, h := firewalldHost(t, w.fw, h)
	r.Registry = vpnRegistry(t, w.fw, h)
	for name, set := range map[string]func(on bool){
		"zone": func(on bool) {
			zone := f.layers[layerPermanent].objects["--zone=public"]
			zone["interfaces"] = []string{"eth0"}
			if on {
				zone["interfaces"] = []string{"eth0", "wg0"}
			}
		},
		"direct rule": func(on bool) {
			f.layers[layerRuntime].direct = nil
			if on {
				f.layers[layerRuntime].direct = []string{"ipv4 filter INPUT 0 -i wg0 -j ACCEPT"}
			}
		},
	} {
		set(true)
		if _, err := r.Apply(t.Context(), ActionVPNTakeOver, takeHubArgs, nil); err == nil || !strings.Contains(err.Error(), "no longer apply") {
			t.Errorf("%s: %v", name, err)
		}
		set(false)
	}
	// A range opened the port before; it stays as it is, also after the removal.
	f.open(layerRuntime, "51000-52000/udp")
	f.open(layerPermanent, "51000-52000/udp")
	before := f.snapshot()
	e := applyOK(t, r, ActionVPNTakeOver, takeHubArgs...)
	checkPolicyWorld(t, "take over", f, false)
	if strings.Contains(e.Sentence, "ufw") {
		t.Errorf("sentence %s", e.Sentence)
	}
	undoOK(t, r, e.ID)
	assertSame(t, "undo", f, before)
	applyOK(t, r, ActionVPNTakeOver, takeHubArgs...)
	applyOK(t, r, ActionVPNHubRemove)
	assertSame(t, "removal", f, before)
}

func TestVPNForwardingStateOfUFWStaysAsItWas(t *testing.T) {
	w, r := newVPNFixture(t)
	e := applyOK(t, r, ActionVPNHubSetup, setupArgs...)
	if !strings.Contains(string(e.Previous), `{"kind":"vpn-route","state":{"network":"10.99.0.0/24","add":true}}`) {
		t.Errorf("recorded state %s", e.Previous)
	}
	h := w.host()
	for state, ok := range map[string]bool{
		`{"network":"10.99.0.0/24","add":true}`:                            true,
		`{"network":"10.99.0.0/24","add":true,"firewall":"firewalld"}`:     true,
		`{"network":"10.99.0.0/24","add":true,"firewall":"other"}`:         false,
		`{"network":"10.99.0.0/24 ANY","add":true,"firewall":"firewalld"}`: false,
	} {
		if _, err := h.inversePart(recipePartState{Kind: vpnPartRoute, State: []byte(state)}); (err == nil) != ok {
			t.Errorf("%s: %v", state, err)
		}
	}
	for _, argv := range [][]string{{stepVPNFirewalld}, {stepVPNFirewalld, "forward-on"}, {stepVPNFirewalld, "internet-off", "8.8.8.0/24"}} {
		if err := runVPNFirewalldStep(Command{Argv: argv, Builtin: true}); err == nil {
			t.Errorf("accepted %q", argv)
		}
	}
}
