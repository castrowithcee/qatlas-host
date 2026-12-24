package controlcli

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-host/internal/ownstation"
	"github.com/castrowithcee/qatlas-host/internal/pairclient/pairclienttest"
)

const webProfile = "format: 1\nupdates:\n  automatic: true\n"

// profileFake is a control station whose hosts all answer with state.
func profileFake(own bool, states ...string) fakeBackend {
	res := control.ProfileProposeResult{Format: 1}
	for _, s := range states {
		res.Hosts = append(res.Hosts, control.ProfileHost{Name: s + ".example.org", State: s})
	}
	return newFake(own, map[string]any{control.ControlProfileProposeCommand: res,
		control.ProfileSourceFileCommand: control.ProfileSourceFileResult{Path: "web.yaml", Fits: true, Content: webProfile}})
}

// stdinOf is a terminal whose standard input holds text.
func stdinOf(text string) Terminal {
	term := terminalOf()
	term.Stdin = func() io.Reader { return strings.NewReader(text) }
	return term
}

func proposeTheProfile(t *testing.T, b Backend, stdin string, args ...string) (int, string, string) {
	t.Helper()
	return runControl(t, b, stdinOf(stdin), append([]string{"propose", "profile"}, args...)...)
}

// sentProfile returns what the station was asked about the profile: the request that sends it, else the look. It asserts
// that there is one look before at most one request that sends.
func sentProfile(t *testing.T, b fakeBackend) (a control.ProfileProposeArgs, ok bool) {
	t.Helper()
	looks, sends := 0, 0
	for _, line := range *b.asked {
		command, raw, _ := strings.Cut(line, " ")
		if command != control.ControlProfileProposeCommand && command != control.ControlProfileAssignCommand {
			continue
		}
		a = control.ProfileProposeArgs{}
		if err := json.Unmarshal([]byte(raw), &a); err != nil {
			t.Fatalf("asked %q, %v", *b.asked, err)
		}
		if ok = true; a.Confirm {
			sends++
		} else {
			looks++
		}
	}
	if looks > 1 || sends > 1 || sends > 0 && looks == 0 {
		t.Fatalf("asked %q", *b.asked)
	}
	return a, ok
}

func TestAProfileOfEverySourceIsSentWithoutWhereItComesFrom(t *testing.T) {
	path := filepath.Join(t.TempDir(), "my-customer.yaml")
	if err := os.WriteFile(path, []byte(webProfile), 0o600); err != nil {
		t.Fatal(err)
	}
	shipped, err := profile.ShippedOffer("web-host-caddy", "en")
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		args  []string
		stdin string
		text  string
	}{
		"shipped":        {[]string{"--shipped", "web-host-caddy"}, "", string(shipped)},
		"profile source": {[]string{"--source-file", "web.yaml"}, "", webProfile},
		"file":           {[]string{"--file", path}, "", webProfile},
		"standard input": {[]string{"--file", "-"}, webProfile, webProfile},
	} {
		b := profileFake(false, control.ProfileHostSubmitted, control.ProfileHostSubmitted)
		code, stdout, stderr := proposeTheProfile(t, b, tc.stdin, append(tc.args, "role", "--host", "a", "--host", "b", "--reason", "web hosts", "--confirm")...)
		got, _ := sentProfile(t, b)
		if code != 0 || got.Profile != tc.text || got.Layer != "role" || got.Reason != "web hosts" || !got.Confirm || !slices.Equal(got.Hosts, []string{"a", "b"}) {
			t.Errorf("%s: code %d, sent %+v, stdout %q, stderr %q", name, code, got, stdout, stderr)
		}
		for _, word := range []string{"web-host-caddy", "web.yaml", "my-customer", path} {
			if strings.Contains(b.last(), word) {
				t.Errorf("%s: the station was told %q", name, word)
			}
		}
		if !strings.Contains(stderr, "| format: 1") || !strings.Contains(stderr, "2 of 2 hosts") {
			t.Errorf("%s: stderr %q", name, stderr)
		}
	}
}

