package hostkey_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/hostkey"
	"github.com/castrowithcee/qatlas-host/internal/hostkey/hostkeytest"
)

func newKey(t *testing.T) hostkey.Key {
	t.Helper()
	return hostkey.KeyOf(hostkeytest.NewSigner(t).PublicKey())
}

func TestReplaceSwapsEveryEntryOfTheHostAndKeepsABackup(t *testing.T) {
	oldKey, newer, other := newKey(t), newKey(t), newKey(t)
	path := filepath.Join(t.TempDir(), "known_hosts")
	original := "# kept\n" +
		"git.example.test " + oldKey.Authorized + "\n" +
		"other.example.test " + other.Authorized + "\n" +
		"git.example.test,shared.example.test " + oldKey.Authorized + "\n"
	if err := os.WriteFile(path, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	backup, err := hostkey.Replace(path, "git.example.test", "22", oldKey.Fingerprint, newer)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	want := "# kept\nother.example.test " + other.Authorized + "\nshared.example.test " + oldKey.Authorized +
		"\ngit.example.test " + newer.Authorized + "\n"
	if string(got) != want {
		t.Fatalf("known_hosts = %q, want %q", got, want)
	}
	if saved, _ := os.ReadFile(backup); string(saved) != original {
		t.Fatalf("backup = %q, want the old file", saved)
	}
	for _, p := range []string{path, backup} {
		if info, err := os.Stat(p); err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("%s: %v, %v", p, info, err)
		}
	}
	pinned, err := hostkey.PinnedFingerprints(path, "git.example.test", "22")
	if err != nil || len(pinned) != 1 || pinned[0] != newer.Fingerprint {
		t.Fatalf("pinned = %v, %v", pinned, err)
	}
	// Undo: the same call with the keys swapped.
	if _, err := hostkey.Replace(path, "git.example.test", "22", newer.Fingerprint, oldKey); err != nil {
		t.Fatal(err)
	}
	if st, _ := hostkey.Check(path, "git.example.test", "22", oldKey); st != hostkey.Pinned {
		t.Fatalf("after undo: %v", st)
	}
}

func TestReplaceRefusesAnotherOldKeyAndWritesNothing(t *testing.T) {
	pinned, wrong, next := newKey(t), newKey(t), newKey(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "known_hosts")
	content := "git.example.test " + pinned.Authorized + "\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, host := range []string{"git.example.test", "unpinned.example.test"} {
		from := wrong.Fingerprint
		if _, err := hostkey.Replace(path, host, "22", from, next); !errors.Is(err, hostkey.ErrNotPinned) {
			t.Fatalf("%s: got %v, want ErrNotPinned", host, err)
		}
	}
	entries, _ := os.ReadDir(dir)
	if got, _ := os.ReadFile(path); string(got) != content || len(entries) != 1 {
		t.Fatalf("a refused replace left %q and %d files", got, len(entries))
	}
}

func TestReplaceRefusesALinkedFile(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "elsewhere")
	k := newKey(t)
	if err := os.WriteFile(target, []byte("git.example.test "+k.Authorized+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "known_hosts")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if _, err := hostkey.Replace(link, "git.example.test", "22", k.Fingerprint, newKey(t)); err == nil {
		t.Fatal("a linked known_hosts was replaced")
	}
	if got, _ := os.ReadFile(target); !strings.Contains(string(got), k.Authorized) {
		t.Fatal("the link target changed")
	}
}
