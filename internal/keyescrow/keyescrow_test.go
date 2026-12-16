package keyescrow

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"testing"

	"filippo.io/age"
)

func newKey(t *testing.T) Key {
	t.Helper()
	k, err := NewKey()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func randomText(t *testing.T) string {
	t.Helper()
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}

// sealRaw encrypts any text to k, as a host that does not follow Seal could.
func sealRaw(t *testing.T, k Key, plain string) string {
	t.Helper()
	var out bytes.Buffer
	w, err := age.Encrypt(&out, k.id.Recipient())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(plain)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(out.Bytes())
}

func TestASealedKeyOpensOnlyWithTheKeyOfItsStationAndForItsTarget(t *testing.T) {
	k, secret := newKey(t), randomText(t)
	text, err := Seal(k.Recipient(), "nas", secret)
	if err != nil {
		t.Fatal(err)
	}
	if raw, _ := base64.StdEncoding.DecodeString(text); strings.Contains(string(raw), secret) || strings.Contains(string(raw), "nas") {
		t.Fatal("the sealed key shows its content")
	}
	again, err := ParseKey(k.Text())
	if err != nil {
		t.Fatal(err)
	}
	if got, err := again.Open(text, "nas"); err != nil || got != secret {
		t.Fatalf("opened another key, %v", err)
	}
	if got, err := newKey(t).Open(text, "nas"); err == nil || got != "" {
		t.Fatal("another station opened the key")
	}
	if got, err := k.Open(text, "cloud"); err == nil || got != "" {
		t.Fatal("the key opened for another target")
	}
}

func TestTheLongestKeyOfATargetCanBeKept(t *testing.T) {
	k := newKey(t)
	// JSON writes each of these as six bytes.
	long := strings.Repeat("<", maxKey)
	text, err := Seal(k.Recipient(), "nas", long)
	if err != nil || len(text) > MaxSealed {
		t.Fatalf("%d bytes, %v", len(text), err)
	}
	if got, err := k.Open(text, "nas"); err != nil || got != long {
		t.Fatalf("open: %v", err)
	}
}

func TestSealRefusesWhatCannotBeKept(t *testing.T) {
	to := newKey(t).Recipient()
	for name, c := range map[string][3]string{
		"no recipient": {"", "nas", "example-key"}, "no target": {to, "", "example-key"}, "no key": {to, "nas", ""},
		"long key": {to, "nas", strings.Repeat("a", maxKey+1)}, "line end": {to, "nas", "a\nb"}, "escape": {to, "nas", "a\x1b[2Jb"},
		"no UTF-8": {to, "nas", "a\xffb"},
	} {
		if _, err := Seal(c[0], c[1], c[2]); err == nil {
			t.Errorf("%s: sealed", name)
		}
	}
}

func TestOpenRefusesEveryOtherTextWithoutShowingIt(t *testing.T) {
	k, secret := newKey(t), randomText(t)
	good, err := Seal(k.Recipient(), "nas", secret)
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"empty":         "",
		"no base64":     "!" + good,
		"cut":           good[:len(good)-8],
		"too large":     strings.Repeat("A", MaxSealed+4),
		"large inside":  sealRaw(t, k, `{"format":1,"target":"nas","key":"`+secret+`"}`+strings.Repeat(" ", maxPlain)),
		"no JSON":       sealRaw(t, k, secret),
		"unknown field": sealRaw(t, k, `{"format":1,"target":"nas","key":"`+secret+`","`+secret+`":1}`),
		"two values":    sealRaw(t, k, `{"format":1,"target":"nas","key":"`+secret+`"}{}`),
		"brace after":   sealRaw(t, k, `{"format":1,"target":"nas","key":"`+secret+`"}}`),
		"no format":     sealRaw(t, k, `{"target":"nas","key":"`+secret+`"}`),
		"no key":        sealRaw(t, k, `{"format":1,"target":"nas"}`),
		"escape":        sealRaw(t, k, `{"format":1,"target":"nas","key":"`+secret+`\u001b[2J"}`),
	} {
		if got, err := k.Open(text, "nas"); err == nil || got != "" || strings.Contains(err.Error(), secret) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := k.Open(sealRaw(t, k, `{"format":2,"target":"nas","parts":["`+secret+`"]}`), "nas"); err == nil || !strings.Contains(err.Error(), "newer") {
		t.Errorf("a newer format: %v", err)
	}
}

func TestValidRecipientTakesOnlyTheCanonicalPublicHalfOfAKey(t *testing.T) {
	k := newKey(t)
	to := k.Recipient()
	if !ValidRecipient(to) {
		t.Fatalf("%q refused", to)
	}
	pq, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	for name, bad := range map[string]string{
		"empty": "", "yes": "yes", "upper case": strings.ToUpper(to), "cut": to[:len(to)-1], "space": to + " ", "line end": to + "\n",
		"two": to + " " + to, "private half": k.Text(), "another kind": pq.Recipient().String(), "ssh": "ssh-ed25519 AAAA",
		// The all-zero point, to which nothing can be encrypted.
		"low order": "age1" + strings.Repeat("q", 52) + "5cu47z",
	} {
		if ValidRecipient(bad) {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := ParseKey(to); err == nil || strings.Contains(err.Error(), to) {
		t.Errorf("a recipient is read as a key: %v", err)
	}
}