func TestWithoutAConfirmationTheProfileIsOnlyShown(t *testing.T) {
	b := profileFake(false, control.ProfileHostReady, control.ProfileHostTooOld)
	code, stdout, stderr := proposeTheProfile(t, b, webProfile, "role", "--file", "-", "--group", "Family", "--output", "json")
	got, _ := sentProfile(t, b)
	wantRun(t, code, 2, stdout, stderr, []string{control.ProfileHostReady, control.ProfileHostTooOld, `"profile"`}, []string{"automatic: true", "was not sent", "--confirm"})
	if got.Confirm || got.Group == nil || *got.Group != "Family" {
		t.Fatalf("asked %+v", got)
	}
}

func TestAProfileThatDoesNotFitOrACallThatIsNotForItSendsNothing(t *testing.T) {
	const marker = "zz-marker"
	to := []string{"--host", "a", "--confirm"}
	for name, tc := range map[string]struct {
		own        bool
		args       []string
		stdin      string
		code       int
		wantStderr string
	}{
		"password":            {false, []string{"base", "--file", "-"}, "format: 1\nadmin:\n  user: demo\n  password: " + marker + "\n", 1, "password"},
		"wrong field":         {false, []string{"role", "--file", "-"}, "format: 1\nupdates:\n  automatic: " + marker + "\n", 1, "updates"},
		"control character":   {false, []string{"role", "--file", "-"}, webProfile + "#\x1b[2J\n", 1, "control character"},
		"too large":           {false, []string{"role", "--file", "-"}, webProfile + "#" + strings.Repeat("x", control.ProfileProposeMaxBytes), 2, "too large"},
		"agent":               {false, []string{"role", "--file", "-", "--agent"}, webProfile, 1, "not for an agent"},
		"agent, own station":  {true, []string{"role", "--file", "-", "--agent"}, webProfile, 1, "not for an agent"},
		"unknown layer":       {false, []string{"top", "--file", "-"}, webProfile, 2, "layer"},
		"no source":           {false, []string{"role"}, "", 2, "shipped"},
		"empty source":        {false, []string{"role", "--shipped", ""}, "", 2, "empty"},
		"two sources":         {false, []string{"role", "--file", "-", "--shipped", "secure-base"}, webProfile, 2, "shipped"},
		"unknown shipped":     {false, []string{"role", "--shipped", "other"}, "", 2, "secure-base"},
		"no such file":        {false, []string{"role", "--file", filepath.Join(t.TempDir(), "none.yaml")}, "", 2, "Check the path"},
		"hosts and group":     {false, []string{"role", "--file", "-", "--group", "Family"}, webProfile, 2, "group"},
		"own without sources": {true, []string{"role", "--source-file", "web.yaml"}, "", 2, "no profile source"},
	} {
		b := profileFake(tc.own, control.ProfileHostSubmitted)
		code, stdout, stderr := proposeTheProfile(t, b, tc.stdin, append(tc.args, to...)...)
		if code != tc.code || !strings.Contains(stderr, tc.wantStderr) || strings.Contains(stdout+stderr, marker) || strings.Contains(stderr, "\x1b") {
			t.Errorf("%s: code %d, stdout %q, stderr %q", name, code, stdout, stderr)
		}
		if len(*b.asked) != 0 {
			t.Errorf("%s: asked %q", name, *b.asked)
		}
	}
}

func TestAFileOfTheProfileSourceThatIsMissingOrDoesNotFitSendsNothing(t *testing.T) {
	args := []string{"role", "--source-file", "web.yaml", "--host", "a", "--confirm"}
	for code, want := range map[string]string{control.CodeNoProfileSource: "profile source set", control.CodeNotFound: "profile source status"} {
		b := profileFake(false)
		b.failures[control.ProfileSourceFileCommand] = control.NewError(code, "what happened")
		if exit, _, stderr := proposeTheProfile(t, b, "", args...); exit != 1 || !strings.Contains(stderr, want) {
			t.Errorf("%s: code %d, stderr %q", code, exit, stderr)
		}
	}
	b := profileFake(false)
	b.answers[control.ProfileSourceFileCommand] = control.ProfileSourceFileResult{Path: "web.yaml", Problem: "admin: a password"}
	if exit, _, stderr := proposeTheProfile(t, b, "", args...); exit != 1 || !strings.Contains(stderr, "admin: a password") {
		t.Errorf("code %d, stderr %q", exit, stderr)
	}
	if _, sent := sentProfile(t, b); sent {
		t.Error("the profile was sent")
	}
}

