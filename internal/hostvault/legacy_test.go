package hostvault

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"filippo.io/age"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// legacyVault is a vault as the kit wrote it before the hybrid key, written with age directly, and what opens it.
type legacyVault struct {
	pass, recovery string
	machine        []byte
	values         map[string]string
}

// Where an interrupted move of the vault to a hybrid key stopped: before its first step, after the bridge and
// previous key files, and after the document and the recipient moved.
const (
	moveNotStarted = iota
	moveFilesWritten
	moveDocumentMoved
)

// putEncrypted writes a file of the vault directory, encrypted to the recipients.
func putEncrypted(t *testing.T, dir, name string, plaintext []byte, recipients ...age.Recipient) {
	t.Helper()
	w, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	enc, err := age.Encrypt(w, recipients...)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := enc.Write(plaintext); err != nil {
		t.Fatal(err)
	}
	if err := enc.Close(); err != nil {
		t.Fatal(err)
	}
}

// newLegacyVault writes an X25519 vault into stateDir, as far along its move to a hybrid key as move says. A strict
// vault has no machine key.
func newLegacyVault(t *testing.T, stateDir string, strict bool, move int) *legacyVault {
	t.Helper()
	dir := filepath.Join(stateDir, Dir)
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	x, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	lv := &legacyVault{pass: "example-passphrase-" + rand.Text(),
		values: map[string]string{"notify.ops": invented(), "notify.ops.key": rand.Text()}}
	scrypt, err := age.NewScryptRecipient(lv.pass)
	if err != nil {
		t.Fatal(err)
	}
	scrypt.SetWorkFactor(testWorkFactor)
	putEncrypted(t, dir, "key.passphrase", []byte(x.String()), scrypt)

	// The recovery and the machine key are keys of their own that open the key file held in X25519 form.
	keyFile := []byte("# vault key format 2\n" + x.String() + "\n")
	own := func(name string) string {
		id, err := age.GenerateX25519Identity()
		if err != nil {
			t.Fatal(err)
		}
		putEncrypted(t, dir, name, keyFile, id.Recipient(), x.Recipient())
		return id.String()
	}
	lv.recovery = own("key.recovery")
	if !strict {
		lv.machine = []byte(own(machineKeyFile) + "\n")
	}
	lv.writeMove(t, dir, x, keyFile, move)
	return lv
}

// writeMove writes the document and the recipient, and the bridge and previous key files once the move started.
func (lv *legacyVault) writeMove(t *testing.T, dir string, x *age.X25519Identity, keyFile []byte, move int) {
	t.Helper()
	h, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	doc, err := json.Marshal(document{Schema: schema, Values: lv.values})
	if err != nil {
		t.Fatal(err)
	}
	recipient, text := age.Recipient(x.Recipient()), x.Recipient().String()
	if move >= moveFilesWritten {
		putEncrypted(t, dir, "key.bridge", []byte("# vault key format 3\n"+h.String()+"\n"), x.Recipient())
		putEncrypted(t, dir, "key.previous", keyFile, h.Recipient())
	}
	if move >= moveDocumentMoved {
		recipient, text = h.Recipient(), h.Recipient().String()
	}
	putEncrypted(t, dir, "document", doc, recipient)
	if err := os.WriteFile(filepath.Join(dir, "recipient"), []byte(text+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func wantRenew(t *testing.T, s *Store, renew bool) {
	t.Helper()
	if st := status(t, s); st.State != control.VaultOpen || st.RenewKeys != renew {
		t.Fatalf("status = %+v, want an open vault with renew_keys %v", st, renew)
	}
}

// TestAVaultOfTheEarlierFormatOpensWithEveryKeyAndKeepsItsCredentials covers a vault of the previous release in the
// normal and the strict mode, and one an interrupted move to the hybrid key left half done. Every key opens a vault
// of its own, since an unlock moves the vault on.
func TestAVaultOfTheEarlierFormatOpensWithEveryKeyAndKeepsItsCredentials(t *testing.T) {
	moves := map[string]int{"not started": moveNotStarted, "after the bridge file": moveFilesWritten, "after the document": moveDocumentMoved}
	for name, move := range moves {
		for _, strict := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, strict %v", name, strict), func(t *testing.T) {
				for _, key := range []string{"passphrase", "recovery key", "machine key"} {
					if key == "machine key" && strict {
						continue
					}
					dir := stateDir(t)
					lv := newLegacyVault(t, dir, strict, move)
					s, _, err := open(t, dir, nil)
					if key == "machine key" {
						s, _, err = open(t, dir, append([]byte(nil), lv.machine...)) // Start clears its argument
					}
					switch key {
					case "passphrase":
						err = s.Unlock(lv.pass, "")
					case "recovery key":
						err = s.Unlock("", lv.recovery)
					}
					if err != nil {
						t.Fatalf("%s (strict %v): %v", key, strict, err)
					}
					wantValues(t, s, lv.values)
					// Only the key file moved by the passphrase is hybrid; the others still are X25519, so the move stays open.
					wantRenew(t, s, true)
					// A restart goes on from what the unlock left.
					s2, _, err := open(t, dir, append([]byte(nil), lv.machine...))
					if err != nil {
						t.Fatalf("restart after %s: %v", key, err)
					}
					if len(lv.machine) == 0 {
						if err := s2.Unlock(lv.pass, ""); err != nil {
							t.Fatal(err)
						}
					}
					wantValues(t, s2, lv.values)
				}
			})
		}
	}
}

