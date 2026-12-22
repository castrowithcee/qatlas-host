package stationgate

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/stationkeys"
	"github.com/castrowithcee/qatlas-host/internal/stationorder"
	"github.com/castrowithcee/qatlas-host/internal/stationperms"
)

const group = stationperms.GroupServices

// world is one host with its files and the control station desk, which keeps its key as a real one does.
type world struct {
	t       *testing.T
	gate    Gate
	station pairings.Storage
	pairing pairings.Pairing
	now     time.Time
}

func newWorld(t *testing.T) *world {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w := &world{t: t, station: pairings.Folder(t.TempDir()), now: time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)}
	for _, dir := range []string{"home", "home/.ssh", "etc"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	host := newSigner(t)
	w.gate = Gate{Home: filepath.Join(root, "home"), Permissions: filepath.Join(root, "etc", "station-permissions.json"), Owner: uint32(os.Getuid()),
		HostKeys: func(context.Context) ([]string, error) {
			return []string{"SHA256:other", pairings.Fingerprint(host)}, nil
		},
		Now: func() time.Time { return w.now }}
	key, err := pairings.LoadOrCreateKey(w.station)
	if err != nil {
		t.Fatal(err)
	}
	w.pairing = pairings.Pairing{HostKeyFingerprint: pairings.Fingerprint(host), ID: "desk", Role: control.StationRolePropose, KeyFingerprint: pairings.Fingerprint(key)}
	w.couple(line("desk", key), line("lab", newSigner(t)))
	w.permit(stationperms.Permission{Station: "desk", Key: pairings.Fingerprint(key), Group: group})
	return w
}

