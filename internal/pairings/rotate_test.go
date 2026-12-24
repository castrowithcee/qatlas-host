package pairings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// writeFormat1 writes both files as a release before the swap did: one key, and pairings that name no key.
func writeFormat1(t *testing.T, dir string) (key, pairs []byte) {
	t.Helper()
	text, err := newKeyText()
	if err != nil {
		t.Fatal(err)
	}
	key, _ = json.Marshal(keyDoc{Schema: 1, PrivateKey: text})
	pairs = []byte(`{"schema":1,"pairings":[{"address":"203.0.113.7","port":22,"host_key_type":"ssh-ed25519",` +
		`"host_key_fingerprint":"SHA256:one","id":"office","role":"read","paired_at":"2030-01-02T03:04:05Z"}]}`)
	for name, data := range map[string][]byte{KeyFile: key, File: pairs} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return key, pairs
}

func readFile(t *testing.T, dir, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestPairingsOfFormat1AreReadAndNotWrittenWithoutASwap(t *testing.T) {
	dir := t.TempDir()
	key, pairs := writeFormat1(t, dir)
	s := Open(Folder(dir))
	signer, err := LoadOrCreateKey(Folder(dir))
	ok(t, err)
	list, err := s.List()
	if err != nil || len(list) != 1 || list[0].ID != "office" || list[0].KeyFingerprint != Fingerprint(signer) {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if errs := CheckFormat(dir); len(errs) != 0 {
		t.Fatalf("CheckFormat = %v", errs)
	}
	ok(t, Prune(Folder(dir)))
	if readFile(t, dir, KeyFile) != string(key) || readFile(t, dir, File) != string(pairs) {
		t.Fatal("a file of format 1 was written without a swap")
	}

	keys, err := Rotate(Folder(dir))
	ok(t, err)
	if len(keys.Older) != 1 || Fingerprint(keys.Older[0]) != Fingerprint(signer) || !keys.SwapOpen(list[0]) {
		t.Fatalf("keys after the swap = %+v", keys)
	}
	checkRotated(t, dir, Fingerprint(signer))
}

// checkRotated checks the files after a swap: the pairings in the current format naming the key fp, and a key file
// for the service alone with no temporary file left.
func checkRotated(t *testing.T, dir, fp string) {
	t.Helper()
	if got := readFile(t, dir, File); !strings.Contains(got, `"schema": 5`) || !strings.Contains(got, fp) {
		t.Fatalf("pairings after the swap = %s", got)
	}
	if info, err := os.Stat(filepath.Join(dir, KeyFile)); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("key file: %v, %v", info, err)
	}
	if _, err := os.Stat(filepath.Join(dir, KeyFile+".new")); !os.IsNotExist(err) {
		t.Fatalf("a temporary key file is left: %v", err)
	}
}

func TestOlderKeysAreDroppedOnceNoPairingNamesThem(t *testing.T) {
	dir := t.TempDir()
	first, err := LoadOrCreateKey(Folder(dir))
	ok(t, err)
	s := Open(Folder(dir))
	p := Pairing{Address: "203.0.113.7", Port: 22, HostKeyType: "ssh-ed25519", HostKeyFingerprint: "SHA256:one", ID: "office", PairedAt: time.Now()}
	ok(t, s.Add(p))
	second, err := Rotate(Folder(dir))
	ok(t, err)
	// The host may hold the second key after an unclear try; a third key must keep both.
	ok(t, s.SetKey(p, Fingerprint(first), Fingerprint(second.Current)))
	third, err := Rotate(Folder(dir))
	ok(t, err)
	if len(third.Older) != 2 || third.Find(Fingerprint(first)) == nil || third.Find(Fingerprint(second.Current)) == nil {
		t.Fatalf("older keys = %d", len(third.Older))
	}
	ok(t, s.SetKey(p, Fingerprint(second.Current), ""))
	ok(t, Prune(Folder(dir)))
	keys, err := LoadKeys(Folder(dir))
	ok(t, err)
	if len(keys.Older) != 1 || keys.Find(Fingerprint(first)) != nil || Fingerprint(keys.Current) != Fingerprint(third.Current) {
		t.Fatalf("keys = %+v", keys)
	}
	ok(t, s.SetKey(p, Fingerprint(third.Current), ""))
	ok(t, Prune(Folder(dir)))
	keys, err = LoadKeys(Folder(dir))
	if err != nil || len(keys.Older) != 0 || strings.Contains(readFile(t, dir, KeyFile), "older_keys") {
		t.Fatalf("keys = %+v", keys)
	}
}

func TestAPairingOfFormat2MustNameItsKey(t *testing.T) {
	dir := t.TempDir()
	doc := `{"schema":2,"pairings":[{"address":"a","port":22,"host_key_type":"t","host_key_fingerprint":"f","id":"x","role":"read","paired_at":"2030-01-02T03:04:05Z"}]}`
	if err := os.WriteFile(filepath.Join(dir, File), []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	s := Open(Folder(dir))
	if _, err := s.List(); err == nil {
		t.Fatal("a pairing without its key was read")
	}
}
