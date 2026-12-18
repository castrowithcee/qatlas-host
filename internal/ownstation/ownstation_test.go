package ownstation

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/vault"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairclient/pairclienttest"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/station"
)

const (
	passphrase = "an invented passphrase"
	backupKey  = "an invented backup key"
)

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func wantErr(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want %v", err, want)
	}
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	var ce *control.Error
	if !errors.As(err, &ce) || ce.Code != code {
		t.Fatalf("error = %v, want the code %s", err, code)
	}
}

// openAt returns a station in dir, as a process of its own has it, with rounds only on demand.
func openAt(t *testing.T, dir string) *Station {
	t.Helper()
	s, err := New(t.Context(), Options{Dir: dir, workFactor: 2,
		newTick: func(time.Duration) (<-chan time.Time, func()) { return nil, func() {} }})
	ok(t, err)
	t.Cleanup(s.Close)
	return s
}

func created(t *testing.T) (s *Station, dir, recoveryKey string) {
	t.Helper()
	dir = filepath.Join(t.TempDir(), ".qatlas", "qhost", "control")
	s = openAt(t, dir)
	recoveryKey, err := s.Create(passphrase)
	ok(t, err)
	return s, dir, recoveryKey
}

func core(t *testing.T, s *Station) *station.Station {
	t.Helper()
	c, err := s.Core()
	ok(t, err)
	return c
}

func redeem(t *testing.T, s *Station, h *pairclienttest.Invited) control.RedeemResult {
	t.Helper()
	res, err := redeemWith(t, s, h.Token)
	ok(t, err)
	return res
}

func redeemWith(t *testing.T, s *Station, token string) (control.RedeemResult, error) {
	t.Helper()
	tok, err := station.ReadToken(token)
	ok(t, err)
	return core(t, s).Redeem(t.Context(), tok, control.RedeemArgs{})
}

func hosts(t *testing.T, s *Station, refresh bool) []control.HostEntry {
	t.Helper()
	res, err := core(t, s).Hosts.Hosts(refresh)
	if err != nil || !res.AreaOn {
		t.Fatalf("hosts = %+v, %v", res, err)
	}
	return res.Hosts
}

func TestAStationIsMadeOnceAndOpenedWithItsPassphrase(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "control")
	s := openAt(t, dir)
	if state, err := s.State(); err != nil || state != vault.StateAbsent {
		t.Fatalf("state = %s, %v", state, err)
	}
	_, err := s.Core()
	wantErr(t, err, vault.ErrAbsent)
	wantErr(t, s.Unlock(passphrase), vault.ErrAbsent)
	if _, err := os.Stat(dir); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a station that was not made has a folder: %v", err)
	}
	recoveryKey, err := s.Create(passphrase)
	if err != nil || recoveryKey == "" || len(hosts(t, s, false)) != 0 {
		t.Fatalf("create: %v", err)
	}
	_, err = s.Create(passphrase)
	wantErr(t, err, vault.ErrExists)

	other := openAt(t, dir)
	if state, err := other.State(); err != nil || state != vault.StateLocked {
		t.Fatalf("state = %s, %v", state, err)
	}
	_, err = other.Core()
	wantErr(t, err, vault.ErrLocked)
	wantErr(t, other.Unlock("another passphrase"), vault.ErrWrongPassphrase)
	ok(t, other.Unlock(passphrase))
	core(t, other)
	wantErr(t, other.Unlock("another passphrase"), vault.ErrWrongPassphrase)
	other.Lock()
	_, err = other.Core()
	wantErr(t, err, vault.ErrLocked)
}

func TestThePassphraseIsReplacedWithTheOldOneOrTheRecoveryKey(t *testing.T) {
	s, dir, recoveryKey := created(t)
	wantErr(t, s.ChangePassphrase("wrong", "second"), vault.ErrWrongPassphrase)
	wantErr(t, s.ChangePassphrase(passphrase, ""), vault.ErrEmptyPassphrase)
	ok(t, s.ChangePassphrase(passphrase, "second"))
	other := openAt(t, dir)
	wantErr(t, other.Unlock(passphrase), vault.ErrWrongPassphrase)
	ok(t, other.Unlock("second"))

	if err := other.ResetPassphrase("wrong", "third"); err == nil {
		t.Fatal("a wrong recovery key was accepted")
	}
	ok(t, openAt(t, dir).ResetPassphrase(recoveryKey, "third"))
	last := openAt(t, dir)
	wantErr(t, last.Unlock("second"), vault.ErrWrongPassphrase)
	ok(t, last.Unlock("third"))
	ok(t, last.ResetPassphrase(recoveryKey, "fourth"))
}

func TestAHostIsCoupledAskedAndSentAProposal(t *testing.T) {
	s, _, _ := created(t)
	h := pairclienttest.StartInvited(t, "office", backupKey)
	res := redeem(t, s, h)
	if res.ID != "office" || res.Fingerprint != h.Fingerprint || res.Role != control.StationRolePropose || !res.KeepsBackupKeys {
		t.Fatalf("redeem = %+v", res)
	}
	e := hosts(t, s, true)[0]
	if e.State != control.HostReachable || e.Version.Value != "1.2.3" || !e.BackupKeys.Available {
		t.Fatalf("host = %+v", e)
	}

	named := ""
	see := func(id string) { named = id }
	p, err := core(t, s).Propose(control.ControlProposeArgs{Host: e.Name, Updates: true, Reason: "monthly"}, see)
	if err != nil || p.State != control.ProposalOpen || named != "office" {
		t.Fatalf("propose = %+v, %v", p, err)
	}
	if p, err = core(t, s).Withdraw(control.ControlWithdrawArgs{Host: e.Name, ID: p.ID}, see); err != nil || p.State != control.ProposalWithdrawn {
		t.Fatalf("withdraw = %+v, %v", p, err)
	}
	if list, err := core(t, s).Proposals(control.ControlProposalsArgs{Host: e.Name}, see); err != nil || len(list.Proposals) != 1 {
		t.Fatalf("proposals = %+v, %v", list, err)
	}
	_, err = core(t, s).Propose(control.ControlProposeArgs{Host: "unknown.example", Updates: true}, see)
	wantCode(t, err, control.CodeNotCoupled)
}

