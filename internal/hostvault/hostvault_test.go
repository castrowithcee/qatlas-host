package hostvault

import (
	"bytes"
	"crypto/rand"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-kit/vault"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/credentials"
)

// testWorkFactor keeps scrypt fast; the kit accepts it in test binaries only.
const testWorkFactor = 10

// seen collects what the store hands to its secret callback.
type seen struct {
	mu      sync.Mutex
	secrets []string
}

func (s *seen) add(v ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.secrets = append(s.secrets, v...)
}

func (s *seen) has(v string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, x := range s.secrets {
		if x == v {
			return true
		}
	}
	return false
}

func stateDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "state")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

// open opens the store in dir as a start of the service does.
func open(t *testing.T, dir string, machineKey []byte) (*Store, *seen, error) {
	t.Helper()
	got := &seen{}
	s, err := Open(dir, got.add, testWorkFactor)
	if err != nil {
		t.Fatal(err)
	}
	return s, got, s.Start(machineKey)
}

func status(t *testing.T, s *Store) control.VaultStatusResult {
	t.Helper()
	st, err := s.Status()
	if err != nil {
		t.Fatal(err)
	}
	return st
}

// invented returns a credential value made up for this test run.
func invented() string { return "https://hooks.example.test/" + strings.ToLower(rand.Text()) }

