package hostservice

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/pairclient/pairclienttest"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/pairtoken"
)

// redeemToken makes a fake host answering answer and the token that names it, valid for expires from the clock of
// the test service.
func redeemToken(t *testing.T, answer string, expires time.Duration) (string, *pairclienttest.Host) {
	t.Helper()
	invite, pem := pairclienttest.NewKey(t)
	host := pairclienttest.Start(t, pairclienttest.Options{Invite: invite.PublicKey(), Answer: func(string) []byte { return []byte(answer) }})
	token, err := pairtoken.Encode(pairtoken.Token{Address: host.Address, Port: host.Port, HostKeyType: host.KeyType,
		HostKeyFingerprint: host.Fingerprint, ID: "office", Role: pairtoken.RoleRead, Expires: serviceNow.Add(expires), Key: string(pem)})
	if err != nil {
		t.Fatal(err)
	}
	return token, host
}

func noSecretInLog(t *testing.T, e env, secrets ...string) {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(e.stateDir, "logs", "*.jsonl"))
	all := e.logs.String()
	for _, f := range files {
		data, _ := os.ReadFile(f)
		all += string(data)
	}
	for _, s := range append(secrets, "PRIVATE KEY") {
		if strings.Contains(all, s) {
			t.Fatalf("a secret reached a log: %q", s)
		}
	}
}

func TestRedeemingKeepsThePairingAfterTheHostRegisteredTheKey(t *testing.T) {
	e := start(t, 0)
	token, host := redeemToken(t, `{"v":1,"ok":true,"result":{"id":"office"}}`+"\n", time.Hour)
	var res control.RedeemResult
	if err := e.do(control.ControlRedeemCommand, control.RedeemArgs{Token: token}, &res); err != nil {
		t.Fatal(err)
	}
	if res.ID != "office" || res.Address != host.Address || res.Port != host.Port || res.Fingerprint != host.Fingerprint || res.Role != "read" {
		t.Fatalf("result = %+v", res)
	}
	checkKept(t, e, token)
}

// checkKept checks what a redemption leaves: the pairing, the key file, the entry of the log and no secret.
func checkKept(t *testing.T, e env, token string) {
	t.Helper()
	list, err := mustOpen(t, e).List()
	if err != nil || len(list) != 1 || list[0].ID != "office" || !list[0].PairedAt.Equal(serviceNow) {
		t.Fatalf("pairings = %+v, %v", list, err)
	}
	if info, err := os.Stat(filepath.Join(e.stateDir, pairings.KeyFile)); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("key file: %v, %v", info, err)
	}
	got := e.entries(t)
	if len(got) != 1 || got[0].Entry.Action != auditlog.OperationControlRedeem || got[0].Entry.Result != auditlog.ResultSuccess || got[0].Entry.Station != "office" {
		t.Fatalf("log = %+v", got)
	}
	noSecretInLog(t, e, token)
	if data, _ := os.ReadFile(filepath.Join(e.stateDir, pairings.File)); strings.Contains(string(data), "PRIVATE") || strings.Contains(string(data), token) {
		t.Fatal("the pairings file holds a secret")
	}
}

func mustOpen(t *testing.T, e env) *pairings.Store {
	t.Helper()
	s, err := pairings.Open(e.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestRedeemingOffersTheKeyForTheBackupKeysAndSaysWhetherItWasTaken(t *testing.T) {
	for answer, want := range map[string]bool{
		`{"v":1,"ok":true,"result":{"id":"office","escrow":true}}` + "\n": true, `{"v":1,"ok":true,"result":{"id":"office"}}` + "\n": false,
	} {
		e := start(t, 0)
		token, host := redeemToken(t, answer, time.Hour)
		var res control.RedeemResult
		if err := e.do(control.ControlRedeemCommand, control.RedeemArgs{Token: token}, &res); err != nil || res.KeepsBackupKeys != want {
			t.Fatalf("result = %+v, %v", res, err)
		}
		key, err := pairings.LoadEscrowKey(e.stateDir)
		if err != nil {
			t.Fatal(err)
		}
		if line := <-host.Lines; !strings.Contains(line, `"escrow":"`+key.Recipient()+`"`) || strings.Contains(line, key.Text()) {
			t.Fatal("the host did not get the public half alone")
		}
		noSecretInLog(t, e, token, key.Text())
	}
}

func TestRedeemingRefusalsKeepNothing(t *testing.T) {
	for name, c := range map[string]struct {
		answer  string
		expires time.Duration
		code    string
		line    bool
	}{
		"expired":       {`{"v":1,"ok":true,"result":{"id":"office"}}` + "\n", -time.Second, control.CodeTokenExpired, false},
		"no invitation": {`{"v":1,"error":{"code":"no-invitation","message":"x"}}` + "\n", time.Hour, control.CodeNoInvitation, true},
		"unclear":       {"garbage\n", time.Hour, control.CodePairUnclear, true},
	} {
		e := start(t, 0)
		token, host := redeemToken(t, c.answer, c.expires)
		err := e.do(control.ControlRedeemCommand, control.RedeemArgs{Token: token}, nil)
		wantCode(t, err, c.code)
		if got := len(host.Lines) == 1; got != c.line {
			t.Fatalf("%s: host got a line = %v", name, got)
		}
		if list, _ := mustOpen(t, e).List(); len(list) != 0 {
			t.Fatalf("%s: pairings = %+v", name, list)
		}
		got := e.entries(t)
		if len(got) != 1 || got[0].Entry.Action != auditlog.OperationControlRedeem || got[0].Entry.Result != auditlog.ResultFailure ||
			got[0].Entry.ErrorCode != c.code || got[0].Entry.Station != "office" {
			t.Fatalf("%s: log = %+v", name, got)
		}
		noSecretInLog(t, e, token)
	}
}

func TestRedeemingNeedsRootAndAValidToken(t *testing.T) {
	e := start(t, 4100)
	err := e.do(control.ControlRedeemCommand, control.RedeemArgs{Token: "x"}, nil)
	wantCode(t, err, control.CodeNotRoot)
	root := start(t, 0)
	for _, tok := range []string{"", "not a token", pairtoken.Prefix + "AAAA"} {
		wantCode(t, root.do(control.ControlRedeemCommand, control.RedeemArgs{Token: tok}, nil), control.CodeTokenInvalid)
	}
	if _, err := os.Stat(filepath.Join(root.stateDir, pairings.KeyFile)); err == nil {
		t.Fatal("a key was made for an invalid token")
	}
}
