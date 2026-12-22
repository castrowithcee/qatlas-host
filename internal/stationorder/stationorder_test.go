package stationorder

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

var (
	now      = time.Unix(1893553445, 0)
	demoHost = "SHA256:" + strings.Repeat("h", 43)
)

func newKey(t *testing.T) ssh.Signer {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	s, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func demo() Order {
	return New(demoHost, "desk", "service.restart", []string{"nginx.service"}, now)
}

func mustSign(t *testing.T, key ssh.Signer, o Order) []byte {
	t.Helper()
	data, err := Sign(key, o)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// verifier knows the station desk with key and the host demoHost, at the moment at.
func verifier(key ssh.Signer, at time.Time) Verifier {
	return Verifier{
		Key: func(station string) ssh.PublicKey {
			if station != "desk" {
				return nil
			}
			return key.PublicKey()
		},
		Host: func(fp string) (bool, error) { return fp == demoHost, nil },
		Now:  func() time.Time { return at },
	}
}

func TestASignedOrderIsReadAsItWasMade(t *testing.T) {
	key := newKey(t)
	for _, args := range [][]string{nil, {"nginx.service"}, {"<a&b>", "zwölf", ""}} {
		o := New(demoHost, "desk", "service.restart", args, now)
		got, err := verifier(key, now).Open(mustSign(t, key, o))
		if err != nil {
			t.Fatal(err)
		}
		a, _ := json.Marshal(got)
		b, _ := json.Marshal(o)
		if !bytes.Equal(a, b) {
			t.Fatalf("%s, want %s", a, b)
		}
	}
	if demo().Number == demo().Number {
		t.Fatal("two orders have the same number")
	}
}

func TestAnOrderCountsForItsTimeOnly(t *testing.T) {
	key := newKey(t)
	data := mustSign(t, key, demo())
	for name, tc := range map[string]struct {
		at   time.Time
		want error
	}{
		"at once":                   {now, nil},
		"last second":               {now.Add(Lifetime - time.Second), nil},
		"at its end":                {now.Add(Lifetime), ErrExpired},
		"long after":                {now.Add(24 * time.Hour), ErrExpired},
		"station a little ahead":    {now.Add(-maxAhead), nil},
		"station too far ahead":     {now.Add(-maxAhead - time.Second), ErrTooFar},
		"made for a day in advance": {now.Add(-24 * time.Hour), ErrTooFar},
	} {
		if _, err := verifier(key, tc.at).Open(data); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", name, err, tc.want)
		}
	}
}

func TestAnOrderOfAnotherSignerHostOrStationIsRefused(t *testing.T) {
	key := newKey(t)
	v := verifier(key, now)
	if _, err := v.Open(mustSign(t, newKey(t), demo())); !errors.Is(err, ErrSignature) {
		t.Errorf("another key: %v", err)
	}
	o := demo()
	o.Station = "lab"
	if _, err := v.Open(mustSign(t, key, o)); !errors.Is(err, ErrStation) {
		t.Errorf("unknown station: %v", err)
	}
	o = demo()
	o.Host = "SHA256:" + strings.Repeat("x", 43)
	if _, err := v.Open(mustSign(t, key, o)); !errors.Is(err, ErrHost) {
		t.Errorf("another host: %v", err)
	}
	broken := errors.New("the host keys cannot be read")
	v.Host = func(string) (bool, error) { return true, broken }
	if _, err := v.Open(mustSign(t, key, demo())); !errors.Is(err, broken) {
		t.Errorf("no host keys: %v", err)
	}
}

// envelope signs prefix and order with key, whatever they are.
func envelope(t *testing.T, key ssh.Signer, prefix string, order []byte) []byte {
	t.Helper()
	sig, err := key.Sign(rand.Reader, append([]byte(prefix), order...))
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(signed{Order: order, Signature: sig.Blob})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestASignatureForAnythingElseIsNoOrder(t *testing.T) {
	key := newKey(t)
	raw, _ := json.Marshal(demo())
	v := verifier(key, now)
	if _, err := v.Open(envelope(t, key, purpose, raw)); err != nil {
		t.Fatalf("the control case: %v", err)
	}
	for _, prefix := range []string{"", "SSHSIG", "\x00\x00\x00\x20", strings.TrimSuffix(purpose, "\x00")} {
		if _, err := v.Open(envelope(t, key, prefix, raw)); !errors.Is(err, ErrSignature) {
			t.Errorf("signed behind %q: %v", prefix, err)
		}
	}
}

func TestAChangedOrderIsRefused(t *testing.T) {
	key := newKey(t)
	v := verifier(key, now)
	var s signed
	if err := json.Unmarshal(mustSign(t, key, demo()), &s); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(string) string{
		"argument": func(o string) string { return strings.Replace(o, "nginx", "mysql", 1) },
		"action":   func(o string) string { return strings.Replace(o, "service.restart", "service.enable1", 1) },
		"number":   func(o string) string { return strings.Replace(o, `"number":"`, `"number":"0`, 1)[:len(o)] },
		"later":    func(o string) string { return strings.Replace(o, `"expires":18`, `"expires":19`, 1) },
	} {
		order := change(string(s.Order))
		if order == string(s.Order) {
			t.Fatalf("%s: nothing changed", name)
		}
		data, _ := json.Marshal(signed{Order: []byte(order), Signature: s.Signature})
		if _, err := v.Open(data); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	for i := range s.Signature {
		bad := bytes.Clone(s.Signature)
		bad[i] ^= 1
		data, _ := json.Marshal(signed{Order: s.Order, Signature: bad})
		if _, err := v.Open(data); !errors.Is(err, ErrSignature) {
			t.Fatalf("byte %d of the signature: %v", i, err)
		}
	}
	for _, sig := range [][]byte{nil, s.Signature[:63], append(bytes.Clone(s.Signature), 0)} {
		data, _ := json.Marshal(signed{Order: s.Order, Signature: sig})
		if _, err := v.Open(data); err == nil {
			t.Errorf("a signature of %d bytes was accepted", len(sig))
		}
	}
}

// Each case is signed with the right key, so only the reading can refuse it.
func TestAnOrderIsReadStrictly(t *testing.T) {
	key := newKey(t)
	v := verifier(key, now)
	raw, _ := json.Marshal(demo())
	good := string(raw)
	for name, bad := range map[string]string{
		"unknown member":    strings.Replace(good, "{", `{"root":true,`, 1),
		"repeated member":   strings.Replace(good, `"args":`, `"args":["ssh.service"],"args":`, 1),
		"other spelling":    strings.Replace(good, `"args"`, `"Args"`, 1),
		"after the end":     good + "{}",
		"white space":       good + "\n",
		"another number":    strings.Replace(good, `"v":1`, `"v":2`, 1),
		"no arguments":      strings.Replace(good, `["nginx.service"]`, "null", 1),
		"control character": strings.Replace(good, "nginx", `ngi\nnx`, 1),
		"too many":          strings.Replace(good, `["nginx.service"]`, `["a"`+strings.Repeat(`,"a"`, maxArgs)+`]`, 1),
		"action":            strings.Replace(good, "service.restart", "restart", 1),
		"empty":             "",
		"list":              "[]",
	} {
		if bad == good {
			t.Fatalf("%s: nothing changed", name)
		}
		if _, err := v.Open(envelope(t, key, purpose, []byte(bad))); !errors.Is(err, ErrDamaged) {
			t.Errorf("%s: %v", name, err)
		}
	}
	data := string(mustSign(t, key, demo()))
	for name, bad := range map[string]string{
		"unknown member":  strings.Replace(data, "{", `{"key":"x",`, 1),
		"repeated member": strings.Replace(data, `,"signature"`, `,"signature":"AA==","signature"`, 1),
		"after the end":   data + data,
		"too large":       data + strings.Repeat(" ", MaxSize),
		"empty":           "",
	} {
		if _, err := v.Open([]byte(bad)); !errors.Is(err, ErrDamaged) {
			t.Errorf("envelope, %s: %v", name, err)
		}
	}
}

func TestSignRefusesWhatOpenWouldRefuse(t *testing.T) {
	if _, err := Sign(nil, demo()); err == nil {
		t.Error("no key")
	}
	bad := demo()
	bad.Host = "host.example.test"
	if _, err := Sign(newKey(t), bad); err == nil {
		t.Error("a host that is no fingerprint")
	}
	big := New(demoHost, "desk", "service.restart", []string{strings.Repeat("a", MaxSize)}, now)
	if _, err := Sign(newKey(t), big); err == nil {
		t.Error("too large")
	}
}
