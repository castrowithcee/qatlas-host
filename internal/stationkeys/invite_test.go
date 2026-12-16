package stationkeys

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func TestInvitationLineIsNeverAStation(t *testing.T) {
	inv := Invitation{ID: "office", Expires: time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC), Key: "AAAAC3NzaC1lZDI1NTE5AAAAIDemo", Role: "read"}
	line := inv.Line()
	if want := `restrict,expiry-time="20300102030405Z",command="/usr/local/bin/qhost control pair office" ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIDemo role=read`; line != want {
		t.Fatalf("line = %q, want %q", line, want)
	}
	if _, ok := Parse(line); ok {
		t.Fatalf("Parse reads the invitation %q as a station", line)
	}
	got, ok := ParseInvitation(line, "read")
	if !ok || got != inv {
		t.Fatalf("ParseInvitation = %+v, %v", got, ok)
	}
	if _, ok := ParseInvitation(Key{ID: "office", Type: "ssh-ed25519", Key: inv.Key}.Line(), "read"); ok {
		t.Fatal("a station line is read as an invitation")
	}
	for _, bad := range []string{"", line + " extra", line[:len(line)-len(" role=read")], "x" + line} {
		if _, ok := ParseInvitation(bad, "read"); ok {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestReadReturnsStationsAndInvitationsApart(t *testing.T) {
	inv := Invitation{ID: "invited", Expires: time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC), Key: exampleKey, Role: "read"}
	station := Key{ID: "first", Type: "ssh-ed25519", Key: exampleKey}
	home := writeKeys(t, "# note\n"+inv.Line()+"\n"+station.Line()+"\n", 0o644)
	keys, invs, err := Read(home, "read", uint32(os.Getuid()))
	if err != nil || len(keys) != 1 || keys[0] != station || len(invs) != 1 || invs[0] != inv {
		t.Fatalf("Read = %+v, %+v, %v", keys, invs, err)
	}
}

func TestAnInvitationCountsOnlyInTheKeyFileOfItsRole(t *testing.T) {
	inv := Invitation{ID: "desk", Expires: time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC), Key: exampleKey, Role: "propose"}
	if !strings.HasSuffix(inv.Line(), " role=propose") {
		t.Fatalf("line = %q", inv.Line())
	}
	home := writeKeys(t, inv.Line()+"\n", 0o644)
	for role, want := range map[string]int{"propose": 1, "read": 0} {
		if _, invs, err := Read(home, role, uint32(os.Getuid())); err != nil || len(invs) != want {
			t.Errorf("as the file of %s: %+v, %v", role, invs, err)
		}
	}
}

func blobOf(t *testing.T, pub any) string {
	t.Helper()
	k, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(k.Marshal())
}

func TestValidEd25519TakesOnlyTheCanonicalBlobOfAnEd25519Key(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	blob := blobOf(t, pub)
	if !ValidEd25519(blob) {
		t.Fatalf("%q refused", blob)
	}
	ec, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	for name, bad := range map[string]string{
		"empty": "", "ecdsa": blobOf(t, &ec.PublicKey), "cut": blob[:len(blob)-4], "padded": blob + "==",
		"with type": "ssh-ed25519 " + blob, "newline": blob + "\n", "long": strings.Repeat("A", 200), "example": exampleKey,
	} {
		if ValidEd25519(bad) {
			t.Errorf("%s: accepted", name)
		}
	}
}
