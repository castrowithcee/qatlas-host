package hostchange

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

// takeWorld is the invented host of vpnWorld with a WireGuard set up by hand as wg0: it plays systemd per unit, so
// the unit of the old interface and the one of qhost are told apart.
type takeWorld struct {
	*vpnWorld
	units map[string]*takeUnit
	// live are the peers of the running interface wg0 beyond those of its file.
	live []string
}

type takeUnit struct{ active, enabled bool }

func (w *takeWorld) unit(name string) *takeUnit {
	if w.units[name] == nil {
		w.units[name] = &takeUnit{}
	}
	return w.units[name]
}

func (w *takeWorld) Run(ctx context.Context, c Command) ([]byte, error) {
	switch {
	case c.Builtin && c.Argv[0] == stepVPNTakeOver:
		w.calls = append(w.calls, c.Display())
		return nil, runVPNTakeOverStep(c)
	case !c.Builtin && c.Argv[0] == "systemctl":
		w.calls = append(w.calls, c.Display())
		name := c.Argv[len(c.Argv)-1]
		u, now := w.unit(name), slices.Contains(c.Argv, "--now")
		switch c.Argv[1] {
		case "enable":
			u.enabled, u.active = true, u.active || now
		case "disable":
			u.enabled, u.active = false, u.active && !now
		case "start", "stop":
			u.active = c.Argv[1] == "start"
		}
		iface := w.fw.path("sys/class/net/" + strings.TrimSuffix(strings.TrimPrefix(name, strings.TrimSuffix(vpnhub.UnitOf(""), ".service")), ".service"))
		if u.active {
			return nil, os.MkdirAll(iface, 0o755)
		}
		return nil, os.RemoveAll(iface)
	}
	return w.vpnWorld.Run(ctx, c)
}

func (w *takeWorld) show(_ context.Context, argv []string) ([]byte, []byte, error) {
	u := w.unit(argv[len(argv)-1])
	active, boot := "inactive", "disabled"
	if u.active {
		active = "active"
	}
	if u.enabled {
		boot = "enabled"
	}
	return []byte("LoadState=loaded\nActiveState=" + active + "\nSubState=exited\nUnitFileState=" + boot + "\nType=oneshot\n"), nil, nil
}

