package hostchange

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

var inviteNowFixed = time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)

// inviteFixture is a key file with content, the clock fixed, and the public key of a fresh invitation.
func inviteFixture(t *testing.T, content string) (f *fileFixture, path string, args []string) {
	t.Helper()
	f, path = stationFixture(t, content)
	old := inviteNow
	inviteNow = func() time.Time { return inviteNowFixed }
	t.Cleanup(func() { inviteNow = old })
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	k, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	expiry := inviteNowFixed.Add(time.Hour).Format(inviteExpiryLayout)
	return f, path, []string{"office", expiry, base64.StdEncoding.EncodeToString(k.Marshal())}
}

func TestInviteAppendsOneLineAndUndoTakesItBack(t *testing.T) {
	before := "# by hand\n" + stationLine("alpha", demoKeyA) + "no newline at the end"
	f, path, args := inviteFixture(t, before)
	res, err := f.runner.Apply(t.Context(), ActionControlInvite, args, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if want := before + "\n" + InviteLine(args[0], args[1], args[2], "read", false) + "\n"; string(got) != want {
		t.Fatalf("file after invite:\n%s\nwant:\n%s", got, want)
	}
	if strings.Contains(f.journalText(t), "PRIVATE") || !res.Entry.Reversible {
		t.Fatal("journal or reversibility wrong")
	}
	if _, err := f.runner.Undo(t.Context(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ = os.ReadFile(path); string(got) != before {
		t.Fatalf("file after undo:\n%s", got)
	}
}

func TestInviteRefusals(t *testing.T) {
	f, path, args := inviteFixture(t, stationLine("alpha", demoKeyA))
	at := func(d time.Duration) string { return inviteNowFixed.Add(d).Format(inviteExpiryLayout) }
	refused := map[string][]string{
		"known station": {"alpha", args[1], args[2]},
		"past":          {args[0], at(-time.Minute), args[2]},
		"over 24 hours": {args[0], at(25 * time.Hour), args[2]},
		"now":           {args[0], at(0), args[2]},
	}
	for name, a := range refused {
		var r *RefusedError
		if _, err := f.runner.Apply(t.Context(), ActionControlInvite, a, nil); !errors.As(err, &r) {
			t.Errorf("%s: err = %v, want a refusal", name, err)
		}
	}
	bad := map[string][]string{
		"no args": nil, "bad id": {"A b", args[1], args[2]}, "bad expiry": {args[0], "tomorrow", args[2]},
		"bad key": {args[0], args[1], "AAAA"}, "extra": {args[0], args[1], args[2], "x"},
	}
	for name, a := range bad {
		var ae *ArgumentError
		if _, err := f.runner.Apply(t.Context(), ActionControlInvite, a, nil); !errors.As(err, &ae) {
			t.Errorf("%s: err = %v, want an argument error", name, err)
		}
	}
	if got, _ := os.ReadFile(path); string(got) != stationLine("alpha", demoKeyA) {
		t.Fatalf("file changed: %s", got)
	}
	// A second invitation of the same id is refused too.
	if _, err := f.runner.Apply(t.Context(), ActionControlInvite, args, nil); err != nil {
		t.Fatal(err)
	}
	var r *RefusedError
	if _, err := f.runner.Apply(t.Context(), ActionControlInvite, args, nil); !errors.As(err, &r) {
		t.Fatalf("second invitation of one id: %v", err)
	}
}
