package sshdinfo

import (
	"crypto/ed25519"
	"crypto/rand"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestHostKeysNamesOnlyKeysOfTheOwnerAlone(t *testing.T) {
	dir := t.TempDir()
	var want []string
	config := "port 22\n"
	add := func(name string, mode os.FileMode) string {
		t.Helper()
		pub, _, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		key, err := ssh.NewPublicKey(pub)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path+".pub", ssh.MarshalAuthorizedKey(key), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path+".pub", mode); err != nil {
			t.Fatal(err)
		}
		config += "hostkey " + path + "\n"
		return ssh.FingerprintSHA256(key)
	}
	want = append(want, add("one", 0o644))
	add("group", 0o664)
	add("all", 0o646)
	config += "hostkey " + filepath.Join(dir, "missing") + "\n"
	want = append(want, add("two", 0o644))
	if got := HostKeys([]byte(config), uint32(os.Getuid())); !slices.Equal(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
	if got := HostKeys([]byte(config), uint32(os.Getuid())+1); len(got) != 0 {
		t.Fatalf("keys of another owner: %v", got)
	}
}
