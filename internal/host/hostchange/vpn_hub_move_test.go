package hostchange

import (
	"bytes"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

// movePassword is made up for the tests only.
const movePassword = "correct horse battery"

// oldHub is a hub with a host (web-1), a device of the network (phone) and a device with internet (laptop), and the package
// that vpn.hub-export made of it, as the command receives it.
func oldHub(t *testing.T) (hub *vpnWorld, pkg []byte) {
	t.Helper()
	hub, hr, inv := hubWithInvitation(t)
	member, _, ans, _ := joined(t, inv)
	_ = member
	hub.at()
	if _, err := hr.Apply(t.Context(), ActionVPNMemberAdd, []string{ans.String()}, nil); err != nil {
		t.Fatal(err)
	}
	addDeviceOK(t, hr, "phone", DeviceReachVPN)
	addDeviceOK(t, hr, "laptop", DeviceReachInternet, "192.0.2.53")
	var out bytes.Buffer
	hr.Live = &out
	res, err := hr.Apply(t.Context(), ActionVPNHubExport, nil, []byte(movePassword))
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.Reversible {
		t.Fatalf("export: %v %+v", err, res.Entry)
	}
	for _, where := range append([]string{res.Entry.Sentence, string(res.Entry.Previous), strings.Join(hub.calls, "\n")}, res.Entry.Commands...) {
		if strings.Contains(where, hub.keys[0]) || strings.Contains(where, movePassword) {
			t.Fatalf("the key or the password appears in the record: %.100s", where)
		}
	}
	return hub, out.Bytes()
}

func importArgs(t *testing.T, pkg []byte) []string {
	t.Helper()
	m, err := vpnhub.OpenMove(pkg, []byte(movePassword))
	if err != nil {
		t.Fatal(err)
	}
	return MoveArgs(m)
}

func TestVPNHubMoveGivesTheNewHubTheSameKeyAndMembers(t *testing.T) {
	old, pkg := oldHub(t)
	if bytes.Contains(pkg, []byte(old.keys[0])) || !bytes.HasPrefix(pkg, []byte(vpnhub.MovePrefix)) {
		t.Fatalf("the package is not encrypted text: %.60s", pkg)
	}
	oldConf, oldState := old.read(t, vpnhub.ConfigPath), old.read(t, vpnhub.StatePath)
	nw, nr := newVPNFixture(t)
	secret, _ := MoveSecret(pkg, []byte(movePassword))
	res, err := nr.Apply(t.Context(), ActionVPNHubImport, importArgs(t, pkg), secret)
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed || !res.Entry.Reversible {
		t.Fatalf("import: %v %+v", err, res.Entry)
	}
	if len(nw.keys) != 0 {
		t.Error("the new hub made a key instead of taking the old one")
	}
	checkMoved(t, nw, oldConf, oldState)
	if strings.Contains(strings.Join(nw.calls, "\n")+res.Entry.Sentence+string(res.Entry.Previous), old.keys[0]) ||
		strings.Contains(strings.Join(res.Entry.Commands, "\n"), movePassword) {
		t.Error("the key or the password appears outside the configuration")
	}
}

// checkMoved says that the new hub has the configuration of the old one, mode 0600, and its state with the same members.
func checkMoved(t *testing.T, nw *vpnWorld, oldConf, oldState string) {
	t.Helper()
	if got := nw.read(t, vpnhub.ConfigPath); got != oldConf {
		t.Errorf("configuration differs:\n%s\n---\n%s", got, oldConf)
	}
	if fi, _ := os.Stat(nw.fw.path(vpnhub.ConfigPath)); fi.Mode().Perm() != 0o600 {
		t.Errorf("config mode %v", fi.Mode().Perm())
	}
	got, _ := vpnhub.ParseState([]byte(nw.read(t, vpnhub.StatePath)))
	want, _ := vpnhub.ParseState([]byte(oldState))
	if got.Hub == nil || *got.Hub != *want.Hub || len(got.Members) != 3 || !slices.Equal(got.Members, want.Members) {
		t.Errorf("state differs:\n%+v\n---\n%+v", got, want)
	}
	if !nw.active || !nw.exists(vpnhub.SysctlPath) {
		t.Error("the new hub does not run or forward")
	}
	if n, conf, route := nw.egress(t); n != 0 || !conf || !route {
		t.Errorf("internet device: %d NAT rules, NAT in configuration %v, route %v", n, conf, route)
	}
}

func TestVPNHubMoveWithAWrongPasswordChangesNothing(t *testing.T) {
	_, pkg := oldHub(t)
	nw, nr := newVPNFixture(t)
	secret, _ := MoveSecret(pkg, []byte("another wrong one"))
	res, err := nr.Apply(t.Context(), ActionVPNHubImport, importArgs(t, pkg), secret)
	if err == nil && res.Entry.Result == ResultApplied {
		t.Fatal("a wrong password was accepted")
	}
	for _, p := range []string{vpnhub.ConfigPath, vpnhub.StatePath, vpnhub.SysctlPath} {
		if nw.exists(p) {
			t.Errorf("%s exists after a refused import", p)
		}
	}
	if strings.Contains(res.Entry.Error, "another wrong one") || nw.active {
		t.Errorf("error %q", res.Entry.Error)
	}
}

func TestVPNHubMoveIsUndone(t *testing.T) {
	_, pkg := oldHub(t)
	nw, nr := newVPNFixture(t)
	secret, _ := MoveSecret(pkg, []byte(movePassword))
	res, err := nr.Apply(t.Context(), ActionVPNHubImport, importArgs(t, pkg), secret)
	if err != nil || res.Entry.Result != ResultApplied {
		t.Fatal(err, res.Entry)
	}
	if u, err := nr.Undo(t.Context(), res.Entry.ID); err != nil || u.Entry.Result != ResultApplied {
		t.Fatalf("undo: %v %+v", err, u.Entry)
	}
	for _, p := range []string{vpnhub.ConfigPath, vpnhub.StatePath, vpnhub.SysctlPath} {
		if nw.exists(p) {
			t.Errorf("%s is still there after the undo", p)
		}
	}
	if _, _, route := nw.egress(t); route {
		t.Error("the route rule for the internet stays")
	}
}

func TestVPNHubMoveRefusals(t *testing.T) {
	old, pkg := oldHub(t)
	secret, _ := MoveSecret(pkg, []byte(movePassword))
	args := importArgs(t, pkg)
	_, hr := newVPNFixture(t)
	if _, err := hr.Apply(t.Context(), ActionVPNHubSetup, setupArgs, nil); err != nil {
		t.Fatal(err)
	}
	if res, err := hr.Apply(t.Context(), ActionVPNHubImport, args, secret); err == nil && res.Entry.Result == ResultApplied {
		t.Error("a host that is a hub took over a second hub")
	}
	_, er := newVPNFixture(t)
	if res, err := er.Apply(t.Context(), ActionVPNHubExport, nil, []byte(movePassword)); err == nil && res.Entry.Result == ResultApplied {
		t.Error("a host without a hub made a package")
	}
	old.at()
	for name, in := range map[string]struct {
		args   []string
		secret []byte
	}{
		"short password": {nil, []byte("short")},
		"export args":    {[]string{"x"}, []byte(movePassword)},
	} {
		if _, err := newMoveRegistry(t).Describe(ActionVPNHubExport, in.args, in.secret); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	for _, a := range [][]string{nil, args[:5], append(slices.Clone(args[:3]), "x", "0", "0"), append(slices.Clone(args[:3]), "1", "0", "1"), {"vpn", "", "", "0", "0", "0"}} {
		if _, err := newMoveRegistry(t).Describe(ActionVPNHubImport, a, secret); err == nil {
			t.Errorf("arguments %v accepted", a)
		}
	}
	other := slices.Clone(args)
	other[3] = "7"
	if _, err := runVPNMoveStep(Command{Argv: append([]string{stepVPNMove, "state"}, other...), Secret: secret, Builtin: true}); err == nil {
		t.Error("a package that differs from the plan was written")
	}
}

func newMoveRegistry(t *testing.T) *Registry {
	t.Helper()
	r := NewRegistry()
	if err := RegisterVPNActions(r, VPNHost{}); err != nil {
		t.Fatal(err)
	}
	return r
}