func newSigner(t *testing.T) ssh.Signer {
	t.Helper()
	key, err := pairings.LoadOrCreateKey(pairings.Folder(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func line(id string, key ssh.Signer) string {
	f := strings.Fields(string(ssh.MarshalAuthorizedKey(key.PublicKey())))
	return stationkeys.Key{ID: id, Type: f[0], Key: f[1], Comment: stationkeys.RoleComment(control.StationRolePropose)}.Line() + "\n"
}

func (w *world) keyFile() string { return filepath.Join(w.gate.Home, ".ssh", "authorized_keys") }

func (w *world) couple(lines ...string) {
	w.t.Helper()
	if err := os.WriteFile(w.keyFile(), []byte(strings.Join(lines, "")), 0o644); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) permit(list ...stationperms.Permission) {
	w.t.Helper()
	if err := stationperms.Change(w.gate.Permissions, w.gate.Owner, func([]stationperms.Permission) []stationperms.Permission { return list }); err != nil {
		w.t.Fatal(err)
	}
}

// order is a signed order of the station as its host service would make it, for what the pairing names.
func (w *world) order(action string, args ...string) []byte {
	w.t.Helper()
	keys, err := pairings.LoadKeys(w.station)
	if err != nil {
		w.t.Fatal(err)
	}
	return w.sign(keys.Find(w.pairing.KeyFingerprint), w.pairing.ID, action, args...)
}

func (w *world) sign(key ssh.Signer, id, action string, args ...string) []byte {
	w.t.Helper()
	data, err := stationorder.Sign(key, stationorder.New(w.pairing.HostKeyFingerprint, id, action, args, w.now))
	if err != nil {
		w.t.Fatal(err)
	}
	return data
}

func (w *world) refused(name string, data []byte, want error) {
	w.t.Helper()
	if o, err := w.gate.Check(w.t.Context(), data); err == nil || (want != nil && !errors.Is(err, want)) {
		w.t.Errorf("%s: %+v, %v, want %v", name, o, err, want)
	}
}

func (w *world) accepted(data []byte) {
	w.t.Helper()
	o, err := w.gate.Check(w.t.Context(), data)
	if err != nil || o.Station != "desk" || o.Action != "service.restart" || len(o.Args) != 1 || o.Args[0] != "nginx.service" {
		w.t.Fatalf("%+v, %v", o, err)
	}
}

func (w *world) state() string {
	w.t.Helper()
	list, err := w.gate.List()
	if err != nil || len(list) != 1 {
		w.t.Fatalf("%v, %v", list, err)
	}
	return list[0].State
}

func TestAnAllowedOrderPasses(t *testing.T) {
	w := newWorld(t)
	w.accepted(w.order("service.restart", "nginx.service"))
	if s := w.state(); s != StateValid {
		t.Errorf("state %s", s)
	}
}

func TestOnlyActionsOfTheGroupPass(t *testing.T) {
	w := newWorld(t)
	for _, action := range []string{"service.stop", "user.create", "control.permission-add", "host.reboot", "ssh.harden"} {
		w.refused(action, w.order(action, "nginx.service"), ErrNotAllowed)
	}
}

func TestTakingAPermissionCountsAtOnce(t *testing.T) {
	w := newWorld(t)
	data := w.order("service.restart", "nginx.service")
	list, _ := stationperms.Read(w.gate.Permissions, w.gate.Owner)
	p := list[0]
	p.Expires = "2030-01-01"
	w.permit(p)
	w.refused("expired permission", data, ErrNotAllowed)
	if s := w.state(); s != StateExpired {
		t.Errorf("state %s", s)
	}
	w.permit()
	w.refused("removed permission", data, ErrNotAllowed)
	if err := os.Remove(w.gate.Permissions); err != nil {
		t.Fatal(err)
	}
	w.refused("no file", data, ErrNotAllowed)
	w.permit(list...)
	w.accepted(data)
	w.couple()
	w.refused("removed station", data, stationorder.ErrStation)
	if s := w.state(); s != StateNotCoupled {
		t.Errorf("state %s", s)
	}
}

func TestAnotherStationKeyOrTimeIsRefused(t *testing.T) {
	w := newWorld(t)
	stranger := newSigner(t)
	w.refused("another key", w.sign(stranger, "desk", "service.restart", "nginx.service"), stationorder.ErrSignature)
	keys, _ := pairings.LoadKeys(w.station)
	w.refused("the id of another station", w.sign(keys.Current, "lab", "service.restart", "nginx.service"), stationorder.ErrSignature)
	w.couple(line("desk", keys.Current), line("lab", stranger))
	w.refused("a station without a permission", w.sign(stranger, "lab", "service.restart", "nginx.service"), ErrNotAllowed)

	data := w.order("service.restart", "nginx.service")
	w.now = w.now.Add(stationorder.Lifetime)
	w.refused("expired order", data, stationorder.ErrExpired)
	w.now = w.now.Add(-time.Hour)
	w.refused("order from the future", data, stationorder.ErrTooFar)
}

func TestAnOrderForAnotherHostIsRefused(t *testing.T) {
	w := newWorld(t)
	data := w.order("service.restart", "nginx.service")
	w.gate.HostKeys = func(context.Context) ([]string, error) { return []string{pairings.Fingerprint(newSigner(t))}, nil }
	w.refused("another host", data, stationorder.ErrHost)
	w.gate.HostKeys = func(context.Context) ([]string, error) { return nil, nil }
	w.refused("no host key", data, stationorder.ErrHost)
	w.gate.HostKeys = func(context.Context) ([]string, error) { return nil, errors.New("sshd -T failed") }
	w.refused("host keys unknown", data, nil)
}

// Whoever has the rights of the host service can have a key swapped through the root helper, so a permission must not
// follow the id to the new key.
func TestAPermissionDoesNotFollowASwappedKey(t *testing.T) {
	w := newWorld(t)
	thief := newSigner(t)
	w.couple(line("desk", thief))
	w.refused("swapped key", w.sign(thief, "desk", "service.restart", "nginx.service"), ErrNotAllowed)
	if s := w.state(); s != StateKeyChanged {
		t.Errorf("state %s", s)
	}
}

func TestAStationOfTheRoleReadIsRefused(t *testing.T) {
	w := newWorld(t)
	data := w.order("service.restart", "nginx.service")
	// Its line is in the key file of the account of that role, and the gate reads the one of the role propose.
	read, err := os.ReadFile(w.keyFile())
	if err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(filepath.Dir(w.gate.Home), "read", ".ssh")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, "authorized_keys"), read, 0o644); err != nil {
		t.Fatal(err)
	}
	w.couple()
	w.refused("role read", data, stationorder.ErrStation)
	propose, _ := control.StationAccountOf(control.StationRolePropose)
	if System().Home != propose.Home() || System().Owner != 0 {
		t.Errorf("the gate of the host reads %s of user %d", System().Home, System().Owner)
	}
}

func TestFilesThatOthersCanChangeAllowNothing(t *testing.T) {
	w := newWorld(t)
	data := w.order("service.restart", "nginx.service")
	for _, path := range []string{w.keyFile(), filepath.Dir(w.keyFile()), w.gate.Home, w.gate.Permissions, filepath.Dir(w.gate.Permissions)} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, bits := range []os.FileMode{0o020, 0o002} {
			_ = os.Chmod(path, info.Mode().Perm()|bits)
			w.refused(path, data, nil)
			if _, err := w.gate.List(); err == nil {
				t.Errorf("%s: the list hides that nothing is allowed", path)
			}
		}
		_ = os.Chmod(path, info.Mode().Perm())
	}
	w.accepted(data)
	w.gate.Owner++
	w.refused("files of another owner", data, nil)
	w.gate.Owner--
	if err := os.WriteFile(w.gate.Permissions, []byte(`{"schema":1`), 0o644); err != nil {
		t.Fatal(err)
	}
	w.refused("damaged permissions", data, stationperms.ErrUnusable)
}