// newTakeOverFixture sets up wg0 with conf, running and enabled as its unit; the private key is made at run time.
func newTakeOverFixture(t *testing.T, conf func(priv string) string) (*takeWorld, *Runner) {
	t.Helper()
	vw, vr := newVPNFixture(t)
	w := &takeWorld{vpnWorld: vw, units: map[string]*takeUnit{vpnhub.UnitOf("wg0"): {active: true, enabled: true}}}
	h := vw.host()
	h.Services = hostservices.Reader{Exec: w.show}
	h.LivePeers = func(_ context.Context, iface string) ([]string, error) {
		if iface != "wg0" {
			return nil, errors.New("demo: no such interface")
		}
		return w.live, nil
	}
	reg := NewRegistry()
	if err := RegisterFirewallActions(reg, vw.fw.host()); err != nil {
		t.Fatal(err)
	}
	if err := RegisterVPNActions(reg, h); err != nil {
		t.Fatal(err)
	}
	priv, _ := wgGenKey()
	if err := os.WriteFile(vw.fw.path(vpnhub.ConfigPathOf("wg0")), []byte(conf(priv)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(vw.fw.path("sys/class/net/wg0"), 0o755); err != nil {
		t.Fatal(err)
	}
	return w, &Runner{Registry: reg, Journal: vr.Journal, Exec: w, SudoUID: 1000, Now: vr.Now}
}

func takeKey() string {
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	return base64.StdEncoding.EncodeToString(raw)
}

func takeHubConf(peers ...string) func(string) string {
	return func(priv string) string {
		out := "[Interface]\nAddress = 10.99.0.1/24\nListenPort = 51820\nPrivateKey = " + priv + "\n"
		for i, k := range peers {
			out += "\n[Peer]\nPublicKey = " + k + "\nAllowedIPs = 10.99.0." + string(rune('2'+i)) + "/32\n"
		}
		return out
	}
}

func takeMemberConf(priv string) string {
	return "[Interface]\nAddress = 10.99.0.7/24\nPrivateKey = " + priv + "\n\n[Peer]\nPublicKey = " + takeKey() +
		"\nEndpoint = vpn.example.org:51820\nAllowedIPs = 10.99.0.0/24\nPersistentKeepalive = 25\n"
}

var takeHubArgs = []string{"wg0", "vpn.example.org", "10.99.0.0/24", "51820"}

func TestVPNTakeOverOfAHubAndItsUndo(t *testing.T) {
	peer := takeKey()
	w, r := newTakeOverFixture(t, takeHubConf(peer))
	conf, rules := w.read(t, vpnhub.ConfigPathOf("wg0")), w.read(t, "etc/ufw/user.rules")
	res, err := r.Apply(t.Context(), ActionVPNTakeOver, takeHubArgs, nil)
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed {
		t.Fatalf("%v %+v", err, res.Entry)
	}
	assertTakenOverHub(t, w, conf, peer)
	assertNoPrivateKeys(t, w.vpnWorld)
	undone, err := r.Undo(t.Context(), res.Entry.ID)
	if err != nil || undone.Entry.Result != ResultApplied {
		t.Fatalf("undo: %v %s", err, undone.Entry.Error)
	}
	if w.read(t, vpnhub.ConfigPathOf("wg0")) != conf || w.exists(vpnhub.ConfigPath) || w.exists(vpnhub.StatePath) || w.exists(vpnhub.SysctlPath) {
		t.Error("the files are not back as they were")
	}
	assertUnits(t, w, true)
	if w.read(t, "etc/ufw/user.rules") != rules || w.forward != "0" {
		t.Error("the firewall is not back as it was")
	}
}

func assertTakenOverHub(t *testing.T, w *takeWorld, conf, peer string) {
	t.Helper()
	if w.exists(vpnhub.ConfigPathOf("wg0")) || w.read(t, vpnhub.ConfigPath) != conf {
		t.Error("the configuration did not move unchanged")
	}
	assertUnits(t, w, false)
	pub, _ := vpnhub.PublicKey(w.keys[0])
	st, err := vpnhub.Read(w.fw.path(vpnhub.StatePath))
	if err != nil || st.Hub == nil || st.Hub.DNSName != "vpn.example.org" || st.Hub.PublicKey != pub || len(st.Members) != 1 ||
		st.Members[0].Name != "peer-10-99-0-2" || st.Members[0].PublicKey != peer || st.Hub.PortKept {
		t.Fatalf("state %+v %v", st, err)
	}
	if !hasRoute(t, w) || !slices.Contains(w.fw.list(t), hostfirewall.OpenPort{Port: 51820, Protocol: "udp", Reason: "WireGuard"}) || w.forward != "1" {
		t.Error("the firewall parts of the hub are missing")
	}
}

// assertUnits checks that the unit of wg0 runs and starts at boot when oldOn, and the unit of qhost otherwise.
func assertUnits(t *testing.T, w *takeWorld, oldOn bool) {
	t.Helper()
	old, own := *w.unit(vpnhub.UnitOf("wg0")), *w.unit(vpnhub.Unit)
	if old != (takeUnit{oldOn, oldOn}) || own != (takeUnit{!oldOn, !oldOn}) {
		t.Errorf("units: old %+v, qhost %+v", old, own)
	}
}

func hasRoute(t *testing.T, w *takeWorld) bool {
	return strings.Contains(w.read(t, "etc/ufw/user.rules"), "route:allow any any 10.99.0.0/24 any 10.99.0.0/24 in_qhost0!out_qhost0")
}

func TestVPNTakeOverKeepsAPortThatWasOpen(t *testing.T) {
	w, r := newTakeOverFixture(t, takeHubConf())
	open := "### tuple ### allow udp 51820 0.0.0.0/0 any 0.0.0.0/0 in\n"
	_ = os.WriteFile(w.fw.path("etc/ufw/user.rules"), []byte(open), 0o600)
	res, err := r.Apply(t.Context(), ActionVPNTakeOver, takeHubArgs, nil)
	if err != nil {
		t.Fatal(err)
	}
	if st, _ := vpnhub.Read(w.fw.path(vpnhub.StatePath)); st.Hub == nil || !st.Hub.PortKept {
		t.Fatalf("the state does not keep the port: %+v", st.Hub)
	}
	if _, err := r.Undo(t.Context(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if got := w.read(t, "etc/ufw/user.rules"); !strings.HasPrefix(got, strings.TrimSpace(open)) || hasRoute(t, w) {
		t.Errorf("rules after the undo:\n%s", got)
	}
}

func TestVPNHubRemoveAfterTakeOverLeavesAPortOpenThatWasOpen(t *testing.T) {
	w, r := newTakeOverFixture(t, takeHubConf())
	open := "### tuple ### allow udp 51820 0.0.0.0/0 any 0.0.0.0/0 in\n"
	_ = os.WriteFile(w.fw.path("etc/ufw/user.rules"), []byte(open), 0o600)
	if _, err := r.Apply(t.Context(), ActionVPNTakeOver, takeHubArgs, nil); err != nil {
		t.Fatal(err)
	}
	res, err := r.Apply(t.Context(), ActionVPNHubRemove, nil, nil)
	if err != nil || res.Entry.Check != CheckPassed || !strings.Contains(res.Entry.Sentence, "leave port 51820 (udp) open") {
		t.Fatalf("%v %+v", err, res.Entry)
	}
	if got := w.read(t, "etc/ufw/user.rules"); strings.TrimSpace(got) != strings.TrimSpace(open) || w.exists(vpnhub.StatePath) {
		t.Errorf("rules after the removal:\n%s", got)
	}
}

func TestVPNHubRemoveAfterTakeOverClosesThePortQhostOpened(t *testing.T) {
	w, r := newTakeOverFixture(t, takeHubConf())
	rules := w.read(t, "etc/ufw/user.rules")
	if _, err := r.Apply(t.Context(), ActionVPNTakeOver, takeHubArgs, nil); err != nil {
		t.Fatal(err)
	}
	if res, err := r.Apply(t.Context(), ActionVPNHubRemove, nil, nil); err != nil || !strings.Contains(res.Entry.Sentence, "close port 51820") {
		t.Fatalf("%v", err)
	}
	if got := w.read(t, "etc/ufw/user.rules"); got != rules {
		t.Errorf("rules after the removal:\n%s", got)
	}
}

func TestVPNTakeOverOfAMemberAndItsUndo(t *testing.T) {
	w, r := newTakeOverFixture(t, takeMemberConf)
	res, err := r.Apply(t.Context(), ActionVPNTakeOver, []string{"wg0"}, nil)
	if err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("%v %+v", err, res.Entry)
	}
	st, _ := vpnhub.Read(w.fw.path(vpnhub.StatePath))
	if st.Membership == nil || !st.Membership.TakenOver() || st.Membership.HubDNSName != "vpn.example.org" || st.Membership.Address != "10.99.0.7/24" {
		t.Fatalf("state %+v", st)
	}
	for _, c := range w.calls {
		if strings.Contains(c, "ufw") || strings.Contains(c, "sysctl") {
			t.Errorf("a member touches the firewall: %s", c)
		}
	}
	assertNoPrivateKeys(t, w.vpnWorld)
	if _, err := r.Undo(t.Context(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if !w.exists(vpnhub.ConfigPathOf("wg0")) || w.exists(vpnhub.StatePath) || !w.unit(vpnhub.UnitOf("wg0")).active {
		t.Error("the member is not back as it was")
	}
}

func TestVPNTakeOverRefusesBeforeAnythingChanges(t *testing.T) {
	cases := map[string]struct {
		conf    func(string) string
		prepare func(*takeWorld)
		args    []string
		want    string
	}{
		"member as hub":   {takeMemberConf, nil, takeHubArgs, "is a member, not a hub"},
		"hub as member":   {takeHubConf(), nil, []string{"wg0"}, "is a hub, not a member"},
		"other port":      {takeHubConf(), nil, []string{"wg0", "vpn.example.org", "10.99.0.0/24", "51999"}, "start again"},
		"post up":         {func(p string) string { return takeHubConf()(p) + "PostUp = true\n" }, nil, takeHubArgs, "PostUp"},
		"readable":        {takeHubConf(), func(w *takeWorld) { _ = os.Chmod(w.fw.path(vpnhub.ConfigPathOf("wg0")), 0o644) }, takeHubArgs, "chmod 600"},
		"up by hand":      {takeHubConf(), func(w *takeWorld) { w.unit(vpnhub.UnitOf("wg0")).active = false }, takeHubArgs, "wg-quick down"},
		"qhost0 is there": {takeHubConf(), func(w *takeWorld) { _ = os.WriteFile(w.fw.path(vpnhub.ConfigPath), nil, 0o600) }, takeHubArgs, "exists already"},
		"ufw names it": {takeHubConf(), func(w *takeWorld) {
			_ = os.WriteFile(w.fw.path("etc/ufw/user.rules"), []byte("### tuple ### allow tcp 22 0.0.0.0/0 any 0.0.0.0/0 in_wg0 comment=61\n"), 0o600)
		}, takeHubArgs, "rule for the interface wg0"},
		"unsaved peer": {takeHubConf(), func(w *takeWorld) { w.live = []string{takeKey()} }, takeHubArgs, "wg-quick save wg0"},
		"no config":    {takeHubConf(), nil, []string{"wg1"}, "does not exist"},
		"qhost0":       {takeHubConf(), nil, []string{vpnhub.Interface}, "already"},
		"bad name":     {takeHubConf(), nil, []string{"-wg0"}, "not the name"},
		"two args":     {takeHubConf(), nil, []string{"wg0", "vpn.example.org"}, "needs the interface"},
		"public net":   {takeHubConf(), nil, []string{"wg0", "vpn.example.org", "8.8.8.0/24", "51820"}, "not a private network"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			w, r := newTakeOverFixture(t, c.conf)
			if c.prepare != nil {
				c.prepare(w)
			}
			before := w.read(t, vpnhub.ConfigPathOf("wg0"))
			_, err := r.Apply(t.Context(), ActionVPNTakeOver, c.args, nil)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err %v, want %q", err, c.want)
			}
			if len(w.calls) != 0 || w.read(t, vpnhub.ConfigPathOf("wg0")) != before || w.exists(vpnhub.StatePath) {
				t.Errorf("the host changed: %v", w.calls)
			}
			if strings.Contains(err.Error(), w.keys[0]) {
				t.Error("the error holds the private key")
			}
		})
	}
}
