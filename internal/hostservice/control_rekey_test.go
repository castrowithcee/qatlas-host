package hostservice

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/pairclient/pairclienttest"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

// rekeyFixture is a service with the purpose area control on and one pairing to a fake host that holds the first
// key of the service.
type rekeyFixture struct {
	env  env
	host *pairclienttest.Station
	old  ssh.Signer
}

func startRekey(t *testing.T, rekey func(string) (string, bool)) *rekeyFixture {
	t.Helper()
	f := &rekeyFixture{}
	area := areaFile(t, true)
	f.env = startCfg(t, func(net.Conn) (uint32, error) { return 0, nil }, func(stateDir string, c *Config) {
		if err := os.MkdirAll(stateDir, 0o700); err != nil {
			t.Fatal(err)
		}
		var err error
		if f.old, err = pairings.LoadOrCreateKey(pairings.Folder(stateDir)); err != nil {
			t.Fatal(err)
		}
		f.host = pairclienttest.StartStation(t, f.old.PublicKey(), "office", rekey)
		err = pairings.Open(pairings.Folder(stateDir)).Add(pairings.Pairing{Address: f.host.Address, Port: f.host.Port, HostKeyType: f.host.KeyType,
			HostKeyFingerprint: f.host.Fingerprint, ID: "office", Role: "read", PairedAt: serviceNow})
		if err != nil {
			t.Fatal(err)
		}
		c.areaFile = area
		c.hostsTicker = func(time.Duration) (<-chan time.Time, func()) { return make(chan time.Time), func() {} }
	})
	return f
}

func (f *rekeyFixture) rekey(t *testing.T) control.RekeyResult {
	t.Helper()
	var res control.RekeyResult
	if err := f.env.do(control.ControlRekeyCommand, nil, &res); err != nil {
		t.Fatal(err)
	}
	if len(res.Hosts) != 1 || res.Hosts[0].StationID != "office" || res.Hosts[0].Fingerprint != f.host.Fingerprint {
		t.Fatalf("result = %+v", res)
	}
	return res
}

func (f *rekeyFixture) state(t *testing.T) (pairings.Pairing, pairings.Keys) {
	t.Helper()
	list, err := mustOpen(t, f.env).List()
	if err != nil || len(list) != 1 {
		t.Fatalf("pairings = %+v, %v", list, err)
	}
	keys, err := pairings.LoadKeys(pairings.Folder(f.env.stateDir))
	if err != nil {
		t.Fatal(err)
	}
	return list[0], keys
}

// swapEntries returns the entries of the action log of control.rekey that name the station.
func swapEntries(t *testing.T, e env) []auditlog.Record {
	t.Helper()
	var out []auditlog.Record
	for _, r := range e.entries(t) {
		if r.Entry.Action == auditlog.OperationControlRekey && r.Entry.Station == "office" {
			out = append(out, r)
		}
	}
	return out
}

// noKeyInLog checks that no private or public half of the keys reached a log.
func noKeyInLog(t *testing.T, e env, signers ...ssh.Signer) {
	t.Helper()
	var blobs []string
	for _, s := range signers {
		blobs = append(blobs, strings.Fields(string(ssh.MarshalAuthorizedKey(s.PublicKey())))[1])
	}
	noSecretInLog(t, e, blobs...)
}

func TestRekeyMovesAReachableHostAndLogsItWithoutAKey(t *testing.T) {
	f := startRekey(t, nil)
	res := f.rekey(t)
	p, keys := f.state(t)
	if !res.Hosts[0].Swapped || res.Hosts[0].Reason != "" || res.Fingerprint != pairings.Fingerprint(keys.Current) {
		t.Fatalf("result = %+v", res)
	}
	if p.KeyFingerprint != res.Fingerprint || p.TryingKeyFingerprint != "" || len(keys.Older) != 0 {
		t.Fatalf("pairing = %+v, older keys %d", p, len(keys.Older))
	}
	if f.host.Holds(f.old.PublicKey()) || !f.host.Holds(keys.Current.PublicKey()) {
		t.Fatal("the host does not hold only the new key")
	}
	checkSwapLogged(t, f.env)
	noKeyInLog(t, f.env, f.old, keys.Current)
	h := hostsOf(t, f.env, true)
	if h.State != control.HostReachable || h.KeySwapOpen {
		t.Fatalf("host after the swap = %+v", h)
	}
}

// checkSwapLogged checks that the action log holds the request and one swap of the host.
func checkSwapLogged(t *testing.T, e env) {
	t.Helper()
	if got := swapEntries(t, e); len(got) != 1 || got[0].Entry.Result != auditlog.ResultSuccess {
		t.Fatalf("entries of the host = %+v", got)
	}
	var command int
	for _, r := range e.entries(t) {
		if r.Entry.Action == auditlog.OperationControlRekey && r.Entry.Station == "" {
			command++
		}
	}
	if command != 1 {
		t.Fatalf("the request is in the log %d times", command)
	}
}

func hostsOf(t *testing.T, e env, refresh bool) control.HostEntry {
	t.Helper()
	var res control.HostsResult
	if err := e.do(control.HostsCommand, control.HostsArgs{Refresh: refresh}, &res); err != nil || len(res.Hosts) != 1 {
		t.Fatalf("hosts = %+v, %v", res, err)
	}
	return res.Hosts[0]
}