// setUp stores two credentials without a vault and sets the vault up over them.
func setUp(t *testing.T, dir string, strict bool) (pass string, keys Keys, values map[string]string) {
	t.Helper()
	s, _, err := open(t, dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	values = map[string]string{"notify.ops": invented(), "notify.ops.key": rand.Text()}
	for name, v := range values {
		if err := s.Set(name, v); err != nil {
			t.Fatal(err)
		}
	}
	pass = rand.Text()
	if keys, err = s.Setup(pass, strict); err != nil {
		t.Fatal(err)
	}
	return pass, keys, values
}

// onDisk fails when one of the values is in a file below dir.
func onDisk(t *testing.T, dir string, values ...string) {
	t.Helper()
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		for _, v := range values {
			if bytes.Contains(data, []byte(v)) {
				t.Errorf("%s holds a secret in the clear", path)
			}
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func wantValues(t *testing.T, s *Store, values map[string]string) {
	t.Helper()
	for name, want := range values {
		if got, err := s.Value(name); err != nil || got != want {
			t.Fatalf("value of %s: %v", name, err)
		}
	}
}

func TestWithoutAVaultTheCredentialsStayUnencryptedAndTheStatusSaysSo(t *testing.T) {
	dir := stateDir(t)
	s, _, err := open(t, dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Set("notify.ops", invented()); err != nil {
		t.Fatal(err)
	}
	if st := status(t, s); st.State != control.VaultNone || st.Plain != 1 {
		t.Fatalf("status = %+v", st)
	}
	if _, err := os.Stat(filepath.Join(dir, Dir)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a store without a vault created one: %v", err)
	}
	if err := s.Delete("notify.ops"); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete("notify.ops"); !errors.Is(err, credentials.ErrNotFound) {
		t.Fatalf("delete again = %v", err)
	}
}

func TestSetupTakesTheCredentialsIntoTheVaultAndLeavesNoneUnencrypted(t *testing.T) {
	dir := stateDir(t)
	got := &seen{}
	s, err := Open(dir, got.add, testWorkFactor)
	if err != nil {
		t.Fatal(err)
	}
	value := invented()
	if err := s.Set("notify.ops", value); err != nil {
		t.Fatal(err)
	}
	pass := rand.Text()
	keys, err := s.Setup(pass, false)
	if err != nil {
		t.Fatal(err)
	}
	if keys.Recovery == "" || len(keys.Machine) == 0 {
		t.Fatalf("the setup answered no recovery key or no machine key")
	}
	if st := status(t, s); st.State != control.VaultOpen || st.Strict || st.Plain != 0 {
		t.Fatalf("status = %+v", st)
	}
	if names, _ := os.ReadDir(filepath.Join(dir, credentials.ValuesDir)); len(names) != 0 {
		t.Fatalf("unencrypted credentials left: %v", names)
	}
	wantValues(t, s, map[string]string{"notify.ops": value})
	onDisk(t, dir, value, pass, keys.Recovery, strings.TrimSpace(string(keys.Machine)))
	for _, secret := range []string{pass, keys.Recovery, strings.TrimSpace(string(keys.Machine)), value} {
		if !got.has(secret) {
			t.Error("a secret was not handed to the redactor")
		}
	}
	if _, err := s.Setup(rand.Text(), false); !errors.Is(err, vault.ErrExists) {
		t.Fatalf("second setup = %v", err)
	}
}

func TestTheMachineKeyOpensTheVaultAfterARestart(t *testing.T) {
	dir := stateDir(t)
	_, keys, values := setUp(t, dir, false)
	// An interrupted setup left a copy unencrypted; opening the vault removes it.
	plain, err := credentials.Open(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := plain.Set("notify.ops", values["notify.ops"]); err != nil {
		t.Fatal(err)
	}
	s, got, err := open(t, dir, bytes.Clone(keys.Machine))
	if err != nil {
		t.Fatal(err)
	}
	if st := status(t, s); st.State != control.VaultOpen || st.Plain != 0 {
		t.Fatalf("status = %+v", st)
	}
	wantValues(t, s, values)
	if !got.has(values["notify.ops"]) {
		t.Error("the values of the opened vault were not handed to the redactor")
	}
	value := invented()
	if err := s.Set("notify.mail", value); err != nil {
		t.Fatal(err)
	}
	onDisk(t, dir, value)
	if err := s.Delete("notify.mail"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Value("notify.mail"); !errors.Is(err, credentials.ErrNotFound) {
		t.Fatalf("value after delete = %v", err)
	}
}

func TestAMissingOrWrongMachineKeyLeavesTheVaultLocked(t *testing.T) {
	dir := stateDir(t)
	setUp(t, dir, false)
	s, _, err := open(t, dir, nil)
	if err == nil {
		t.Fatal("a start without the machine key reported nothing")
	}
	if st := status(t, s); st.State != control.VaultLocked || st.Reason != control.VaultReasonNoMachineKey || st.Strict {
		t.Fatalf("status = %+v", st)
	}
	_, other, _ := setUp(t, stateDir(t), false)
	s, _, err = open(t, dir, other.Machine)
	if !errors.Is(err, vault.ErrWrongMachineKey) {
		t.Fatalf("start with another machine key = %v", err)
	}
	if st := status(t, s); st.State != control.VaultLocked || st.Reason != control.VaultReasonWrongMachineKey {
		t.Fatalf("status = %+v", st)
	}
	wantLocked(t, s)
}

func wantLocked(t *testing.T, s *Store) {
	t.Helper()
	if err := s.Set("notify.ops", invented()); !errors.Is(err, credentials.ErrLocked) {
		t.Fatalf("set = %v", err)
	}
	if _, err := s.Value("notify.ops"); !errors.Is(err, credentials.ErrLocked) {
		t.Fatalf("value = %v", err)
	}
	if err := s.Delete("notify.ops"); !errors.Is(err, credentials.ErrLocked) {
		t.Fatalf("delete = %v", err)
	}
}

func TestTheStrictVaultOpensOnlyWithThePassphraseOrTheRecoveryKey(t *testing.T) {
	dir := stateDir(t)
	pass, keys, values := setUp(t, dir, true)
	if len(keys.Machine) != 0 {
		t.Fatal("the strict setup answered a machine key")
	}
	_, other, _ := setUp(t, stateDir(t), false)
	s, _, err := open(t, dir, other.Machine)
	if err != nil {
		t.Fatalf("start of a strict vault = %v", err)
	}
	if st := status(t, s); st.State != control.VaultLocked || st.Reason != control.VaultReasonStrict || !st.Strict {
		t.Fatalf("status = %+v", st)
	}
	wantLocked(t, s)
	wrong := rand.Text()
	err = s.Unlock(wrong, "")
	if !errors.Is(err, vault.ErrWrongPassphrase) || strings.Contains(err.Error(), wrong) {
		t.Fatalf("unlock with a wrong passphrase = %v", err)
	}
	if err := s.Unlock(pass, ""); err != nil {
		t.Fatal(err)
	}
	wantValues(t, s, values)
	s, _, _ = open(t, dir, nil)
	if err := s.Unlock("", strings.ToLower(keys.Recovery)); err != nil {
		t.Fatal(err)
	}
	if st := status(t, s); st.State != control.VaultOpen || st.Reason != "" {
		t.Fatalf("status = %+v", st)
	}
	wantValues(t, s, values)
}

func TestSwitchingTheWayReplacesOrRemovesTheMachineKey(t *testing.T) {
	dir := stateDir(t)
	pass, keys, _ := setUp(t, dir, false)
	s, _, err := open(t, dir, nil)
	if err == nil {
		t.Fatal("a start without the machine key reported nothing")
	}
	if _, err := s.SetStrict(rand.Text(), true); !errors.Is(err, vault.ErrWrongPassphrase) {
		t.Fatalf("switch with a wrong passphrase = %v", err)
	}
	if got, err := s.SetStrict(pass, true); err != nil || len(got.Machine) != 0 {
		t.Fatalf("switch to strict = %v", err)
	}
	s, _, _ = open(t, dir, bytes.Clone(keys.Machine))
	if st := status(t, s); st.State != control.VaultLocked || st.Reason != control.VaultReasonStrict {
		t.Fatalf("the earlier machine key still counts: %+v", st)
	}
	next, err := s.SetStrict(pass, false)
	if err != nil || len(next.Machine) == 0 {
		t.Fatalf("switch to standard = %v", err)
	}
	s, _, err = open(t, dir, next.Machine)
	if err != nil || status(t, s).State != control.VaultOpen {
		t.Fatalf("the new machine key does not open the vault: %v", err)
	}
}

func TestThePassphraseAndTheRecoveryKeyAreReplaced(t *testing.T) {
	dir := stateDir(t)
	pass, keys, _ := setUp(t, dir, true)
	s, _, _ := open(t, dir, nil)
	next := rand.Text()
	if err := s.ChangePassphrase(pass, "", next); err != nil {
		t.Fatal(err)
	}
	if err := s.Unlock(pass, ""); !errors.Is(err, vault.ErrWrongPassphrase) {
		t.Fatalf("the old passphrase still opens the vault: %v", err)
	}
	forgotten := rand.Text()
	if err := s.ChangePassphrase("", keys.Recovery, forgotten); err != nil {
		t.Fatal(err)
	}
	recovery, err := s.NewRecoveryKey(forgotten)
	if err != nil || recovery.Recovery == "" || recovery.Recovery == keys.Recovery {
		t.Fatalf("new recovery key: %v", err)
	}
	s, _, _ = open(t, dir, nil)
	if err := s.Unlock("", keys.Recovery); !errors.Is(err, vault.ErrWrongRecoveryKey) {
		t.Fatalf("the old recovery key still opens the vault: %v", err)
	}
	if err := s.Unlock("", recovery.Recovery); err != nil {
		t.Fatal(err)
	}
}

func TestAFailedSetupLeavesNoVault(t *testing.T) {
	dir := stateDir(t)
	s, _, _ := open(t, dir, nil)
	value := invented()
	if err := s.Set("notify.ops", value); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Setup("", false); !errors.Is(err, vault.ErrEmptyPassphrase) {
		t.Fatalf("setup without passphrase = %v", err)
	}
	if st := status(t, s); st.State != control.VaultNone || st.Plain != 1 {
		t.Fatalf("status = %+v", st)
	}
	wantValues(t, s, map[string]string{"notify.ops": value})
}
