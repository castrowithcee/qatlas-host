package hostchange

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/netip"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

// reload plays systemctl reload of the hub: wg syncconf gives the running interface the peers of the configuration.
func (w *vpnWorld) reload() ([]byte, error) {
	if w.failReload {
		return []byte("Job failed"), errors.New("exit status 1")
	}
	data, _ := os.ReadFile(w.fw.path(vpnhub.ConfigPath))
	w.peers = map[string]string{}
	key := ""
	for _, line := range strings.Split(string(data), "\n") {
		k, v, _ := strings.Cut(line, " = ")
		switch {
		case line == "[Peer]":
			key = ""
		case k == "PublicKey":
			key = v
		case k == "AllowedIPs" && key != "":
			w.peers[key] = v
		}
	}
	return nil, nil
}

// iptables plays "iptables -w -t nat -A|-D <rule>": -D of a rule that is not there fails, as it does on a host.
func (w *vpnWorld) iptables(argv []string) ([]byte, error) {
	rule := strings.Join(argv[5:], " ")
	if argv[4] == "-A" {
		w.nat = append(w.nat, rule)
		return nil, nil
	}
	if i := slices.Index(w.nat, rule); i >= 0 {
		w.nat = slices.Delete(w.nat, i, i+1)
		return nil, nil
	}
	return []byte("iptables: Bad rule"), errors.New("exit status 1")
}

// hubForDevices sets a hub up whose runner shows the live output in out and keeps what reaches the action log.
func hubForDevices(t *testing.T) (*vpnWorld, *Runner, *bytes.Buffer, *[]AuditEntry) {
	t.Helper()
	useInviteClock(t, inviteNowFixed)
	w, r := newVPNFixture(t)
	if _, err := r.Apply(t.Context(), ActionVPNHubSetup, setupArgs, nil); err != nil {
		t.Fatal(err)
	}
	out, audit := &bytes.Buffer{}, &[]AuditEntry{}
	r.Live = out
	r.Record = func(a AuditEntry) error { *audit = append(*audit, a); return nil }
	return w, r, out, audit
}

func addDeviceOK(t *testing.T, r *Runner, args ...string) Entry {
	t.Helper()
	res, err := r.Apply(t.Context(), ActionVPNDeviceAdd, args, nil)
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed || !res.Entry.Reversible {
		t.Fatalf("add %v: %v %+v", args, err, res.Entry)
	}
	return res.Entry
}

func TestVPNDeviceWithAKeyOfQhostShowsItOnceAndKeepsItNowhere(t *testing.T) {
	w, r, out, audit := hubForDevices(t)
	addDeviceOK(t, r, "phone", DeviceReachVPN)
	if len(w.keys) != 2 {
		t.Fatalf("keys made: %d", len(w.keys))
	}
	private := w.keys[1]
	public, _ := vpnhub.PublicKey(private)
	hubKey, _ := vpnhub.PublicKey(w.keys[0])
	want := "[Interface]\nAddress = 10.99.0.2/24\nPrivateKey = " + private + "\n\n[Peer]\nPublicKey = " + hubKey +
		"\nEndpoint = vpn.example.org:51820\nAllowedIPs = 10.99.0.0/24\nPersistentKeepalive = 25\n"
	if out.String() != want {
		t.Errorf("output:\n%s", out)
	}
	if w.peers[public] != "10.99.0.2/32" || !strings.Contains(w.read(t, vpnhub.ConfigPath), "# qhost device phone\nPublicKey = "+public+"\n") {
		t.Errorf("peer: %v\n%s", w.peers, w.read(t, vpnhub.ConfigPath))
	}
	st, _ := vpnhub.Read(w.fw.path(vpnhub.StatePath))
	if len(st.Members) != 1 || !st.Members[0].Device || st.Members[0].Internet || st.Members[0].PublicKey != public || st.Hub.PublicKey != hubKey {
		t.Errorf("state %+v", st)
	}
	// The hub keeps its own key in its configuration, never the key of the device.
	if strings.Contains(w.read(t, vpnhub.ConfigPath), private) {
		t.Error("the private key of the device is in the configuration of the hub")
	}
	w.keys = w.keys[1:]
	assertNoPrivateKeys(t, w)
	raw, _ := json.Marshal(*audit)
	if strings.Contains(string(raw), private) {
		t.Error("the private key of the device reached the action log")
	}
}

