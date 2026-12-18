package pairclient

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairclient/pairclienttest"
	"github.com/castrowithcee/qatlas-host/internal/pairtoken"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

const okAnswer = `{"v":1,"ok":true,"result":{"id":"office"}}` + "\n"

// fixture is a fake host, the token that names it and the key of the station that redeems it.
type fixture struct {
	host *pairclienttest.Host
	tok  pairtoken.Token
	own  ssh.PublicKey
	// recipient is what the station wants the backup keys encrypted to; empty sends none.
	recipient string
}

func newFixture(t *testing.T, answer func(string) []byte) fixture {
	t.Helper()
	invite, pem := pairclienttest.NewKey(t)
	own, _ := pairclienttest.NewKey(t)
	host := pairclienttest.Start(t, pairclienttest.Options{Invite: invite.PublicKey(), Answer: answer})
	tok := pairtoken.Token{Address: host.Address, Port: host.Port, HostKeyType: host.KeyType, HostKeyFingerprint: host.Fingerprint,
		ID: "office", Role: pairtoken.RoleRead, Expires: time.Now().Add(time.Hour), Key: string(pem)}
	return fixture{host: host, tok: tok, own: own.PublicKey()}
}

func (f fixture) redeem(limit time.Duration) (Result, error) {
	return Redeem(context.Background(), f.tok, nil, f.own, f.recipient, testwait.Scale(limit))
}

func answers(s string) func(string) []byte { return func(string) []byte { return []byte(s) } }

func wantCode(t *testing.T, err error, code string) *control.Error {
	t.Helper()
	var ce *control.Error
	if !errors.As(err, &ce) || ce.Code != code {
		t.Fatalf("err = %v, want code %s", err, code)
	}
	return ce
}

func noLine(t *testing.T, f fixture) {
	t.Helper()
	select {
	case l := <-f.host.Lines:
		t.Fatalf("the host got a line: %q", l)
	default:
	}
}

func TestRedeemSendsOnlyThePublicKeyAndReturnsTheId(t *testing.T) {
	f := newFixture(t, answers(okAnswer))
	res, err := f.redeem(5 * time.Second)
	if err != nil || res.ID != "office" {
		t.Fatalf("redeem = %+v, %v", res, err)
	}
	want := `{"v":1,"key":"` + strings.TrimSpace(string(ssh.MarshalAuthorizedKey(f.own))) + `"}`
	if got := <-f.host.Lines; got != want {
		t.Fatalf("line = %q, want %q", got, want)
	}
	if strings.Contains(want, "PRIVATE") {
		t.Fatal("a private key was sent")
	}
}

func TestAnotherHostKeyStopsBeforeAnythingIsSent(t *testing.T) {
	f := newFixture(t, answers(okAnswer))
	other, _ := pairclienttest.NewKey(t)
	f.tok.HostKeyFingerprint = ssh.FingerprintSHA256(other.PublicKey())
	_, err := f.redeem(5 * time.Second)
	ce := wantCode(t, err, control.CodeHostKeyMismatch)
	if !strings.Contains(ce.Message, f.tok.HostKeyFingerprint) || !strings.Contains(ce.Message, f.host.Fingerprint) {
		t.Fatalf("the message names no both fingerprints: %q", ce.Message)
	}
	noLine(t, f)
}

func TestAnotherHostKeyTypeIsNotAcceptedAndNothingIsSent(t *testing.T) {
	f := newFixture(t, answers(okAnswer))
	f.tok.HostKeyType = ssh.KeyAlgoECDSA256
	_, err := f.redeem(5 * time.Second)
	wantCode(t, err, control.CodePairUnreachable)
	noLine(t, f)
	f.tok.HostKeyType = "ssh-dss"
	_, err = f.redeem(5 * time.Second)
	wantCode(t, err, control.CodeTokenInvalid)
}

func TestAKeyTheHostDoesNotAcceptIsUnreachableAndSendsNothing(t *testing.T) {
	f := newFixture(t, answers(okAnswer))
	_, other := pairclienttest.NewKey(t)
	f.tok.Key = string(other)
	_, err := f.redeem(5 * time.Second)
	ce := wantCode(t, err, control.CodePairUnreachable)
	if !strings.Contains(ce.Message, "single-use key") {
		t.Fatalf("message = %q", ce.Message)
	}
	noLine(t, f)
}