func TestEveryOutcomeOfAHostNamesItsNextStepAndIsNotRepeated(t *testing.T) {
	hosts := []control.ProfileHost{{Name: "ok", State: control.ProfileHostSubmitted, ID: "h-1"},
		{Name: "old", State: control.ProfileHostTooOld, Code: control.CodeCoupledUnsupported, NeedsVersion: control.StationProfileSince},
		{Name: "refused", State: control.ProfileHostRefused, Code: control.CodeCoupledRefused, Message: "no\x1b[2J"},
		{Name: "read", State: control.ProfileHostReadOnly, Code: control.CodeCoupledReadOnly},
		{Name: "format", State: control.ProfileHostFormat, HostFormat: 1},
		{Name: "unclear", State: control.ProfileHostUnclear, Code: control.CodeCoupledUnclear}}
	for _, code := range []string{control.CodeCoupledUnreachable, control.CodeCoupledTimeout, control.CodeCoupledInvalid, control.CodeHostKeyMismatch,
		control.CodeCoupledRejected, control.CodeCoupledWaiting, control.CodeRelayDenied, control.CodeInternal} {
		hosts = append(hosts, control.ProfileHost{Name: code, State: control.ProfileHostNotReached, Code: code})
	}
	for _, own := range []bool{false, true} {
		b := newFake(own, map[string]any{control.ControlProfileProposeCommand: control.ProfileProposeResult{Format: 1, Hosts: hosts}})
		code, stdout, stderr := proposeTheProfile(t, b, webProfile, "role", "--file", "-", "--host", "a", "--confirm", "--output", "json")
		var out struct{ Hosts []map[string]any }
		if err := json.Unmarshal([]byte(stdout), &out); err != nil || code != 1 || len(out.Hosts) != len(hosts) || !strings.Contains(stderr, "13 of 14 hosts did not") {
			t.Fatalf("code %d, %v, stdout %q, stderr %q", code, err, stdout, stderr)
		}
		for _, h := range out.Hosts {
			step, _ := h["next_step"].(string)
			// Whoever repeats the whole command would send the profile to the other hosts again.
			if step == "" || strings.Contains(step, "run the command again") || strings.Contains(step, "Run the command again") {
				t.Errorf("%v: %q", h["name"], step)
			}
		}
		if !strings.Contains(stdout, control.StationProfileSince) || strings.Count(stdout, "qhost control proposals --host unclear") != 1 {
			t.Errorf("stdout %q", stdout)
		}
		sentProfile(t, b)
	}
}

func TestALostAnswerOfTheHostServiceSaysThatTheProfileMayHaveArrived(t *testing.T) {
	// Only the request that sends loses its answer; the look before it changes nothing.
	b := lostSend{profileFake(false, control.ProfileHostReady)}
	code, _, stderr := proposeTheProfile(t, b, webProfile, "role", "--file", "-", "--host", "a", "--confirm")
	if code != 1 || !strings.Contains(stderr, "may have got the profile") || !strings.Contains(stderr, "qhost control proposals") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	b.failures[control.ControlProfileProposeCommand] = control.NewError(control.CodeNoSuchGroup, "no host is in this group")
	if code, _, stderr = proposeTheProfile(t, b, webProfile, "role", "--file", "-", "--group", "Friends", "--confirm"); code != 2 || !strings.Contains(stderr, "qhost control hosts") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
}

