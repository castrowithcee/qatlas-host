package hostservice

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/keyescrow"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

func seal(t *testing.T, k keyescrow.Key, target, key string) string {
	t.Helper()
	s, err := keyescrow.Seal(k.Recipient(), target, key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func newEscrowKey(t *testing.T) keyescrow.Key {
	t.Helper()
	k, err := keyescrow.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestAStationGetsTheBackupKeysEncryptedToItselfOnly(t *testing.T) {
	dir, office, desk := t.TempDir(), newEscrowKey(t), newEscrowKey(t)
	targets, keys := filepath.Join(dir, "backup.json"), filepath.Join(dir, "backup-keys.json")
	e := startWith(t, func(net.Conn) (uint32, error) { return stationUID, nil }, func(c *Config) { c.backupTargets, c.backupKeys = targets, keys })
	var lines []string
	for id, k := range map[string]*keyescrow.Key{"office": &office, "desk": &desk, "plain": nil, "twice": &office, "twice ": &office} {
		l := readKey(strings.TrimSpace(id), newBlob(t))
		if k != nil {
			l.Comment += " escrow=" + k.Recipient()
		}
		lines = append(lines, l.Line())
	}
	if err := os.WriteFile(e.keysFile, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	get := func(id string) string {
		var out json.RawMessage
		if err := ask(context.Background(), e.endpoint, id, control.StationBackupKeysCommand, nil, &out); err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	if got := get("office"); got != `{"kept":true}` {
		t.Fatalf("without a target: %s", got)
	}
	sealed := seal(t, office, "disk", "invented-backup-key")
	list := backuptarget.NewState().With("nas", &backuptarget.Target{Kind: backuptarget.KindLocal, Path: "/srv/nas"}).
		With("disk", &backuptarget.Target{Kind: backuptarget.KindLocal, Path: "/srv/disk"})
	kept := backuptarget.KeptKeys{}.With("disk", map[string]string{office.Recipient(): sealed}).
		With("gone", map[string]string{office.Recipient(): seal(t, office, "gone", "invented-backup-key")})
	for path, marshal := range map[string]func() ([]byte, error){targets: list.Marshal, keys: kept.Marshal} {
		data, err := marshal()
		if err == nil {
			err = os.WriteFile(path, data, 0o600)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	for id, want := range map[string]string{
		"office": `{"kept":true,"targets":[{"target":"disk","sealed":"` + sealed + `"},{"target":"nas"}]}`,
		"desk":   `{"kept":true,"targets":[{"target":"disk"},{"target":"nas"}]}`,
		"plain":  `{"kept":false}`,
		"twice":  `{"kept":false}`,
	} {
		if got := get(id); got != want {
			t.Errorf("%s: %s, want %s", id, got, want)
		}
	}
	if !slices.ContainsFunc(e.entries(t), func(r auditlog.Record) bool {
		return r.Entry.Action == auditlog.OperationBackupKeysRead && r.Entry.Station == "office"
	}) {
		t.Fatal("the action log does not name the station that asked")
	}
	logHoldsNone(t, e, sealed, "invented-backup-key")
	if err := os.WriteFile(keys, []byte(`{"format":2}`), 0o600); err != nil {
		t.Fatal(err)
	}
	wantCode(t, ask(context.Background(), e.endpoint, "office", control.StationBackupKeysCommand, nil, nil), control.CodeInternal)
}

func TestAnAnswerWithTheBackupKeysStaysWithinItsBounds(t *testing.T) {
	to := newRecipient(t)
	list, kept := backuptarget.NewState(), backuptarget.KeptKeys{}
	for i := range control.MaxBackupKeyTargets + 3 {
		name := "t" + string(rune('a'+i/26)) + string(rune('a'+i%26))
		list = list.With(name, &backuptarget.Target{Kind: backuptarget.KindLocal, Path: "/srv"})
		kept = kept.With(name, map[string]string{to: strings.Repeat("A", keyescrow.MaxSealed)})
	}
	s := &server{log: slog.New(slog.DiscardHandler)}
	res, err := s.backupKeysFor(to, list, kept)
	raw, merr := json.Marshal(res)
	if err != nil || merr != nil || len(res.Targets) != control.MaxBackupKeyTargets || len(raw) > stationListBytes || res.Targets[0].Sealed == "" ||
		res.Targets[control.MaxBackupKeyTargets-1].Sealed != "" {
		t.Fatalf("%d targets, %d bytes, %v %v", len(res.Targets), len(raw), err, merr)
	}
}

// keysAnswer is the answer of a host that keeps the keys, sealed by target.
func keysAnswer(t *testing.T, targets ...control.StationBackupKey) string {
	t.Helper()
	raw, err := json.Marshal(control.StationBackupKeysResult{Kept: true, Targets: targets})
	if err != nil {
		t.Fatal(err)
	}
	return `{"v":1,"ok":true,"result":` + string(raw) + `}` + "\n"
}

func (f *hostsFixture) kept(t *testing.T, host string) control.ControlBackupKeysResult {
	t.Helper()
	var res control.ControlBackupKeysResult
	if err := f.env.do(control.ControlBackupKeysCommand, control.ControlBackupKeysArgs{Host: host}, &res); err != nil {
		t.Fatal(err)
	}
	return res
}

// answerBackupKeys makes the host give answer from now on and returns the host once the station has it. A refresh joins
// a round that already runs, and that round may still hold the answer of an older host.
func (f *hostsFixture) answerBackupKeys(t *testing.T, answer string) (h control.HostEntry) {
	t.Helper()
	f.backupKeys.Store(answer)
	testwait.Until(t, 10*time.Second, "the answer with the backup keys", func() bool {
		h = f.hosts(t, true).Hosts[0]
		return h.BackupKeys.Available
	})
	return h
}

// startKept is a station that kept the key of the target disk of its one host, whose name and key it returns. The host
// also sent a key for another station and has a target without one.
func startKept(t *testing.T) (f *hostsFixture, name, key string) {
	t.Helper()
	f = startHosts(t, true, nil)
	own, err := pairings.LoadOrCreateEscrowKey(pairings.Folder(f.env.stateDir))
	if err != nil {
		t.Fatal(err)
	}
	key = "invented " + newRecipient(t)
	h := f.answerBackupKeys(t, keysAnswer(t, control.StationBackupKey{Target: "disk", Sealed: seal(t, own, "disk", key)},
		control.StationBackupKey{Target: "foreign", Sealed: seal(t, newEscrowKey(t), "foreign", key)}, control.StationBackupKey{Target: "nas"}))
	got := ""
	for _, k := range h.BackupKeys.Value.Targets {
		got += fmt.Sprintf("%s %v,", k.Target, k.KeptAt != nil)
	}
	if !h.BackupKeys.Value.Kept || got != "disk true,foreign false,nas false," {
		t.Fatalf("backup keys = %+v", h.BackupKeys)
	}
	return f, h.Name, key
}

func TestTheListSaysWhetherAHostGivesItsBackupKeys(t *testing.T) {
	f := startHosts(t, true, nil)
	if k := f.hosts(t, true).Hosts[0].BackupKeys; k.Available {
		t.Fatalf("an older host: %+v", k)
	}
	if k := f.answerBackupKeys(t, `{"v":1,"ok":true,"result":{"kept":false}}`+"\n").BackupKeys; k.Value.Kept {
		t.Fatalf("a host that gives none: %+v", k)
	}
	if res := f.kept(t, ""); len(res.Keys) != 0 {
		t.Fatalf("%d keys", len(res.Keys))
	}
}

func TestRootSeesAKeptBackupKeyThatNoLogAndNoFileHolds(t *testing.T) {
	f, name, key := startKept(t)
	res := f.kept(t, name)
	if len(res.Keys) != 1 {
		t.Fatalf("%d keys", len(res.Keys))
	}
	if k := res.Keys[0]; k.Key != key || k.Target != "disk" || k.Host != name || !k.Coupled {
		t.Fatal("another key than the one of the host")
	}
	if res := f.kept(t, "198.51.100.9"); len(res.Keys) != 0 {
		t.Fatalf("another host has %d keys", len(res.Keys))
	}
	logHoldsNone(t, f.env, key)
	if logs := f.env.logs.String(); strings.Contains(logs, key) || !strings.Contains(logs, "foreign: the sealed key is damaged or not made for this control station") {
		t.Fatal("the service log holds the key, or not why a key is not kept")
	}
	if kept, err := os.ReadFile(filepath.Join(f.env.stateDir, pairings.BackupKeysFile)); err != nil || strings.Contains(string(kept), key) {
		t.Fatalf("the file holds the key or is missing: %v", err)
	}
	if !slices.ContainsFunc(f.env.entries(t), func(r auditlog.Record) bool { return r.Entry.Action == auditlog.OperationControlBackupKeys }) {
		t.Fatal("the action log does not name the display")
	}
}

func TestAKeptBackupKeyOutlivesTheSwapOfTheKeyAndThePairing(t *testing.T) {
	f, name, key := startKept(t)
	if _, err := pairings.Rotate(pairings.Folder(f.env.stateDir)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.env.stateDir, pairings.File), []byte(`{"schema":1,"pairings":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if res := f.kept(t, name); len(res.Keys) != 1 || res.Keys[0].Key != key || res.Keys[0].Coupled {
		t.Fatalf("after the end of the pairing: %d keys", len(res.Keys))
	}
	if err := os.Remove(filepath.Join(f.env.stateDir, pairings.EscrowKeyFile)); err != nil {
		t.Fatal(err)
	}
	if res := f.kept(t, ""); len(res.Keys) != 1 || res.Keys[0].Key != "" {
		t.Fatalf("without the own key: %d keys", len(res.Keys))
	}
}

func TestOnlyRootSeesTheKeptBackupKeys(t *testing.T) {
	e := start(t, 4100)
	wantCode(t, e.do(control.ControlBackupKeysCommand, nil, nil), control.CodeNotRoot)
	wantCode(t, e.do(control.StationBackupKeysCommand, nil, nil), control.CodeUnknownCommand)
}
