package pairings

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/keyescrow"
)

func TestTheKeyForTheBackupKeysIsMadeOnceAndASwapOfTheSSHKeyLeavesItAlone(t *testing.T) {
	dir := t.TempDir()
	if _, err := LoadEscrowKey(Folder(dir)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("without a file: %v", err)
	}
	_, err := LoadOrCreateKey(Folder(dir))
	ok(t, err)
	key, err := LoadOrCreateEscrowKey(Folder(dir))
	ok(t, err)
	if info, err := os.Stat(filepath.Join(dir, EscrowKeyFile)); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("key file: %v, %v", info, err)
	}
	before := readFile(t, dir, EscrowKeyFile)
	sealed, err := keyescrow.Seal(key.Recipient(), "nas", "invented-backup-key")
	ok(t, err)
	_, err = Rotate(Folder(dir))
	ok(t, err)
	ok(t, Prune(Folder(dir)))
	again, err := LoadOrCreateEscrowKey(Folder(dir))
	ok(t, err)
	if got, err := again.Open(sealed, "nas"); err != nil || got != "invented-backup-key" || readFile(t, dir, EscrowKeyFile) != before {
		t.Fatalf("after the swap: %v", err)
	}
}

func TestADamagedOrNewerKeyForTheBackupKeysIsRefusedAndKept(t *testing.T) {
	other, err := keyescrow.NewKey()
	ok(t, err)
	for name, c := range map[string]struct {
		content string
		format  bool
	}{
		"newer":     {`{"schema":2,"private_key":"` + other.Text() + `"}`, true},
		"no number": {`{"private_key":"` + other.Text() + `"}`, true},
		"damaged":   {`{"schema":1,"private_key":"` + other.Text()[:20] + `"}`, false},
		"more":      {`{"schema":1,"private_key":"` + other.Text() + `","x":1}`, false},
	} {
		dir := t.TempDir()
		ok(t, os.WriteFile(filepath.Join(dir, EscrowKeyFile), []byte(c.content), 0o600))
		_, err := LoadOrCreateEscrowKey(Folder(dir))
		if err == nil || errors.Is(err, formatnum.ErrFormat) != c.format || strings.Contains(err.Error(), other.Text()[:20]) {
			t.Errorf("%s: %v", name, err)
		}
		if errs := CheckFormat(dir); (len(errs) == 1) != c.format {
			t.Errorf("%s: CheckFormat = %v", name, errs)
		}
		if readFile(t, dir, EscrowKeyFile) != c.content {
			t.Errorf("%s: the file changed", name)
		}
	}
}

func TestTheKeyForTheBackupKeysIsNeverWrittenOverALink(t *testing.T) {
	dir := t.TempDir()
	ok(t, os.Symlink(filepath.Join(dir, "elsewhere"), filepath.Join(dir, EscrowKeyFile)))
	if _, err := LoadOrCreateEscrowKey(Folder(dir)); err == nil {
		t.Fatal("a link was accepted")
	}
	if _, err := os.Lstat(filepath.Join(dir, "elsewhere")); err == nil {
		t.Fatal("a key was written through the link")
	}
}