func TestTwoLinesOfOneStationHoldNoKey(t *testing.T) {
	w := newWorld(t)
	data := w.order("service.restart", "nginx.service")
	keys, _ := pairings.LoadKeys(w.station)
	w.couple(line("desk", newSigner(t)), line("desk", keys.Current))
	w.refused("two lines", data, stationorder.ErrStation)
}

func TestOpenReadsAnOrderBeforeAnyPermissionAndAllowedDecidesAboutTheAction(t *testing.T) {
	w := newWorld(t)
	w.permit()
	data := w.order("stack.restart", "system", "web")
	o, desk, err := w.gate.Open(t.Context(), data)
	if err != nil || o.Station != "desk" || desk.Key != w.pairing.KeyFingerprint || o.Action != "stack.restart" {
		t.Fatalf("%+v, %v", o, err)
	}
	if allowed, err := w.gate.Allowed(desk, "stack.restart"); allowed || err != nil {
		t.Errorf("without a permission: %v, %v", allowed, err)
	}
	w.permit(stationperms.Permission{Station: "desk", Key: w.pairing.KeyFingerprint, Group: stationperms.GroupStacks})
	for action, want := range map[string]bool{"stack.restart": true, "stack.stop": false, "service.restart": false} {
		if allowed, err := w.gate.Allowed(desk, action); allowed != want || err != nil {
			t.Errorf("%s: %v, %v", action, allowed, err)
		}
	}
	lab, err := w.gate.Holder("lab")
	if err != nil {
		t.Fatal(err)
	}
	if allowed, _ := w.gate.Allowed(lab, "stack.restart"); allowed {
		t.Error("another station is allowed")
	}
	if err := os.WriteFile(w.gate.Permissions, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if allowed, err := w.gate.Allowed(desk, "stack.restart"); allowed || err == nil {
		t.Errorf("a damaged file: %v, %v", allowed, err)
	}
}

func TestHolderHasTheKeyOfASingleStation(t *testing.T) {
	w := newWorld(t)
	want := func(name, id, key string) {
		t.Helper()
		if got, err := w.gate.Holder(id); err != nil || got.Key != key {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
	want("desk", "desk", w.pairing.KeyFingerprint)
	want("unknown", "attic", "")
	w.couple(line("desk", newSigner(t)), line("desk", newSigner(t)))
	want("two lines", "desk", "")
	if err := os.Chmod(w.keyFile(), 0o666); err != nil {
		t.Fatal(err)
	}
	if got, err := w.gate.Holder("desk"); err == nil || got.Key != "" {
		t.Errorf("a file others write: %+v, %v", got, err)
	}
}

// swapping makes the key file hold the lines real from the moment the host keys are read, as a host service would that has
// the root helper swap a key back in the middle of a check.
func (w *world) swapping(real string) {
	keys := w.gate.HostKeys
	w.gate.HostKeys = func(ctx context.Context) ([]string, error) {
		w.couple(real)
		return keys(ctx)
	}
}

func TestTheKeyThatSignedAnOrderIsTheOneThePermissionIsHeldAgainst(t *testing.T) {
	w := newWorld(t)
	own, err := pairings.LoadKeys(w.station)
	if err != nil {
		t.Fatal(err)
	}
	thief := newSigner(t)
	w.couple(line("desk", thief))
	w.swapping(line("desk", own.Current))
	w.refused("signed with a key that was in the file for a moment", w.sign(thief, "desk", "service.restart", "nginx.service"), ErrNotAllowed)
}