// egress reports the NAT rules on the running interface, whether the configuration of the hub keeps NAT and whether ufw
// has the route rule to the outside.
func (w *vpnWorld) egress(t *testing.T) (int, bool, bool) {
	t.Helper()
	n := netip.MustParsePrefix(vpnhub.DefaultNetwork)
	route, err := hasUFWRoute(w.fw.host().Env.FS, n, true)
	if err != nil {
		t.Fatal(err)
	}
	return len(w.nat), w.exists(vpnhub.ConfigPath) && vpnhub.HasNAT([]byte(w.read(t, vpnhub.ConfigPath)), n), route
}

func checkEgress(t *testing.T, w *vpnWorld, step string, rules int, on bool) {
	t.Helper()
	if n, conf, route := w.egress(t); n != rules || conf != on || route != on {
		t.Errorf("%s: %d NAT rules, NAT in the configuration %v, route rule %v", step, n, conf, route)
	}
}

func TestVPNDeviceForTheInternetTurnsNATOnWithTheFirstAndOffWithTheLast(t *testing.T) {
	w, r, out, _ := hubForDevices(t)
	addDeviceOK(t, r, "phone", DeviceReachVPN)
	checkEgress(t, w, "a device of the network", 0, false)
	out.Reset()
	first := addDeviceOK(t, r, "laptop", DeviceReachInternet, "192.0.2.53")
	if !strings.Contains(out.String(), "AllowedIPs = 0.0.0.0/0\n") || !strings.Contains(out.String(), "\nDNS = 192.0.2.53\n") ||
		!strings.Contains(first.Sentence, "first device that uses the internet") || strings.Contains(first.Sentence, "does not set up") {
		t.Errorf("output %s\nsentence %s", out, first.Sentence)
	}
	checkEgress(t, w, "first internet device", 1, true)
	second := addDeviceOK(t, r, "tablet", DeviceReachInternet, "192.0.2.53")
	if strings.Contains(strings.Join(second.Commands, "\n"), "iptables") {
		t.Errorf("the second internet device touches NAT: %v", second.Commands)
	}
	checkEgress(t, w, "second internet device", 1, true)
	if _, err := r.Apply(t.Context(), ActionVPNMemberRemove, []string{"laptop"}, nil); err != nil {
		t.Fatal(err)
	}
	checkEgress(t, w, "one internet device left", 1, true)
	last, err := r.Apply(t.Context(), ActionVPNMemberRemove, []string{"tablet"}, nil)
	if err != nil || last.Entry.Result != ResultApplied {
		t.Fatalf("remove the last: %v %+v", err, last.Entry)
	}
	checkEgress(t, w, "no internet device left", 0, false)
	if u, err := r.Undo(t.Context(), last.Entry.ID); err != nil || u.Entry.Result != ResultApplied {
		t.Fatalf("undo: %v %+v", err, u.Entry)
	}
	checkEgress(t, w, "undo of the removal of the last", 1, true)
	if st, _ := vpnhub.Read(w.fw.path(vpnhub.StatePath)); st.InternetDevices() != 1 {
		t.Errorf("state %+v", st)
	}
}

func TestVPNDeviceForTheInternetLeavesNoRuleAfterUndoOrHubRemoval(t *testing.T) {
	w, r, _, _ := hubForDevices(t)
	conf := w.read(t, vpnhub.ConfigPath)
	added := addDeviceOK(t, r, "laptop", DeviceReachInternet, "192.0.2.53")
	if u, err := r.Undo(t.Context(), added.ID); err != nil || u.Entry.Result != ResultApplied {
		t.Fatalf("undo: %v %+v", err, u.Entry)
	}
	checkEgress(t, w, "undo", 0, false)
	if w.read(t, vpnhub.ConfigPath) != conf {
		t.Errorf("configuration:\n%s", w.read(t, vpnhub.ConfigPath))
	}
	addDeviceOK(t, r, "laptop", DeviceReachInternet, "192.0.2.53")
	if res, err := r.Apply(t.Context(), ActionVPNHubRemove, nil, nil); err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("hub remove: %v %+v", err, res.Entry)
	}
	checkEgress(t, w, "hub removed", 0, false)
	if has, _ := hasUFWRoute(w.fw.host().Env.FS, netip.MustParsePrefix(vpnhub.DefaultNetwork), false); has || w.exists(vpnhub.ConfigPath) {
		t.Error("the hub is still there")
	}
}

