package pairtoken

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

func demo() Token {
	return Token{Address: "host.example.test", Port: 2222, HostKeyType: "ssh-ed25519",
		HostKeyFingerprint: "SHA256:demoDemoDemo", ID: "office", Role: RoleRead,
		Expires: time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC), Key: "demo private key text"}
}

func TestRoundTrip(t *testing.T) {
	s, err := Encode(demo())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(s, Prefix) || strings.ContainsAny(s, " \n") {
		t.Fatalf("token %q is not one line with the prefix", s)
	}
	got, err := Decode("  " + s + "\n")
	if err != nil {
		t.Fatal(err)
	}
	want := demo()
	want.Format = Format
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestATokenCarriesEitherRoleInTheSameFormat(t *testing.T) {
	for _, role := range []string{RoleRead, RolePropose} {
		tok := demo()
		tok.Role = role
		s, err := Encode(tok)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(s, Prefix))
		want := `{"v":1,"address":"host.example.test","port":2222,"host_key_type":"ssh-ed25519","host_key_fingerprint":"SHA256:demoDemoDemo",` +
			`"id":"office","role":"` + role + `","expires":"2030-01-02T03:04:05Z","key":"demo private key text"}`
		if string(raw) != want {
			t.Errorf("token = %s, want %s", raw, want)
		}
		if got, err := Decode(s); err != nil || got.Role != role {
			t.Errorf("%s: %+v, %v", role, got, err)
		}
	}
}

func TestATokenForAnOwnServerHasAFormatAnEarlierReleaseRefuses(t *testing.T) {
	tok := demo()
	tok.Role, tok.OwnServer = RolePropose, true
	s, err := Encode(tok)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(s, Prefix))
	if !strings.HasPrefix(string(raw), `{"v":2,`) {
		t.Fatalf("token = %s", raw)
	}
	if got, err := Decode(s); err != nil || !got.OwnServer {
		t.Fatalf("%+v, %v", got, err)
	}
	for _, change := range [][2]string{{`{"v":2,`, `{"v":1,`}, {`"own_server":true`, `"own_server":false`}, {`"propose"`, `"read"`}, {`{"v":2,`, `{"v":3,`}} {
		if _, err := Decode(encodeRaw(strings.Replace(string(raw), change[0], change[1], 1))); err == nil {
			t.Errorf("%v accepted", change)
		}
	}
	tok.Role = RoleRead
	if _, err := Encode(tok); err == nil {
		t.Error("encoded for the role read")
	}
}

func encodeRaw(json string) string {
	return Prefix + base64.RawURLEncoding.EncodeToString([]byte(json))
}

func TestDecodeRefusals(t *testing.T) {
	good, _ := Encode(demo())
	body := `"address":"a.example.test","port":22,"host_key_type":"ssh-ed25519","host_key_fingerprint":"SHA256:x","id":"o","role":"read","expires":"2030-01-02T03:04:05Z","key":"k"`
	cases := map[string]string{
		"no prefix":       strings.TrimPrefix(good, Prefix),
		"not base64":      Prefix + "!!!",
		"unknown field":   encodeRaw(`{"v":1,"extra":1,` + body + `}`),
		"other format":    encodeRaw(`{"v":2,` + body + `}`),
		"no format":       encodeRaw(`{` + body + `}`),
		"trailing data":   encodeRaw(`{"v":1,` + body + `} {}`),
		"too large":       Prefix + strings.Repeat("A", MaxSize),
		"wrong role":      encodeRaw(`{"v":1,` + strings.Replace(body, `"read"`, `"admin"`, 1) + `}`),
		"incomplete":      encodeRaw(`{"v":1}`),
		"not json object": encodeRaw(`[]`),
	}
	for name, s := range cases {
		if _, err := Decode(s); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := Decode(encodeRaw(`{"v":1,` + body + `}`)); err != nil {
		t.Fatalf("the control case is refused: %v", err)
	}
}

func TestEncodeRefusesIncompleteAndOversize(t *testing.T) {
	bad := demo()
	bad.Role = "write"
	if _, err := Encode(bad); err == nil {
		t.Fatal("a token with another role was encoded")
	}
	big := demo()
	big.Key = strings.Repeat("k", MaxSize)
	if _, err := Encode(big); err == nil {
		t.Fatal("an oversize token was encoded")
	}
}

func TestExpired(t *testing.T) {
	tok := demo()
	for now, want := range map[time.Time]bool{
		tok.Expires.Add(-time.Second): false,
		tok.Expires:                   true,
		tok.Expires.Add(time.Hour):    true,
	} {
		if got := tok.Expired(now); got != want {
			t.Errorf("Expired(%v) = %v, want %v", now, got, want)
		}
	}
}
