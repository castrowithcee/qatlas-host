package cli

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/pairtoken"
	"github.com/castrowithcee/qatlas-host/internal/sshdinfo"
	"github.com/castrowithcee/qatlas-host/internal/stationkeys"
)

// useInviteHost gives the command an invented host: an account that is set up below a temporary root, an SSH server
// and an address, and the action with an invented plan that records its arguments instead of reading the key file.
func useInviteHost(t *testing.T, setUp bool) {
	t.Helper()
	root := t.TempDir()
	useControlHost(t, root)
	if setUp {
		for _, a := range control.StationAccounts() {
			if made, err := controlHost(root, a, nil).Apply(context.Background()); err != nil || len(made) == 0 {
				t.Fatalf("setup: %v %v", made, err)
			}
		}
	}
	oldRoot, oldHost := controlAccountRoot, inviteHost
	controlAccountRoot = root
	t.Cleanup(func() { controlAccountRoot, inviteHost = oldRoot, oldHost })
	inviteHost.sshd = func(*cobra.Command) (sshdinfo.Info, error) {
		return sshdinfo.Info{Port: 2222, KeyType: "ssh-ed25519", Fingerprint: "SHA256:demoDemoDemo"}, nil
	}
	inviteHost.address = func() (string, error) { return "203.0.113.7", nil }
	if _, ok := changeEnv.registry().Lookup(hostchange.ActionControlInvite); ok {
		return
	}
	err := changeEnv.registry().Register(hostchange.Definition{
		ID: hostchange.ActionControlInvite,
		Plan: func(args []string, _ []byte) (hostchange.Plan, error) {
			return hostchange.Plan{
				Sentence: "Invite the station " + args[0] + ".",
				Commands: []hostchange.Command{{Argv: append([]string{"demo-invite"}, args...)}},
				Capture:  func(context.Context) (json.RawMessage, error) { return json.RawMessage(`{}`), nil },
			}, nil
		},
		Inverse: func(json.RawMessage) (hostchange.Plan, error) { return hostchange.Plan{Sentence: "Take it back."}, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestControlInviteShowsThePlanFirstThenPrintsTheTokenOnce(t *testing.T) {
	f := newChangeFixture(t, 0)
	useInviteHost(t, true)
	code, out, errOut := run(t, "control", "invite", "--id", "office")
	if code != 2 || strings.Contains(out, pairtoken.Prefix) || !strings.Contains(errOut, "Invite the station office.") ||
		!strings.Contains(errOut, "203.0.113.7") || len(f.w.calls) != 0 {
		t.Fatalf("code %d, stdout %q, stderr %q, ran %v", code, out, errOut, f.w.calls)
	}
	code, out, errOut = run(t, "control", "invite", "--id", "office", "--expires", "30m", "--confirm", "--output", "json")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	tok, err := pairtoken.Decode(decode(t, out)["token"].(string))
	if err != nil {
		t.Fatal(err)
	}
	checkInviteToken(t, tok, f.w.calls[0])
	noSecretLeft(t, f, errOut)
}

func TestControlInviteGivesTheRoleProposeToTheActionAndTheToken(t *testing.T) {
	f := newChangeFixture(t, 0)
	useInviteHost(t, true)
	code, out, errOut := run(t, "control", "invite", "--id", "desk", "--role", "propose", "--confirm", "--output", "json")
	if code != 0 || !strings.Contains(errOut, "the role propose") {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	tok, err := pairtoken.Decode(decode(t, out)["token"].(string))
	if err != nil || tok.Role != pairtoken.RolePropose || tok.ID != "desk" {
		t.Fatalf("token = %+v, %v", tok, err)
	}
	if call := strings.Fields(f.w.calls[0]); len(call) < 5 || call[4] != "propose" {
		t.Fatalf("ran %q", f.w.calls)
	}
	noSecretLeft(t, f, errOut)
}

func TestControlInviteNeedsTheAccountOfTheRole(t *testing.T) {
	f := newChangeFixture(t, 0)
	useInviteHost(t, false)
	read, _ := control.StationAccountOf(control.StationRoleRead)
	if _, err := controlHost(controlAccountRoot, read, nil).Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := run(t, "control", "invite", "--role", "propose", "--confirm"); code == 0 || !strings.Contains(errOut, "user qhost-control-propose") || len(f.w.calls) != 0 {
		t.Fatalf("propose: code %d, stderr %q, ran %v", code, errOut, f.w.calls)
	}
	if code, _, errOut := run(t, "control", "invite", "--confirm"); code != 0 {
		t.Fatalf("read: code %d, stderr %q", code, errOut)
	}
}

// checkInviteToken checks the token against the command the action ran: same key, same end.
func checkInviteToken(t *testing.T, tok pairtoken.Token, call string) {
	t.Helper()
	if tok.Address != "203.0.113.7" || tok.Port != 2222 || tok.ID != "office" || tok.Role != "read" || tok.HostKeyFingerprint != "SHA256:demoDemoDemo" {
		t.Fatalf("token = %+v", tok)
	}
	signer, err := ssh.ParsePrivateKey([]byte(tok.Key))
	if err != nil {
		t.Fatal(err)
	}
	f := strings.Fields(call)
	// The call is the name of the step, the id, the expiry, the key and what follows it.
	if want := base64.StdEncoding.EncodeToString(signer.PublicKey().Marshal()); f[3] != want {
		t.Fatal("the key in the token is not the key the action adds")
	}
	if f[2] != tok.Expires.Format(stationkeys.ExpiryLayout) || tok.Expires.Sub(time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)) > 31*time.Minute {
		t.Fatalf("expiry %s / %s", f[2], tok.Expires)
	}
}

// noSecretLeft fails if the private key or the token is in a command, the journal or the standard error.
func noSecretLeft(t *testing.T, f *changeFixture, errOut string) {
	t.Helper()
	all := strings.Join(f.w.calls, "") + errOut
	entries, _ := os.ReadDir(f.dir)
	for _, e := range entries {
		b, _ := os.ReadFile(filepath.Join(f.dir, e.Name()))
		all += string(b)
	}
	if strings.Contains(all, "PRIVATE KEY") || strings.Contains(all, pairtoken.Prefix) || len(f.audited) != 1 {
		t.Fatal("the private key or the token reached a command, the journal or the standard error")
	}
}

func TestControlInviteNeedsRootAPersonAValidOptionsAndTheAccount(t *testing.T) {
	f := newChangeFixture(t, 1000)
	useInviteHost(t, true)
	if code, _, errOut := run(t, "control", "invite", "--confirm"); code != 1 || !strings.Contains(errOut, "sudo") {
		t.Fatalf("not root: code %d, stderr %q", code, errOut)
	}
	hostEnv.euid = func() int { return 0 }
	if code, out, errOut := run(t, "control", "invite", "--confirm", "--agent"); code == 0 || strings.Contains(out, pairtoken.Prefix) || !strings.Contains(errOut, "not for an agent") {
		t.Fatalf("agent: code %d, stdout %q, stderr %q", code, out, errOut)
	}
	for _, args := range [][]string{{"--id", "Office"}, {"--role", "write"}, {"--expires", "25h"}, {"--expires", "0s"}, {"--address", "a b"}, {"--address", "h:22"}} {
		if code, _, _ := run(t, append([]string{"control", "invite", "--confirm"}, args...)...); code == 0 {
			t.Errorf("%v accepted", args)
		}
	}
	useInviteHost(t, false)
	if code, _, errOut := run(t, "control", "invite", "--confirm"); code == 0 || !strings.Contains(errOut, "update migrate") {
		t.Fatalf("no account: code %d, stderr %q", code, errOut)
	}
	if len(f.w.calls) != 0 {
		t.Fatalf("ran %v", f.w.calls)
	}
}

func TestTheActionOfTheInvitationFitsTheLineOfTheKeyFile(t *testing.T) {
	for _, a := range control.StationAccounts() {
		inv := stationkeys.Invitation{ID: "office", Expires: time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC), Key: "AAAAexample", Role: a.Role}
		if got := hostchange.InviteLine("office", inv.Expires.Format(stationkeys.ExpiryLayout), inv.Key, a.Role, false); got != inv.Line() {
			t.Fatalf("the action writes %q, stationkeys %q", got, inv.Line())
		}
		if _, ok := stationkeys.Parse(inv.Line()); ok {
			t.Fatal("an invitation is read as a station")
		}
	}
	if control.StationProgram != "/usr/local/bin/qhost" {
		t.Fatal("the action repeats the path of the program")
	}
}