// lostSend is a station whose answer to the request that sends a profile is lost.
type lostSend struct{ fakeBackend }

func (f lostSend) Run(ctx context.Context, d time.Duration, command string, args, result any) error {
	if a, ok := args.(control.ProfileProposeArgs); ok && a.Confirm {
		return errors.New("read the answer: timeout")
	}
	return f.fakeBackend.Run(ctx, d, command, args, result)
}

func TestTheOwnStationSendsAProfileAndShowsHowItStands(t *testing.T) {
	r := &ownRun{t: t, dir: filepath.Join(t.TempDir(), "control"), host: pairclienttest.StartInvited(t, "office", backupKey)}
	r.redeem()
	name := r.hosts()
	send := []string{"propose", "profile", "role", "--file", "-", "--host", name, "--confirm", "--output", "json"}
	code, stdout, stderr := r.run(webProfile, []string{passphrase}, send...)
	wantRun(t, code, 0, stdout, stderr, []string{control.ProfileHostSubmitted, "h-0"}, []string{"1 of 1 hosts"})
	list := func(want ...string) {
		t.Helper()
		code, stdout, stderr := r.run("", []string{passphrase}, "proposals", "--host", name)
		wantRun(t, code, 0, stdout, stderr, append(want, "profile.receive", "role"), nil)
	}
	list(control.ProposalOpen)
	r.host.DecideProfiles(control.ProposalApplied, nil)
	list(control.ProposalApplied, control.ProfileOutcomeNone)

	_, _, _ = r.run(webProfile, []string{passphrase}, send...)
	r.host.DecideProfiles(control.ProposalApplied, &control.ProposalProfileOutcome{Aligned: 4, Open: 3})
	list(control.ProfileOutcomePartly, "3")

	r.host.OnProfile = func() []byte { return []byte("nonsense\n") }
	code, stdout, stderr = r.run(webProfile, []string{passphrase}, send...)
	wantRun(t, code, 1, stdout, stderr, []string{control.ProfileHostUnclear}, nil)
	r.host.Earlier.Store(true)
	code, stdout, stderr = r.run(webProfile, []string{passphrase}, send...)
	wantRun(t, code, 1, stdout, stderr, []string{control.ProfileHostTooOld, control.StationProfileSince}, nil)
	profiles := slices.DeleteFunc(r.host.Read(), func(line string) bool { return !strings.Contains(line, control.StationProfileCommand) })
	if len(profiles) != 3 {
		t.Fatalf("the host read %d profiles, want 3", len(profiles))
	}
}

func TestASessionSendsAProfileAndChecksItAgain(t *testing.T) {
	st, err := ownstation.New(t.Context(), ownstation.Options{Dir: filepath.Join(t.TempDir(), "control")})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.Create(passphrase); err != nil {
		t.Fatal(err)
	}
	s, host := NewSession(t.Context(), st), pairclienttest.StartInvited(t, "office", backupKey)
	if _, err := s.Command([]string{"control", "redeem", "--stdin"}, []byte(host.Token)); err != nil {
		t.Fatal(err)
	}
	group := ""
	a := control.ProfileProposeArgs{Group: &group, Layer: "role", Profile: webProfile, Confirm: true}
	if res, err := s.ControlProposeProfile(t.Context(), a); err != nil || len(res.Hosts) != 1 || res.Hosts[0].State != control.ProfileHostSubmitted {
		t.Fatalf("propose = %+v, %v", res, err)
	}
	a.Profile = "format: 1\nadmin:\n  user: demo\n  password: zz-marker\n"
	var ce *control.Error
	if _, err := s.ControlProposeProfile(t.Context(), a); !errors.As(err, &ce) || ce.Code != control.CodeInvalid || strings.Contains(err.Error(), "zz-marker") {
		t.Fatalf("a password: %v", err)
	}
	if lines := strings.Join(host.Read(), "\n"); strings.Count(lines, control.StationProfileCommand) != 1 || strings.Contains(lines, "zz-marker") {
		t.Fatalf("the host read %q", lines)
	}
}
