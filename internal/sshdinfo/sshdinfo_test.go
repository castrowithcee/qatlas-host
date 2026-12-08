package sshdinfo

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"testing"

	"golang.org/x/crypto/ssh"
)

func pubLine(t *testing.T) (string, string) {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	k, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return string(ssh.MarshalAuthorizedKey(k)), ssh.FingerprintSHA256(k)
}

func TestReadTakesTheFirstPortAndPrefersEd25519(t *testing.T) {
	line, fp := pubLine(t)
	files := map[string]string{"/k/ed.pub": line}
	out := []byte("port 2222\nport 22\nhostkey /k/missing\nhostkey /k/ed\nlistenaddress 0.0.0.0:2222\n")
	got, err := Read(out, func(p string) ([]byte, error) {
		if s, ok := files[p]; ok {
			return []byte(s), nil
		}
		return nil, errors.New("missing")
	})
	if err != nil || got.Port != 2222 || got.KeyType != "ssh-ed25519" || got.Fingerprint != fp {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestReadFailsWithoutPortOrKey(t *testing.T) {
	none := func(string) ([]byte, error) { return nil, errors.New("missing") }
	if _, err := Read([]byte("hostkey /k/ed\n"), none); err == nil {
		t.Fatal("no port accepted")
	}
	if _, err := Read([]byte("port 22\nhostkey /k/ed\n"), none); err == nil {
		t.Fatal("no key accepted")
	}
}
