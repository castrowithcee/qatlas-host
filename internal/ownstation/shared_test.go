package ownstation

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-kit/vault"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairclient/pairclienttest"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/station"
	"github.com/castrowithcee/qatlas-host/internal/stationquery"
)

// together runs each step in a goroutine of its own and fails for the first error.
func together(t *testing.T, steps ...func() error) {
	t.Helper()
	errs := make([]error, len(steps))
	var wg sync.WaitGroup
	for i, step := range steps {
		wg.Go(func() { errs[i] = step() })
	}
	wg.Wait()
	ok(t, errors.Join(errs...))
}

// TestTwoOpenStationsLoseNothingToEachOther opens one folder twice, as two processes do, and changes it from both at once.
func TestTwoOpenStationsLoseNothingToEachOther(t *testing.T) {
	a, dir, _ := created(t)
	b := openAt(t, dir)
	ok(t, b.Unlock(passphrase))
	cores := []*station.Station{core(t, a), core(t, b)}

	var all []*pairclienttest.Invited
	var redeems, groups []func() error
	for i := range 6 {
		h := pairclienttest.StartInvited(t, "station"+string(rune('a'+i)), backupKey)
		all = append(all, h)
		c := cores[i%2]
		redeems = append(redeems, func() error {
			tok, err := station.ReadToken(h.Token)
			if err == nil {
				_, err = c.Redeem(t.Context(), tok, control.RedeemArgs{})
			}
			return err
		})
		name := stationquery.Name(pairings.Pairing{Address: h.Address, Port: h.Port})
		groups = append(groups, func() error {
			return c.SetGroup(control.GroupSetArgs{Hosts: []string{name}, Group: h.Fingerprint[:20]})
		})
	}
	together(t, redeems...)
	checkShared(t, a, b, all, false)

	swap := func(c *station.Station) func() error {
		return func() error { _, err := c.Rekey(); return err }
	}
	round := func(c *station.Station) func() error {
		return func() error { _, err := c.Hosts.Hosts(true); return err }
	}
	together(t, append(groups, swap(cores[0]), swap(cores[1]), round(cores[0]), round(cores[1]))...)
	checkShared(t, a, b, all, true)
	for _, c := range cores {
		if kept, err := c.BackupKeys(control.ControlBackupKeysArgs{}); err != nil || len(kept.Keys) != len(all) {
			t.Fatalf("%d backup keys, %v", len(kept.Keys), err)
		}
	}
}

// checkShared checks that both stations see every host with the one key the host holds, and with its group when grouped.
func checkShared(t *testing.T, a, b *Station, all []*pairclienttest.Invited, grouped bool) {
	t.Helper()
	current := pairings.Fingerprint(keys(t, a).Current)
	for _, s := range []*Station{a, b} {
		k := keys(t, s)
		if pairings.Fingerprint(k.Current) != current || len(k.Older) != 0 {
			t.Fatal("the stations do not share one key")
		}
		list, err := pairings.Open(core(t, s).Hosts.Files).List()
		if err != nil || len(list) != len(all) {
			t.Fatalf("%d pairings, %v", len(list), err)
		}
		byHost := map[string]pairings.Pairing{}
		for _, p := range list {
			byHost[p.HostKeyFingerprint] = p
		}
		for _, h := range all {
			p := byHost[h.Fingerprint]
			if p.KeyFingerprint != current || p.TryingKeyFingerprint != "" || !h.Holds(k.Current.PublicKey()) || (p.Group == h.Fingerprint[:20]) != grouped {
				t.Fatalf("pairing = %+v", p)
			}
		}
	}
}

func TestAPairingThatCannotBeKeptIsUnclear(t *testing.T) {
	s, _, _ := created(t)
	h := pairclienttest.StartInvited(t, "office", backupKey)
	// The host locks the station between the registration and the answer.
	h.OnPair = s.Lock
	_, err := redeemWith(t, s, h.Token)
	wantCode(t, err, control.CodePairUnclear)
	ok(t, s.Unlock(passphrase))
	if len(hosts(t, s, false)) != 0 || !h.Holds(keys(t, s).Current.PublicKey()) {
		t.Fatal("the key the host registered is gone")
	}
}

func TestWithoutTheLockNothingIsSent(t *testing.T) {
	s, dir, _ := created(t)
	ok(t, os.Mkdir(filepath.Join(dir, lockFile), 0o700))
	h := pairclienttest.StartInvited(t, "office", backupKey)
	_, err := redeemWith(t, s, h.Token)
	wantCode(t, err, control.CodeInternal)
	if len(h.Read()) != 0 {
		t.Fatal("the host was asked")
	}
	if len(hosts(t, s, false)) != 0 {
		t.Fatal("a host was coupled")
	}
}

func TestACreateNeverWritesOverAVaultWithoutItsKeyFile(t *testing.T) {
	_, dir, _ := created(t)
	ok(t, os.Rename(filepath.Join(dir, "key.passphrase"), filepath.Join(t.TempDir(), "key")))
	before := readDocument(t, dir)
	_, err := openAt(t, dir).Create(passphrase)
	wantErr(t, err, ErrRemains)
	if !bytes.Equal(readDocument(t, dir), before) {
		t.Fatal("the document changed")
	}
}

func readDocument(t *testing.T, dir string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "document"))
	ok(t, err)
	return data
}

func TestAVaultWithoutItsDocumentIsNotAnEmptyStation(t *testing.T) {
	s, dir, _ := created(t)
	ok(t, os.Remove(filepath.Join(dir, "document")))
	files := core(t, s).Hosts.Files
	if _, err := pairings.Open(files).List(); err == nil {
		t.Fatal("the list reads as empty")
	}
	if _, err := pairings.LoadOrCreateKey(files); err == nil {
		t.Fatal("a new key was made")
	}
}

func TestADocumentOfAnotherFormIsRefusedAndKept(t *testing.T) {
	for name, c := range map[string]struct {
		document string
		want     error
	}{
		"newer":       {`{"schema":2,"documents":{}}`, vault.ErrUnsupportedSchema},
		"more fields": {`{"schema":1,"documents":{},"x":1}`, vault.ErrDamaged},
	} {
		dir := filepath.Join(t.TempDir(), "control")
		o := vaultOptions(dir, 2)
		o.Schemas = []int{1, 2}
		v, err := vault.New(o)
		ok(t, err)
		ok(t, v.Create(passphrase, []byte(c.document)))
		before := readDocument(t, dir)
		s := openAt(t, dir)
		if err = s.Unlock(passphrase); err == nil {
			_, err = pairings.LoadOrCreateKey(core(t, s).Hosts.Files)
		}
		if !errors.Is(err, c.want) || !bytes.Equal(readDocument(t, dir), before) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestALockedStationAsksNoHost(t *testing.T) {
	s, _, _ := created(t)
	h := pairclienttest.StartInvited(t, "office", backupKey)
	redeem(t, s, h)
	c := core(t, s)
	asked := len(h.Read())
	s.Lock()
	if res, err := c.Hosts.Hosts(true); err == nil || len(res.Hosts) != 0 || len(h.Read()) != asked {
		t.Fatalf("hosts = %+v, %v", res, err)
	}
}
