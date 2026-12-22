package controlcli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/redact"
	"github.com/castrowithcee/qatlas-kit/vault"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairclient/pairclienttest"
)

const (
	passphrase = "an invented passphrase"
	backupKey  = "an invented backup key"
)

// ownEnv is the environment of a user who is no root on a computer without a host service.
func ownEnv(t *testing.T, dir string, term Terminal) Env {
	t.Helper()
	return Env{Dir: dir, Terminal: term, Facts: Facts{Euid: func() int { return 1000 }, HasService: func() bool { return false }}}
}

// ownRun is a user's command line on a computer with an own station in dir, who types the values in turn.
type ownRun struct {
	t     *testing.T
	dir   string
	host  *pairclienttest.Invited
	asked []string
}

func (r *ownRun) run(stdin string, typed []string, args ...string) (code int, stdout, stderr string) {
	r.t.Helper()
	r.asked = nil
	return runEnv(r.t, ownEnv(r.t, r.dir, typing(r.t, &r.asked, typed...)), stdin, args...)
}

func (r *ownRun) withoutStation() {
	r.t.Helper()
	// A command that needs the station names the way to make it, and writes nothing.
	code, _, stderr := r.run("", nil, "hosts")
	if code == 0 || !strings.Contains(stderr, "qhost control redeem") || len(r.asked) != 0 {
		r.t.Fatalf("hosts without a station: code %d, asked %v, stderr %q", code, r.asked, stderr)
	}
	if _, err := os.Stat(r.dir); err == nil {
		r.t.Fatal("a command other than redeem made the station")
	}
}