func TestVPNDeviceForTheInternetNeedsADNSServer(t *testing.T) {
	w, r, _, _ := hubForDevices(t)
	calls := len(w.calls)
	for _, args := range [][]string{
		{"laptop", DeviceReachInternet}, {"laptop", DeviceReachInternet, "dns.example.org"}, {"laptop", DeviceReachInternet, vpnDemoPublicKey(t)},
		{"laptop", DeviceReachInternet, "192.0.2.53\nPostUp = x"}, {"laptop", DeviceReachVPN, "192.0.2.53"},
	} {
		if _, err := r.Apply(t.Context(), ActionVPNDeviceAdd, args, nil); err == nil {
			t.Errorf("accepted %q", args)
		}
	}
	if len(w.calls) != calls {
		t.Error("a refused device changed the hub")
	}
}

func TestVPNDeviceWithItsOwnKey(t *testing.T) {
	w, r, out, _ := hubForDevices(t)
	own := vpnDemoPublicKey(t)
	made := len(w.keys)
	addDeviceOK(t, r, "tablet", DeviceReachVPN, own)
	if len(w.keys) != made || strings.Contains(out.String(), "PrivateKey =") || !strings.Contains(out.String(), "# PrivateKey: made by the WireGuard app") {
		t.Errorf("keys %d, output:\n%s", len(w.keys), out)
	}
	if w.peers[own] != "10.99.0.2/32" {
		t.Errorf("peers %v", w.peers)
	}
}