func TestARefusalOfTheHostIsPassedOnCleaned(t *testing.T) {
	f := newFixture(t, answers(`{"v":1,"error":{"code":"no-invitation","message":"x"}}`+"\n"))
	_, err := f.redeem(5 * time.Second)
	wantCode(t, err, control.CodeNoInvitation)

	f = newFixture(t, answers(`{"v":1,"error":{"code":"limit","message":"too \u001b[31mred\u001b[0m\r\nand `+strings.Repeat("x", 500)+`"}}`+"\n"))
	_, err = f.redeem(5 * time.Second)
	ce := wantCode(t, err, control.CodePairRefused)
	if strings.ContainsAny(ce.Message, "\x1b\r\n") || len(ce.Message) > 400 || !strings.Contains(ce.Message, "limit") {
		t.Fatalf("message = %q", ce.Message)
	}
}

func TestAnAnswerThatIsNotOneValidLineIsUnclear(t *testing.T) {
	for name, answer := range map[string]string{
		"too large":      `{"v":1,"error":{"code":"x","message":"` + strings.Repeat("a", 5000) + `"}}` + "\n",
		"not json":       "hello\n",
		"no line end":    `{"v":1,"ok":true,"result":{"id":"office"}}`,
		"two lines":      okAnswer + okAnswer,
		"unknown field":  `{"v":1,"ok":true,"result":{"id":"office"},"extra":1}` + "\n",
		"escrow unasked": `{"v":1,"ok":true,"result":{"id":"office","escrow":true}}` + "\n",
		"other version":  `{"v":2,"ok":true,"result":{"id":"office"}}` + "\n",
		"other id":       `{"v":1,"ok":true,"result":{"id":"intruder"}}` + "\n",
		"ok with error":  `{"v":1,"ok":true,"result":{"id":"office"},"error":{"code":"x","message":"y"}}` + "\n",
		"neither":        `{"v":1}` + "\n",
		"empty":          "",
		"answer in body": `{"v":1,"ok":true,"result":{"id":"office"}} trailing` + "\n",
	} {
		f := newFixture(t, answers(answer))
		_, err := f.redeem(5 * time.Second)
		ce := wantCode(t, err, control.CodePairUnclear)
		if name == "too large" && !strings.Contains(ce.Message, "may be paired") {
			t.Fatalf("%s: message = %q", name, ce.Message)
		}
	}
}

func TestNoAnswerInTimeIsUnclearNotAFailure(t *testing.T) {
	f := newFixture(t, func(string) []byte { return nil })
	start := time.Now()
	_, err := f.redeem(300 * time.Millisecond)
	ce := wantCode(t, err, control.CodePairUnclear)
	if !strings.Contains(ce.Message, "may be paired") || time.Since(start) > testwait.Scale(10*time.Second) {
		t.Fatalf("message %q after %s", ce.Message, time.Since(start))
	}
}

func TestAHostThatDoesNotListenIsUnreachable(t *testing.T) {
	f := newFixture(t, answers(okAnswer))
	f.tok.Port = 1
	_, err := f.redeem(5 * time.Second)
	wantCode(t, err, control.CodePairUnreachable)
}

func TestRedeemLogsInAsTheAccountOfTheRoleOfTheToken(t *testing.T) {
	for _, c := range []struct {
		token, host string
		ok          bool
	}{{"read", "read", true}, {"propose", "propose", true}, {"read", "propose", false}, {"propose", "read", false}} {
		invite, pem := pairclienttest.NewKey(t)
		own, _ := pairclienttest.NewKey(t)
		host := pairclienttest.Start(t, pairclienttest.Options{Invite: invite.PublicKey(), Role: c.host, Answer: answers(okAnswer)})
		tok := pairtoken.Token{Address: host.Address, Port: host.Port, HostKeyType: host.KeyType, HostKeyFingerprint: host.Fingerprint,
			ID: "office", Role: c.token, Expires: time.Now().Add(time.Hour), Key: string(pem)}
		res, err := Redeem(context.Background(), tok, nil, own.PublicKey(), "", testwait.Scale(5*time.Second))
		if c.ok && (err != nil || res.ID != "office") {
			t.Errorf("%+v: %+v, %v", c, res, err)
		}
		if !c.ok {
			wantCode(t, err, control.CodePairUnreachable)
		}
	}
}
