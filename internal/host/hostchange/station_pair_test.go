package hostchange

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// newBlob returns the base64 blob of a fresh ed25519 public key.
func newBlob(t *testing.T) string {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	k, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(k.Marshal())
}

func inviteAt(t *testing.T, id string, expires time.Time) (line, blob string) {
	t.Helper()
	blob = newBlob(t)
	return InviteLine(id, expires.UTC().Format(inviteExpiryLayout), blob, "read", false) + "\n", blob
}

func TestPairingSwapsTheValidInvitationForTheStationOnce(t *testing.T) {
	now := inviteNowFixed
	office, _ := inviteAt(t, "office", now.Add(time.Hour))
	other, _ := inviteAt(t, "other", now.Add(time.Hour))
	before := "# by hand\n" + stationLine("alpha", demoKeyA) + office + other + "no newline at the end"
	_, path := stationFixture(t, before)
	key := newBlob(t)
	if err := PairStation("office", key, "read", "", "", now); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	want := "# by hand\n" + stationLine("alpha", demoKeyA) + stationLine("office", "ssh-ed25519 "+key+" role=read") + other +
		"no newline at the end"
	if string(got) != want {
		t.Fatalf("file:\n%s\nwant:\n%s", got, want)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o644 {
		t.Fatalf("mode %v", info.Mode())
	}
	if err := PairStation("office", newBlob(t), "read", "", "", now); !errors.Is(err, ErrNoInvitation) {
		t.Fatalf("second pairing: %v", err)
	}
}

func TestPairingRefusesWithoutAValidInvitationOrWithAKnownKey(t *testing.T) {
	now := inviteNowFixed
	expired, _ := inviteAt(t, "late", now)
	office, single := inviteAt(t, "office", now.Add(time.Hour))
	known := newBlob(t)
	before := stationLine("alpha", "ssh-ed25519 "+known) + expired + office
	_, path := stationFixture(t, before)
	for name, c := range map[string]struct {
		id, key string
		want    error
	}{
		"expired":          {"late", newBlob(t), ErrNoInvitation},
		"none":             {"nobody", newBlob(t), ErrNoInvitation},
		"a station":        {"alpha", newBlob(t), ErrNoInvitation},
		"single-use key":   {"office", single, ErrKeyInUse},
		"key of a station": {"office", known, ErrKeyInUse},
	} {
		if err := PairStation(c.id, c.key, "read", "", "", now); !errors.Is(err, c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	var ae *ArgumentError
	for _, bad := range [][2]string{{"Office", newBlob(t)}, {"office", "AAAA"}, {"office", demoKeyA}} {
		if err := PairStation(bad[0], bad[1], "read", "", "", now); !errors.As(err, &ae) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	if got, _ := os.ReadFile(path); string(got) != before {
		t.Fatalf("file changed:\n%s", got)
	}
}

func TestTheSweepRemovesExpiredInvitationsOnly(t *testing.T) {
	now := inviteNowFixed
	late, _ := inviteAt(t, "late", now.Add(-time.Minute))
	edge, _ := inviteAt(t, "edge", now)
	valid, _ := inviteAt(t, "valid", now.Add(time.Minute))
	// A line of another form stays, even with an expiry in the past.
	foreign := `restrict,expiry-time="20000101000000Z",command="/usr/local/bin/qhost control pair x" ssh-ed25519 AAAA role=read extra` + "\n"
	keep := "# by hand\n" + stationLine("alpha", demoKeyA) + valid + foreign
	_, path := stationFixture(t, late+"# by hand\n"+stationLine("alpha", demoKeyA)+edge+valid+foreign)
	removed, err := SweepInvitations(now)
	if err != nil || !slices.Equal(removed, []string{"late", "edge"}) {
		t.Fatalf("removed %v, %v", removed, err)
	}
	if got, _ := os.ReadFile(path); string(got) != keep {
		t.Fatalf("file:\n%s", got)
	}
	before, _ := os.Stat(path)
	if removed, err := SweepInvitations(now); err != nil || removed != nil {
		t.Fatalf("second sweep: %v, %v", removed, err)
	}
	if after, _ := os.Stat(path); !os.SameFile(before, after) {
		t.Fatal("a sweep without an expired invitation rewrote the file")
	}
}