func vpnDemoPublicKey(t *testing.T) string {
	t.Helper()
	private, err := wgGenKey()
	if err != nil {
		t.Fatal(err)
	}
	key, err := vpnhub.PublicKey(private)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func TestVPNDeviceRefusesAWrongKeyOrName(t *testing.T) {
	w, r, _, _ := hubForDevices(t)
	hubKey, _ := vpnhub.PublicKey(w.keys[0])
	addDeviceOK(t, r, "phone", DeviceReachVPN)
	st, _ := vpnhub.Read(w.fw.path(vpnhub.StatePath))
	taken := st.Members[0].PublicKey
	conf, state, calls := w.read(t, vpnhub.ConfigPath), w.read(t, vpnhub.StatePath), len(w.calls)
	for _, args := range [][]string{
		{"tablet", DeviceReachVPN, "nokey"}, {"tablet", DeviceReachVPN, hubKey[:43]}, {"tablet", DeviceReachVPN, hubKey + "\nEndpoint = x"},
		{"tablet", DeviceReachVPN, " " + hubKey}, {"tablet", DeviceReachVPN, hubKey}, {"tablet", DeviceReachVPN, taken},
		{"phone", DeviceReachVPN}, {"Tablet", DeviceReachVPN}, {"tablet", "all"}, {"tablet"},
	} {
		if _, err := r.Apply(t.Context(), ActionVPNDeviceAdd, args, nil); err == nil {
			t.Errorf("accepted %q", args)
		}
	}
	if w.read(t, vpnhub.ConfigPath) != conf || w.read(t, vpnhub.StatePath) != state || len(w.calls) != calls {
		t.Error("a refused device changed the hub")
	}
}

func TestVPNDeviceRemoveTakesThePeerOutAndAddIsUndone(t *testing.T) {
	w, r, _, _ := hubForDevices(t)
	conf, state := w.read(t, vpnhub.ConfigPath), w.read(t, vpnhub.StatePath)
	added := addDeviceOK(t, r, "phone", DeviceReachVPN)
	public, _ := vpnhub.PublicKey(w.keys[1])
	removed, err := r.Apply(t.Context(), ActionVPNMemberRemove, []string{"phone"}, nil)
	if err != nil || removed.Entry.Result != ResultApplied || !strings.Contains(removed.Entry.Sentence, "Remove the device phone") {
		t.Fatalf("remove: %v %+v", err, removed.Entry)
	}
	if len(w.peers) != 0 || strings.Contains(w.read(t, vpnhub.ConfigPath), public) || strings.Contains(w.read(t, vpnhub.StatePath), public) {
		t.Fatalf("the device is still there: %v\n%s", w.peers, w.read(t, vpnhub.ConfigPath))
	}
	if u, err := r.Undo(t.Context(), removed.Entry.ID); err != nil || u.Entry.Result != ResultApplied || w.peers[public] == "" {
		t.Fatalf("undo of the removal: %v %+v", err, u.Entry)
	}
	if u, err := r.Undo(t.Context(), added.ID); err != nil || u.Entry.Result != ResultApplied {
		t.Fatalf("undo of the add: %v %+v", err, u.Entry)
	}
	if w.read(t, vpnhub.ConfigPath) != conf || w.read(t, vpnhub.StatePath) != state || len(w.peers) != 0 {
		t.Errorf("the hub is not back:\n%s\n%s", w.read(t, vpnhub.ConfigPath), w.read(t, vpnhub.StatePath))
	}
}

func TestVPNDeviceNeedsARunningHubAndAFailedReloadTakesItBack(t *testing.T) {
	w, r, _, _ := hubForDevices(t)
	conf, state := w.read(t, vpnhub.ConfigPath), w.read(t, vpnhub.StatePath)
	iface := w.fw.path("sys/class/net/" + vpnhub.Interface)
	if err := os.RemoveAll(iface); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Apply(t.Context(), ActionVPNDeviceAdd, []string{"phone", DeviceReachVPN}, nil); err == nil || !strings.Contains(err.Error(), "does not run") {
		t.Fatalf("add without a running hub: %v", err)
	}
	if err := os.MkdirAll(iface, 0o755); err != nil {
		t.Fatal(err)
	}
	w.failReload = true
	res, err := r.Apply(t.Context(), ActionVPNDeviceAdd, []string{"phone", DeviceReachVPN}, nil)
	if err != nil || res.Entry.Result != ResultRestored {
		t.Fatalf("failed reload: %v %+v", err, res.Entry)
	}
	if w.read(t, vpnhub.ConfigPath) != conf || w.read(t, vpnhub.StatePath) != state || strings.Contains(res.Entry.Error, w.keys[1]) {
		t.Errorf("the hub is not back:\n%s\n%s", w.read(t, vpnhub.ConfigPath), w.read(t, vpnhub.StatePath))
	}
}

func TestVPNDeviceStepRefusesWrongArguments(t *testing.T) {
	key := strings.Repeat("A", 43) + "="
	for _, argv := range [][]string{
		{stepVPNDevice}, {stepVPNDevice, "add", "phone", "10.99.0.2", "vpn", key, "x"}, {stepVPNDevice, "add", "Phone", "10.99.0.2", "vpn"},
		{stepVPNDevice, "add", "phone", "10.99.0.2/24", "vpn"}, {stepVPNDevice, "add", "phone", "10.99.0.2", "all"},
		{stepVPNDevice, "add", "phone", "10.99.0.2", "vpn", key + "\n"}, {stepVPNDevice, "peer", "../x"}, {stepVPNDevice, "drop", "phone"},
		{stepVPNDevice, "add", "phone", "10.99.0.2", "internet"}, {stepVPNDevice, "add", "phone", "10.99.0.2", "internet", "x.example"},
		{stepVPNDevice, "nat", "on", "10.99.0.1/24"}, {stepVPNDevice, "nat", "maybe", "10.99.0.0/24"}, {stepVPNDevice, "nat", "on", "8.8.8.0/24"},
	} {
		if out, err := runVPNDeviceStep(Command{Argv: argv, Builtin: true}); err == nil || out != nil || !strings.Contains(err.Error(), "wrong arguments") {
			t.Errorf("accepted %q: %v", argv, err)
		}
	}
}
