package pairclient

import (
	"context"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairclient/pairclienttest"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

// redeemBoth redeems with the way over qrelay beside the address of the token, which may be empty.
func (f fixture) redeemBoth() (Result, error) {
	return Redeem(context.Background(), f.tok, &pairings.Relay{Service: "ssh", Person: "Ada", Machine: "tower"}, f.own, f.recipient, testwait.Scale(20*time.Second))
}

func TestAHostWithoutADirectWayIsCoupledOverQrelay(t *testing.T) {
	f := newFixture(t, answers(okAnswer))
	relay := pairclienttest.StartRelay(t, f.host.HostPort())
	f.tok.Address, f.tok.Port = "", 0
	if res, err := f.redeemBoth(); err != nil || res.ID != "office" || len(relay.Calls(t)) != 1 {
		t.Fatalf("redeem = %+v, %v, calls %+v", res, err, relay.Calls(t))
	}
	<-f.host.Lines
	other, _ := pairclienttest.NewKey(t)
	f.tok.HostKeyFingerprint = ssh.FingerprintSHA256(other.PublicKey())
	_, err := f.redeemBoth()
	wantCode(t, err, control.CodeHostKeyMismatch)
	noLine(t, f)
}

func TestAPairingThatQrelayDoesNotConnectSaysWhyAndSendsNothing(t *testing.T) {
	f := newFixture(t, answers(okAnswer))
	relay := pairclienttest.StartRelay(t, f.host.HostPort())
	f.tok.Port = 1
	relay.Fail(t, "permission", "your user may not use this \x1b[2Jservice", "Ask whoever manages this client.")
	_, err := f.redeemBoth()
	ce := wantCode(t, err, control.CodeRelayDenied)
	if !strings.Contains(ce.Message, "both ways failed") || !strings.Contains(ce.Message, "your user may not use this [2Jservice") || strings.Contains(ce.Message, "\x1b") {
		t.Fatalf("message = %q", ce.Message)
	}
	t.Setenv("PATH", t.TempDir())
	f.tok.Address, f.tok.Port = "", 0
	_, err = f.redeemBoth()
	if ce = wantCode(t, err, control.CodeRelayMissing); strings.Contains(ce.Message, "both") {
		t.Fatalf("message = %q", ce.Message)
	}
	noLine(t, f)
}

func TestAPairingThatBreaksAfterTheKeyWasSentIsNotRepeatedOnTheOtherWay(t *testing.T) {
	for _, overRelay := range []bool{false, true} {
		var relay *pairclienttest.Relay
		f := newFixture(t, func(string) []byte { relay.Cut(); return []byte{} })
		relay = pairclienttest.StartRelay(t, f.host.HostPort())
		calls := 0
		if overRelay {
			f.tok.Port, calls = 1, 1
		}
		f.recipient = "age1example"
		_, err := f.redeemBoth()
		wantCode(t, err, control.CodePairUnclear)
		if n := len(relay.Calls(t)); len(f.host.Lines) != 1 || n != calls {
			t.Errorf("over qrelay %v: sent %d times, qrelay started %d times", overRelay, len(f.host.Lines), n)
		}
	}
}