func TestAnUnreachableHostStaysOpenAndTheNextRoundMovesIt(t *testing.T) {
	f := startRekey(t, nil)
	f.host.Down.Store(true)
	res := f.rekey(t)
	if h := res.Hosts[0]; h.Swapped || h.Reason != "no-connection" {
		t.Fatalf("result = %+v", res)
	}
	p, keys := f.state(t)
	if p.KeyFingerprint != pairings.Fingerprint(f.old) || keys.Find(p.KeyFingerprint) == nil || !hostsOf(t, f.env, false).KeySwapOpen {
		t.Fatalf("the old key is not kept for the open host: %+v", p)
	}
	if len(swapEntries(t, f.env)) != 0 {
		t.Fatal("an open host is logged as swapped")
	}

	f.host.Down.Store(false)
	// A start round that was still running joins instead of restarting, so it may predate the host's return.
	var h control.HostEntry
	testwait.Until(t, 10*time.Second, "a round that moves the key", func() bool {
		h = hostsOf(t, f.env, true)
		return !h.KeySwapOpen
	})
	p, keys = f.state(t)
	if h.KeySwapOpen || h.State != control.HostReachable || p.KeyFingerprint != pairings.Fingerprint(keys.Current) || len(keys.Older) != 0 {
		t.Fatalf("after the round: host %+v, pairing %+v, older keys %d", h, p, len(keys.Older))
	}
	if !f.host.Holds(keys.Current.PublicKey()) || len(swapEntries(t, f.env)) != 1 {
		t.Fatal("the round did not move the host or did not log it")
	}
	noKeyInLog(t, f.env, f.old, keys.Current)
}

func TestARefusedHostStaysOpenWithItsCodeAndASecondRekeyMovesIt(t *testing.T) {
	var refuse atomic.Bool
	refuse.Store(true)
	f := startRekey(t, func(key string) (string, bool) {
		if refuse.Load() {
			return `{"v":1,"error":{"code":"not-rekeyable","message":"x"}}` + "\n", false
		}
		k, _, _, _, _ := ssh.ParseAuthorizedKey([]byte(key))
		return `{"v":1,"ok":true,"result":{"id":"office","fingerprint":"` + ssh.FingerprintSHA256(k) + `"}}` + "\n", true
	})
	res := f.rekey(t)
	if h := res.Hosts[0]; h.Swapped || h.Reason != "refused" || h.Code != control.CodeNotRekeyable {
		t.Fatalf("result = %+v", res)
	}
	if p, _ := f.state(t); p.KeyFingerprint != pairings.Fingerprint(f.old) || !f.host.Holds(f.old.PublicKey()) {
		t.Fatalf("pairing = %+v", p)
	}
	refuse.Store(false)
	res = f.rekey(t)
	p, keys := f.state(t)
	if !res.Hosts[0].Swapped || p.KeyFingerprint != res.Fingerprint || len(keys.Older) != 0 || !f.host.Holds(keys.Current.PublicKey()) {
		t.Fatalf("second rekey = %+v, pairing %+v, older keys %d", res, p, len(keys.Older))
	}
}

func TestRekeyNeedsRoot(t *testing.T) {
	e := start(t, 4100)
	wantCode(t, e.do(control.ControlRekeyCommand, nil, nil), control.CodeNotRoot)
	if _, err := os.Stat(filepath.Join(e.stateDir, pairings.KeyFile)); err == nil {
		t.Fatal("a key was made")
	}
}

func TestHostsOfFormat1AreAskedWithoutWritingTheFiles(t *testing.T) {
	signer, pem := pairclienttest.NewKey(t)
	host := pairclienttest.StartStation(t, signer.PublicKey(), "office", nil)
	key, _ := json.Marshal(map[string]any{"schema": 1, "private_key": string(pem)})
	pairs, _ := json.Marshal(map[string]any{"schema": 1, "pairings": []map[string]any{{"address": host.Address, "port": host.Port,
		"host_key_type": host.KeyType, "host_key_fingerprint": host.Fingerprint, "id": "office", "role": "read", "paired_at": serviceNow}}})
	area := areaFile(t, true)
	e := startCfg(t, func(net.Conn) (uint32, error) { return 0, nil }, func(stateDir string, c *Config) {
		if err := os.MkdirAll(stateDir, 0o700); err != nil {
			t.Fatal(err)
		}
		for name, data := range map[string][]byte{pairings.KeyFile: key, pairings.File: pairs} {
			if err := os.WriteFile(filepath.Join(stateDir, name), data, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		c.areaFile = area
	})
	if h := hostsOf(t, e, true); h.State != control.HostReachable || h.KeySwapOpen {
		t.Fatalf("host = %+v", h)
	}
	for name, want := range map[string][]byte{pairings.KeyFile: key, pairings.File: pairs} {
		if got, _ := os.ReadFile(filepath.Join(e.stateDir, name)); string(got) != string(want) {
			t.Fatalf("%s was written", name)
		}
	}
}