func TestKeysGroupsAndBackupKeysOutliveTheProcess(t *testing.T) {
	s, dir, _ := created(t)
	h := pairclienttest.StartInvited(t, "office", backupKey)
	redeem(t, s, h)
	name := hosts(t, s, true)[0].Name
	ok(t, core(t, s).SetGroup(control.GroupSetArgs{Hosts: []string{name}, Group: "Family"}))
	ok(t, core(t, s).RenameGroup(control.GroupRenameArgs{From: "Family", To: "Friends"}))
	wantCode(t, core(t, s).RenameGroup(control.GroupRenameArgs{From: "Nobody", To: "A"}), control.CodeNoSuchGroup)
	first := keys(t, s)
	if res, err := core(t, s).Rekey(); err != nil || len(res.Hosts) != 1 || !res.Hosts[0].Swapped {
		t.Fatalf("rekey = %+v, %v", res, err)
	}
	s.Close()

	later := openAt(t, dir)
	ok(t, later.Unlock(passphrase))
	if h.Holds(first.Current.PublicKey()) || !h.Holds(keys(t, later).Current.PublicKey()) || len(keys(t, later).Older) != 0 {
		t.Fatal("the host and the station do not share the new key alone")
	}
	if e := hosts(t, later, true)[0]; e.State != control.HostReachable || e.Group != "Friends" || e.KeySwapOpen {
		t.Fatalf("host = %+v", e)
	}
	h.Down.Store(true)
	if kept, err := core(t, later).BackupKeys(control.ControlBackupKeysArgs{}); err != nil || len(kept.Keys) != 1 || kept.Keys[0].Key != backupKey {
		t.Fatalf("backup keys = %+v, %v", kept, err)
	}
}

func keys(t *testing.T, s *Station) pairings.Keys {
	t.Helper()
	k, err := pairings.LoadKeys(core(t, s).Hosts.Files)
	ok(t, err)
	return k
}

func TestNoFileHoldsASecretOrIsOpenToOthers(t *testing.T) {
	s, dir, recoveryKey := created(t)
	h := pairclienttest.StartInvited(t, "office", backupKey)
	redeem(t, s, h)
	name := hosts(t, s, true)[0].Name
	ok(t, core(t, s).SetGroup(control.GroupSetArgs{Hosts: []string{name}, Group: "Family"}))
	_, err := core(t, s).Rekey()
	ok(t, err)
	ok(t, s.ChangePassphrase(passphrase, "second passphrase"))

	files := core(t, s).Hosts.Files
	escrow, err := pairings.LoadEscrowKey(files)
	ok(t, err)
	data, err := files.Read(pairings.KeyFile)
	ok(t, err)
	var key struct {
		PrivateKey string `json:"private_key"`
	}
	ok(t, json.Unmarshal(data, &key))
	secrets := []string{passphrase, "second passphrase", recoveryKey, h.Token, backupKey, escrow.Text(), strings.Split(key.PrivateKey, "\n")[1],
		"PRIVATE KEY", "AGE-SECRET-KEY", h.Address, h.Fingerprint, "office", "Family"}
	count := 0
	ok(t, filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		ok(t, err)
		info, err := d.Info()
		ok(t, err)
		want := fs.FileMode(0o600)
		if d.IsDir() {
			want = 0o700
		}
		if info.Mode().Perm() != want {
			t.Errorf("%s has the mode %04o", path, info.Mode().Perm())
		}
		if d.IsDir() {
			return nil
		}
		count++
		content, err := os.ReadFile(path)
		ok(t, err)
		for _, secret := range secrets {
			if strings.Contains(string(content), secret) {
				t.Errorf("%s holds %q", path, secret)
			}
		}
		return nil
	}))
	if count < 5 {
		t.Fatalf("only %d files were read", count)
	}
}

func TestAStationThatLostItsRecoveryKeyMakesOneAfterTheUnlock(t *testing.T) {
	s, dir, recoveryKey := created(t)
	key, err := s.EnsureRecoveryKey()
	if key != "" || err != nil {
		t.Fatalf("a station with one made %q, %v", key, err)
	}
	// Create ended before the recovery key, or somebody removed it.
	ok(t, os.Remove(filepath.Join(dir, recoveryKeyFile)))
	other := openAt(t, dir)
	if _, err := other.EnsureRecoveryKey(); !errors.Is(err, vault.ErrLocked) {
		t.Fatalf("locked: %v", err)
	}
	ok(t, other.Unlock(passphrase))
	fresh, err := other.EnsureRecoveryKey()
	if err != nil || fresh == "" || fresh == recoveryKey {
		t.Fatalf("made %q, %v", fresh, err)
	}
	if again, err := other.EnsureRecoveryKey(); again != "" || err != nil {
		t.Fatalf("a second time made %q, %v", again, err)
	}
	ok(t, openAt(t, dir).ResetPassphrase(fresh, "second"))
}

func TestAFolderHoldsAStationOnceItIsMade(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "control")
	if found, err := Exists(dir); found || err != nil {
		t.Fatalf("before: %v, %v", found, err)
	}
	_, dir, _ = created(t)
	if found, err := Exists(dir); !found || err != nil {
		t.Fatalf("after: %v, %v", found, err)
	}
}
