package stationkeys

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

const exampleKey = "AAAAC3NzaC1lZDI1NTE5AAAAIExampleExampleExampleExampleExampleExample00"

func TestLineAndParseRoundTrip(t *testing.T) {
	for _, k := range []Key{
		{ID: "example-station", Type: "ssh-ed25519", Key: exampleKey},
		{ID: "a", Type: "ecdsa-sha2-nistp256", Key: exampleKey, Comment: "example station, read"},
	} {
		got, ok := Parse(k.Line())
		if !ok || got != k {
			t.Errorf("Parse(%q) = %+v, %v", k.Line(), got, ok)
		}
	}
	want := `restrict,command="/usr/local/bin/qhost control serve example-station" ssh-ed25519 ` + exampleKey + ` note`
	if got := (Key{ID: "example-station", Type: "ssh-ed25519", Key: exampleKey, Comment: "note"}).Line(); got != want {
		t.Errorf("line = %q", got)
	}
}

func TestParseRefusesEveryOtherForm(t *testing.T) {
	good := Key{ID: "example-station", Type: "ssh-ed25519", Key: exampleKey}.Line()
	for name, line := range map[string]string{
		"empty":            "",
		"comment":          "# " + good,
		"no restrict":      strings.Replace(good, "restrict,", "", 1),
		"more options":     strings.Replace(good, "restrict,", "restrict,pty,", 1),
		"other options":    `no-pty,command="/usr/local/bin/qhost control serve x" ssh-ed25519 ` + exampleKey,
		"other program":    strings.Replace(good, "/usr/local/bin/qhost", "/tmp/qhost", 1),
		"other command":    strings.Replace(good, "control serve", "host apply", 1),
		"bad id":           strings.Replace(good, "example-station", "Example Station", 1),
		"long id":          strings.Replace(good, "example-station", strings.Repeat("a", 33), 1),
		"extra argument":   strings.Replace(good, `station"`, `station extra"`, 1),
		"no key":           strings.Replace(good, " "+exampleKey, "", 1),
		"bad key":          strings.Replace(good, exampleKey, "notbase64!", 1),
		"bad type":         strings.Replace(good, "ssh-ed25519", "SSH ed25519", 1),
		"control in note":  good + " a\x1bb",
		"carriage return":  good + "\r",
		"options before":   "environment=\"A=b\" " + good,
		"command appended": good + ` note" command="/bin/sh`,
	} {
		if k, ok := Parse(line); ok && name != "command appended" {
			t.Errorf("%s: accepted as %+v", name, k)
		}
	}
	// The last one is only a comment of the line; sshd takes the first command option, which is ours.
	if k, ok := Parse(good + ` note" command="/bin/sh`); !ok || k.ID != "example-station" {
		t.Errorf("comment with quotes = %+v, %v", k, ok)
	}
}

func writeKeys(t *testing.T, content string, mode os.FileMode) string {
	t.Helper()
	home := t.TempDir()
	if err := os.Mkdir(filepath.Join(home, ".ssh"), 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(home, ".ssh", "authorized_keys")
	if err := os.WriteFile(p, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, mode); err != nil {
		t.Fatal(err)
	}
	return home
}

func TestReadReturnsTheStationsInOrderAndSkipsForeignLines(t *testing.T) {
	a := Key{ID: "first", Type: "ssh-ed25519", Key: exampleKey}
	b := Key{ID: "second", Type: "ssh-ed25519", Key: exampleKey, Comment: "x"}
	home := writeKeys(t, "# note\n"+a.Line()+"\nssh-ed25519 "+exampleKey+" someone\n"+b.Line()+"\n", 0o644)
	got, _, err := Read(home, "read", uint32(os.Getuid()))
	if err != nil || len(got) != 2 || got[0] != a || got[1] != b {
		t.Fatalf("Read = %+v, %v", got, err)
	}
}

func TestReadDoubtMeansAnError(t *testing.T) {
	me := uint32(os.Getuid())
	line := Key{ID: "first", Type: "ssh-ed25519", Key: exampleKey}.Line() + "\n"
	for name, f := range map[string]func(t *testing.T) (string, uint32){
		"missing": func(t *testing.T) (string, uint32) { return t.TempDir(), me },
		"missing file": func(t *testing.T) (string, uint32) {
			home := t.TempDir()
			_ = os.Mkdir(filepath.Join(home, ".ssh"), 0o755)
			return home, me
		},
		"other owner":    func(t *testing.T) (string, uint32) { return writeKeys(t, line, 0o644), me + 1 },
		"group writable": func(t *testing.T) (string, uint32) { return writeKeys(t, line, 0o664), me },
		"too large": func(t *testing.T) (string, uint32) {
			return writeKeys(t, line+strings.Repeat("#", MaxSize), 0o644), me
		},
		"file is a link": func(t *testing.T) (string, uint32) {
			home := writeKeys(t, line, 0o644)
			p := filepath.Join(home, ".ssh", "authorized_keys")
			_ = os.Rename(p, p+".real")
			_ = os.Symlink(p+".real", p)
			return home, me
		},
		"folder is a link": func(t *testing.T) (string, uint32) {
			home := writeKeys(t, line, 0o644)
			_ = os.Rename(filepath.Join(home, ".ssh"), filepath.Join(home, "real"))
			_ = os.Symlink(filepath.Join(home, "real"), filepath.Join(home, ".ssh"))
			return home, me
		},
		"home is a link": func(t *testing.T) (string, uint32) {
			home := writeKeys(t, line, 0o644)
			l := filepath.Join(t.TempDir(), "home")
			_ = os.Symlink(home, l)
			return l, me
		},
		"directory": func(t *testing.T) (string, uint32) {
			home := t.TempDir()
			_ = os.MkdirAll(filepath.Join(home, ".ssh", "authorized_keys"), 0o755)
			return home, me
		},
	} {
		home, owner := f(t)
		if keys, _, err := Read(home, "read", owner); err == nil {
			t.Errorf("%s: read %+v", name, keys)
		}
	}
}

func TestFingerprintIsTheSHA256OfTheKeyAndEmptyForAnUnusableKey(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sshKey, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	k := Key{ID: "office", Type: sshKey.Type(), Key: base64.StdEncoding.EncodeToString(sshKey.Marshal())}
	if got, want := k.Fingerprint(), ssh.FingerprintSHA256(sshKey); got != want {
		t.Fatalf("fingerprint %q, want %q", got, want)
	}
	for _, bad := range []string{"AAAA", "not base64!", ""} {
		if got := (Key{ID: "office", Type: "ssh-ed25519", Key: bad}).Fingerprint(); got != "" {
			t.Errorf("key %q has the fingerprint %q", bad, got)
		}
	}
}
