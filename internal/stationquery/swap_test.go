package stationquery

import (
	"context"
	"errors"
	"net"
	"slices"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/pairclient/pairclienttest"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
)

// swapFixture is a station with an old and a new key in a temporary state folder and a coupled host that holds
// the old one.
type swapFixture struct {
	host    *pairclienttest.Station
	pairing pairings.Pairing
	old     pairings.Keys
	keys    pairings.Keys
}

func newSwapFixture(t *testing.T, rekey func(string) (string, bool)) *swapFixture {
	t.Helper()
	dir := t.TempDir()
	old, err := pairings.LoadOrCreateKey(pairings.Folder(dir))
	if err != nil {
		t.Fatal(err)
	}
	host := pairclienttest.StartStation(t, old.PublicKey(), "office", rekey)
	p := pairings.Pairing{Address: host.Address, Port: host.Port, HostKeyType: host.KeyType, HostKeyFingerprint: host.Fingerprint,
		ID: "office", Role: "read", KeyFingerprint: pairings.Fingerprint(old)}
	if err := pairings.Open(pairings.Folder(dir)).Add(p); err != nil {
		t.Fatal(err)
	}
	f := &swapFixture{host: host, pairing: p, old: pairings.Keys{Current: old}}
	if f.keys, err = pairings.Rotate(pairings.Folder(dir)); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *swapFixture) swap(p pairings.Pairing) (SwapResult, []string) {
	var saved []string
	res := Swap(context.Background(), p, f.keys, func(holds string) error { saved = append(saved, holds); return nil })
	return res, saved
}

func (f *swapFixture) newFP() string { return pairings.Fingerprint(f.keys.Current) }

func (f *swapFixture) rekeyLines() int {
	return len(slices.DeleteFunc(f.host.Read(), func(l string) bool { return !strings.Contains(l, "station.rekey") }))
}

func TestSwapMovesAReachableHostToTheNewKey(t *testing.T) {
	f := newSwapFixture(t, nil)
	res, saved := f.swap(f.pairing)
	if !res.Swapped || res.Holds != f.newFP() || res.Reason != "" || !slices.Equal(saved, []string{f.pairing.KeyFingerprint}) {
		t.Fatalf("result = %+v, saved %v", res, saved)
	}
	if f.host.Holds(f.old.Current.PublicKey()) || !f.host.Holds(f.keys.Current.PublicKey()) {
		t.Fatal("the host does not hold only the new key")
	}
	if r := Query(context.Background(), f.pairing, f.keys.Current); r.State != StateReachable {
		t.Fatalf("query with the new key = %+v", r)
	}
	if r := Query(context.Background(), f.pairing, f.old.Current); r.Reason != ReasonRejected {
		t.Fatalf("query with the old key = %+v", r)
	}
	var sent string
	for _, l := range f.host.Read() {
		if strings.Contains(l, "station.rekey") {
			sent = l
		}
	}
	blob := strings.Fields(string(ssh.MarshalAuthorizedKey(f.keys.Current.PublicKey())))[1]
	if sent != `{"v":1,"question":"station.rekey","key":"ssh-ed25519 `+blob+`"}` {
		t.Fatalf("sent %q", sent)
	}
}

func TestAnUnclearSwapIsRecognizedByTheNewKey(t *testing.T) {
	f := newSwapFixture(t, func(string) (string, bool) { return "garbage\n", true })
	res, _ := f.swap(f.pairing)
	if res.Swapped || res.Reason != ReasonUnclear || res.Holds != f.pairing.KeyFingerprint || res.Trying != f.newFP() {
		t.Fatalf("result = %+v", res)
	}
	for name, p := range map[string]pairings.Pairing{"kept as trying": withTrying(f.pairing, res.Trying), "lost": f.pairing} {
		again, saved := f.swap(p)
		if !again.Swapped || again.Holds != f.newFP() || len(saved) != 0 {
			t.Fatalf("%s: second swap = %+v, saved %v", name, again, saved)
		}
	}
	if f.rekeyLines() != 1 {
		t.Fatalf("the key was sent %d times", f.rekeyLines())
	}
}

func withTrying(p pairings.Pairing, fp string) pairings.Pairing {
	p.TryingKeyFingerprint = fp
	return p
}

func TestARefusedSwapStaysOpenWithTheCode(t *testing.T) {
	f := newSwapFixture(t, func(string) (string, bool) {
		return `{"v":1,"error":{"code":"not-rekeyable","message":"x"}}` + "\n", false
	})
	res, _ := f.swap(f.pairing)
	if res.Swapped || res.Reason != ReasonRefused || res.Code != "not-rekeyable" || res.Holds != f.pairing.KeyFingerprint {
		t.Fatalf("result = %+v", res)
	}
	if !f.host.Holds(f.old.Current.PublicKey()) {
		t.Fatal("the host lost the old key")
	}
}

func TestASwapThatCannotBeSavedSendsNothing(t *testing.T) {
	f := newSwapFixture(t, nil)
	res := Swap(context.Background(), f.pairing, f.keys, func(string) error { return errors.New("disk full") })
	if res.Swapped || res.Reason != ReasonNotSaved || f.rekeyLines() != 0 {
		t.Fatalf("result = %+v, rekey lines %d", res, f.rekeyLines())
	}
}

func TestASwapToAnUnreachableOrForeignHostSendsNothing(t *testing.T) {
	f := newSwapFixture(t, nil)
	f.host.Down.Store(true)
	if res, saved := f.swap(f.pairing); res.Swapped || res.Reason != ReasonNoConnection || res.Holds != "" || len(saved) != 0 {
		t.Fatalf("down: result = %+v", res)
	}
	f.host.Down.Store(false)
	other := f.pairing
	other.HostKeyFingerprint = "SHA256:other"
	if res, _ := f.swap(other); res.Reason != ReasonHostKey {
		t.Fatalf("other host key: result = %+v", res)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closed := f.pairing
	closed.Port = l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	if res, _ := f.swap(closed); res.Reason != ReasonNoConnection {
		t.Fatalf("closed port: result = %+v", res)
	}
	if f.rekeyLines() != 0 {
		t.Fatal("a key was sent")
	}
}

func TestAHostThatAcceptsNoKeyIsRejected(t *testing.T) {
	f := newSwapFixture(t, nil)
	f.keys = pairings.Keys{Current: f.keys.Current}
	if res, _ := f.swap(f.pairing); res.Reason != ReasonRejected || res.Holds != "" {
		t.Fatalf("result = %+v", res)
	}
}
