package cli

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairtoken"
)

func asRoot(t *testing.T) {
	t.Helper()
	old := hostEnv.euid
	hostEnv.euid = func() int { return 0 }
	t.Cleanup(func() { hostEnv.euid = old })
}

// inventedToken is a token that decodes; its key is no key, since the service is a fake.
func inventedToken(t *testing.T) string {
	t.Helper()
	tok, err := pairtoken.Encode(pairtoken.Token{Address: "203.0.113.7", Port: 22, HostKeyType: "ssh-ed25519", HostKeyFingerprint: "SHA256:demoDemo",
		ID: "office", Role: pairtoken.RoleRead, Expires: time.Now().Add(time.Hour), Key: "invented-key-text"})
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func redeemHandlers(answer any, got *json.RawMessage) fakeHandlers {
	return fakeHandlers{control.ControlRedeemCommand: func(raw json.RawMessage) any { *got = raw; return answer }}
}

func TestRedeemSendsTheTokenToTheServiceAndShowsTheResultWithoutIt(t *testing.T) {
	asRoot(t)
	var got json.RawMessage
	startFakeHostService(t, redeemHandlers(control.RedeemResult{Address: "203.0.113.7", Port: 22, ID: "office", Role: "read",
		KeyType: "ssh-ed25519", Fingerprint: "SHA256:demoDemo"}, &got))
	token := inventedToken(t)
	// A script of root hands the token over without a terminal of its own.
	useControllingTerminal(t, false)
	code, out, errOut := runWithStdin(t, token+"\n", "control", "redeem", "--stdin", "--output", "json")
	if code != 0 || !strings.Contains(string(got), token) {
		t.Fatalf("code %d, sent %s, stderr %q", code, got, errOut)
	}
	for _, want := range []string{"203.0.113.7", "office", "SHA256:demoDemo"} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout lacks %q: %s", want, out)
		}
	}
	if strings.Contains(out+errOut, token) {
		t.Fatal("the token is shown")
	}
}

func TestRedeemAsksForTheTokenWithoutEchoAtTheTerminal(t *testing.T) {
	asRoot(t)
	var got json.RawMessage
	startFakeHostService(t, redeemHandlers(control.RedeemResult{ID: "office"}, &got))
	token := inventedToken(t)
	useVaultTerminal(t, false, token)
	if code, out, errOut := run(t, "control", "redeem"); code != 0 || !strings.Contains(string(got), token) || strings.Contains(out+errOut, token) {
		t.Fatalf("code %d, sent %s, out %q %q", code, got, out, errOut)
	}
}

func TestRedeemNeedsRootAndAPersonAndTakesNoArgument(t *testing.T) {
	var got json.RawMessage
	fake := startFakeHostService(t, redeemHandlers(control.RedeemResult{}, &got))
	token := inventedToken(t)
	useControllingTerminal(t, true)
	if code, _, errOut := runWithStdin(t, token+"\n", "control", "redeem", "--stdin"); code == 0 || !strings.Contains(errOut, "sudo") {
		t.Fatalf("not root: code %d, stderr %q", code, errOut)
	}
	asRoot(t)
	if code, _, errOut := runWithStdin(t, token+"\n", "control", "redeem", "--stdin", "--agent"); code == 0 || !strings.Contains(errOut, "not for an agent") {
		t.Fatalf("agent: code %d, stderr %q", code, errOut)
	}
	if code, _, _ := run(t, "control", "redeem", token); code == 0 {
		t.Fatal("the token was taken as an argument")
	}
	if fake.count(control.ControlRedeemCommand) != 0 {
		t.Fatal("the service was asked")
	}
}

func TestRedeemNamesTheNextStepOfEveryRefusal(t *testing.T) {
	asRoot(t)
	token := inventedToken(t)
	for code, want := range map[string]string{
		control.CodeTokenInvalid:    "Copy the whole token again",
		control.CodeTokenExpired:    "sudo qhost control invite",
		control.CodeNoInvitation:    "used already",
		control.CodeHostKeyMismatch: "Do not connect",
		control.CodePairUnreachable: "SSH port",
		control.CodePairRefused:     "sudo qhost control invite",
		control.CodePairUnclear:     "qhost control list",
	} {
		var got json.RawMessage
		startFakeHostService(t, redeemHandlers(control.NewError(code, "the message of "+code), &got))
		useControllingTerminal(t, true)
		exit, _, errOut := runWithStdin(t, token+"\n", "control", "redeem", "--stdin")
		if exit == 0 || !strings.Contains(errOut, "the message of "+code) || !strings.Contains(errOut, want) {
			t.Errorf("%s: exit %d, stderr %q", code, exit, errOut)
		}
		if code == control.CodePairUnclear && !strings.Contains(errOut, "qhost control remove office") {
			t.Errorf("unclear: the station is not named: %q", errOut)
		}
	}
}