// TestRenewingTheKeysEndsTheOpenMove checks the status with a strict vault, which has no machine key: once the
// passphrase moved the key file and a new recovery key is hybrid, nothing is left to renew.
func TestRenewingTheKeysEndsTheOpenMove(t *testing.T) {
	dir := stateDir(t)
	lv := newLegacyVault(t, dir, true, moveNotStarted)
	s, _, _ := open(t, dir, nil)
	if err := s.Unlock(lv.pass, ""); err != nil {
		t.Fatal(err)
	}
	wantRenew(t, s, true)
	keys, err := s.NewRecoveryKey(lv.pass)
	if err != nil || keys.Recovery == "" {
		t.Fatalf("new recovery key: %v", err)
	}
	wantRenew(t, s, false)
	wantValues(t, s, lv.values)
}

// TestRenewingTheKeysOfAVaultTheMachineKeyOpened covers the usual host: the service opened the vault with the
// machine key, which does not move the key file. The new recovery key moves it, a new machine key ends the open move,
// and the new machine key opens the vault again.
func TestRenewingTheKeysOfAVaultTheMachineKeyOpened(t *testing.T) {
	dir := stateDir(t)
	lv := newLegacyVault(t, dir, false, moveNotStarted)
	s, _, err := open(t, dir, append([]byte(nil), lv.machine...))
	if err != nil {
		t.Fatal(err)
	}
	wantRenew(t, s, true)
	keys, err := s.NewRecoveryKey(lv.pass)
	if err != nil || keys.Recovery == "" {
		t.Fatalf("new recovery key: %v", err)
	}
	wantRenew(t, s, true) // the old machine key still holds the X25519 key
	machine, err := s.SetStrict(lv.pass, false)
	if err != nil || len(machine.Machine) == 0 {
		t.Fatalf("new machine key: %v", err)
	}
	wantRenew(t, s, false)
	wantValues(t, s, lv.values)
	s2, _, err := open(t, dir, append([]byte(nil), machine.Machine...))
	if err != nil {
		t.Fatalf("the new machine key does not open the vault: %v", err)
	}
	wantValues(t, s2, lv.values)
	wantRenew(t, s2, false)
	s3, _, _ := open(t, dir, nil)
	if err := s3.Unlock("", keys.Recovery); err != nil {
		t.Fatalf("the new recovery key does not open the vault: %v", err)
	}
	wantValues(t, s3, lv.values)
}

// TestRenewingTheKeysOfAnOpenStrictVaultEndsTheMove opens a strict vault with the recovery key, which does not move
// the key file: the passphrase and a new recovery key do.
func TestRenewingTheKeysOfAnOpenStrictVaultEndsTheMove(t *testing.T) {
	dir := stateDir(t)
	lv := newLegacyVault(t, dir, true, moveFilesWritten)
	s, _, _ := open(t, dir, nil)
	if err := s.Unlock("", lv.recovery); err != nil { // a recovery key opens it without moving the key file
		t.Fatal(err)
	}
	if _, err := s.NewRecoveryKey(lv.pass); err != nil {
		t.Fatal(err)
	}
	wantRenew(t, s, false)
	wantValues(t, s, lv.values)
}