func (r *ownRun) redeem() {
	r.t.Helper()
	code, stdout, stderr := r.run(r.host.Token+"\n", []string{passphrase, passphrase}, "redeem", "--stdin", "--output", "json")
	if code != 0 || !strings.Contains(stdout, "office") {
		r.t.Fatalf("redeem: code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	// The recovery key shows once, the passphrase and the token never, and nothing names sudo.
	if strings.Count(stderr, "Recovery key: ") != 1 || !strings.Contains(stderr, "without root") || strings.Contains(stderr, passphrase) ||
		strings.Contains(stdout+stderr, r.host.Token) || strings.Contains(stderr+stdout, "sudo") {
		r.t.Fatalf("redeem output: %q / %q", stdout, stderr)
	}
}

// hosts asks for the hosts and returns the name of the first.
func (r *ownRun) hosts() string {
	r.t.Helper()
	code, stdout, stderr := r.run("", []string{passphrase}, "hosts", "--output", "json")
	var rows []map[string]any
	if err := json.Unmarshal([]byte(stdout), &rows); err != nil || code != 0 || len(rows) != 1 || rows[0]["state"] != "reachable" {
		r.t.Fatalf("hosts: code %d, %v, stdout %q, stderr %q", code, err, stdout, stderr)
	}
	if len(r.asked) != 1 || !strings.Contains(r.asked[0], "hidden") || !strings.Contains(stderr, r.dir) || strings.Contains(stderr, "Recovery key") {
		r.t.Fatalf("asked %v, stderr %q", r.asked, stderr)
	}
	return rows[0]["name"].(string)
}

func (r *ownRun) refusals() {
	r.t.Helper()
	// A wrong passphrase is refused and not shown, and so is a question without a terminal.
	code, _, stderr := r.run("", []string{"wrong"}, "hosts")
	if code == 0 || strings.Contains(stderr, "wrong\n") || !strings.Contains(stderr, "does not unlock") {
		r.t.Fatalf("wrong passphrase: code %d, stderr %q", code, stderr)
	}
	code, _, stderr = runEnv(r.t, ownEnv(r.t, r.dir, terminalOfNoTerminal()), "", "hosts")
	if code == 0 || !strings.Contains(stderr, "at a terminal") {
		r.t.Fatalf("no terminal: code %d, stderr %q", code, stderr)
	}
}

func TestTheOwnStationIsMadeByTheFirstCouplingAndOpenedByTheNextCommands(t *testing.T) {
	r := &ownRun{t: t, dir: filepath.Join(t.TempDir(), ".qatlas", "qhost", "control"), host: pairclienttest.StartInvited(t, "office", backupKey)}
	r.withoutStation()
	r.redeem()
	name := r.hosts()
	code, stdout, stderr := r.run("", []string{passphrase}, "propose", "updates", "--host", name, "--output", "json")
	// The one sudo is what an administrator runs on the other host to permit it.
	if code != 0 || !strings.Contains(stdout, "open") || strings.Count(stderr, "sudo") != 1 || !strings.Contains(stderr, "an administrator on "+name+" runs 'sudo ") {
		t.Fatalf("propose: code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	r.refusals()
}

func TestThePassphraseIsChangedWithTheOldOneAndAMissingRecoveryKeyIsMadeAgain(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "control")
	host := pairclienttest.StartInvited(t, "office", backupKey)
	var asked []string
	// The token is typed at the terminal as well, asked after the passphrase of the new station.
	if code, _, stderr := runEnv(t, ownEnv(t, dir, typing(t, &asked, passphrase, passphrase, host.Token)), "", "redeem"); code != 0 {
		t.Fatalf("redeem: code %d, stderr %q", code, stderr)
	}

	// The two entries of the new passphrase must be the same.
	code, _, stderr := runEnv(t, ownEnv(t, dir, typing(t, &asked, passphrase, "second one", "other")), "", "passphrase")
	if code == 0 || !strings.Contains(stderr, "differ") {
		t.Fatalf("differing entries: code %d, stderr %q", code, stderr)
	}
	code, _, stderr = runEnv(t, ownEnv(t, dir, typing(t, &asked, passphrase, "second one", "second one")), "", "passphrase")
	if code != 0 || !strings.Contains(stderr, "recovery key stays valid") {
		t.Fatalf("passphrase: code %d, stderr %q", code, stderr)
	}

	// Create ended before the recovery key: the next command makes it after the unlock and shows it once.
	if err := os.Remove(filepath.Join(dir, "key.recovery")); err != nil {
		t.Fatal(err)
	}
	code, _, stderr = runEnv(t, ownEnv(t, dir, typing(t, &asked, "second one")), "", "hosts")
	if code != 0 || strings.Count(stderr, "Recovery key: ") != 1 {
		t.Fatalf("hosts: code %d, stderr %q", code, stderr)
	}
}

func TestTheOwnStationIsNotForAnAgentOrForRoot(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "control")
	var asked []string
	code, _, stderr := runEnv(t, ownEnv(t, dir, typing(t, &asked)), "", "hosts", "--agent")
	if code == 0 || !strings.Contains(stderr, "not for an agent") || len(asked) != 0 {
		t.Fatalf("agent: code %d, asked %v, stderr %q", code, asked, stderr)
	}
	env := ownEnv(t, dir, typing(t, &asked))
	env.Facts.Euid = func() int { return 0 }
	for _, args := range [][]string{{"hosts"}, {"passphrase"}} {
		if code, _, stderr = runEnv(t, env, "", args...); code == 0 || !strings.Contains(stderr, "without sudo") {
			t.Fatalf("%v as root: code %d, stderr %q", args, code, stderr)
		}
	}
}

func TestTheTextOfTheOwnStationNamesNoServiceAndNoSudoWhereItDoesNotHold(t *testing.T) {
	for _, step := range []string{rekeyAgain, rekeyNextSteps["not-saved"], rekeyNextSteps["unclear"], rekeyRefusals[control.CodeBadRequest], coupleAgain,
		rekeySummary(controlRekeyOpen())} {
		own := ownText.Replace(step)
		for _, bad := range []string{"journalctl", "area control", "'sudo qhost control rekey'", "'sudo qhost control redeem'"} {
			if strings.Contains(own, bad) {
				t.Errorf("%q names %s", own, bad)
			}
		}
	}
	// What runs on the coupled host keeps its sudo.
	if got := ownText.Replace(coupleAgain); !strings.Contains(got, "'sudo qhost control invite --role propose'") {
		t.Errorf("coupleAgain = %q", got)
	}
}

func TestCtrlCEndsTheNetworkAndLocksTheStation(t *testing.T) {
	dir := existingStation(t)
	o := &own{env: ownEnv(t, dir, terminalOf()), dir: dir}
	o.env.Secrets = &redact.Redactor{}
	ctx, cancel := context.WithCancel(t.Context())
	cmd := &cobra.Command{}
	cmd.SetContext(ctx)
	if state, err := o.begin(cmd); err != nil || state != vault.StateLocked {
		t.Fatalf("begin: %v, %v", state, err)
	}
	if err := o.station.Unlock(passphrase); err != nil {
		t.Fatal(err)
	}
	cancel()
	err := o.Failure(o.Run(t.Context(), time.Minute, control.HostsCommand, control.HostsArgs{}, nil))
	var f *cli.Failure
	if !errors.As(err, &f) || !errors.Is(f, context.Canceled) || !strings.Contains(f.Message, "interrupted") {
		t.Fatalf("run = %v", err)
	}
	o.Close()
	if state, err := o.station.State(); err != nil || state != vault.StateLocked {
		t.Fatalf("after Close: %v, %v", state, err)
	}
}
