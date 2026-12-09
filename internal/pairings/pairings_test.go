package pairings

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

func TestTheKeyIsMadeOnceForTheServiceAlone(t *testing.T) {
	dir := t.TempDir()
	a, err := LoadOrCreateKey(dir)
	if err != nil {
		t.Fatal(err)
	}
	b, err := LoadOrCreateKey(dir)
	if err != nil || !bytes.Equal(a.PublicKey().Marshal(), b.PublicKey().Marshal()) {
		t.Fatalf("second load = %v, %v", b, err)
	}
	if info, err := os.Stat(filepath.Join(dir, KeyFile)); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("key file: %v, %v", info, err)
	}
}

func TestTheKeyIsNeverWrittenOverALink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "elsewhere")
	if err := os.Symlink(target, filepath.Join(dir, KeyFile)); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadOrCreateKey(dir); err == nil {
		t.Fatal("a key was made over a link")
	}
	if _, err := os.Lstat(target); err == nil {
		t.Fatal("the link was followed")
	}
}

func TestAFileOfAnotherFormatNumberIsRefusedAndKept(t *testing.T) {
	for name, content := range map[string]string{"higher": `{"schema":3,"private_key":"x"}`, "missing": `{"private_key":"x"}`} {
		dir := t.TempDir()
		path := filepath.Join(dir, KeyFile)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadOrCreateKey(dir); !errors.Is(err, formatnum.ErrFormat) {
			t.Fatalf("%s key: %v", name, err)
		}
		pairs := filepath.Join(dir, File)
		doc := `{"schema":3,"pairings":[]}`
		if name == "missing" {
			doc = `{"pairings":[]}`
		}
		if err := os.WriteFile(pairs, []byte(doc), 0o600); err != nil {
			t.Fatal(err)
		}
		s, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.List(); !errors.Is(err, formatnum.ErrFormat) {
			t.Fatalf("%s list: %v", name, err)
		}
		if err := s.Add(Pairing{Address: "a", Port: 1}); !errors.Is(err, formatnum.ErrFormat) {
			t.Fatalf("%s add: %v", name, err)
		}
		if got, _ := os.ReadFile(path); string(got) != content {
			t.Fatalf("%s: key file changed", name)
		}
		if got, _ := os.ReadFile(pairs); string(got) != doc {
			t.Fatalf("%s: pairings file changed", name)
		}
		if errs := CheckFormat(dir); len(errs) != 2 {
			t.Fatalf("%s: CheckFormat = %v", name, errs)
		}
	}
}

func TestAPairingOfTheSameHostReplacesItsEntry(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	key, err := LoadOrCreateKey(dir)
	if err != nil {
		t.Fatal(err)
	}
	if l, err := s.List(); err != nil || len(l) != 0 {
		t.Fatalf("empty list = %v, %v", l, err)
	}
	at := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	for _, p := range []Pairing{
		{Address: "203.0.113.7", Port: 22, HostKeyFingerprint: "SHA256:one", ID: "a", PairedAt: at},
		{Address: "203.0.113.8", Port: 22, HostKeyFingerprint: "SHA256:two", ID: "b", PairedAt: at},
		{Address: "203.0.113.7", Port: 22, HostKeyFingerprint: "SHA256:one", ID: "c", PairedAt: at},
		{Address: "host.example.org", Port: 22, HostKeyFingerprint: "SHA256:two", ID: "d", PairedAt: at},
	} {
		if err := s.Add(p); err != nil {
			t.Fatal(err)
		}
	}
	l, err := s.List()
	if err != nil || len(l) != 2 || l[0].ID != "c" || l[1].ID != "d" || l[1].KeyFingerprint != Fingerprint(key) {
		t.Fatalf("list = %+v, %v", l, err)
	}
}
