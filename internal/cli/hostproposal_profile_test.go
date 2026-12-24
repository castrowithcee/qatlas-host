package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-host/internal/host/profileoffer"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

const offeredText = "format: 1\n# web hosts\nssh: {harden: true, port: 40222}\nfirewall: {ports: []}\nupdates: {automatic: true}\n"

// offerFixture is a host with an assigned base profile and an open proposal of the control station office for the layer
// role. Its changes are invented: updates, hardening of SSH, a port to close, and two with a deadline.
type offerFixture struct {
	*changeFixture
	dir     string
	shown   control.ProposalShowResult
	reports []control.ProposalResultArgs
	steps   map[string][]profile.Step
	// onStep runs before each command that is no file step.
	onStep func(call string)
}

// Run writes files for real and records every other command.
func (f *offerFixture) Run(ctx context.Context, c hostchange.Command) ([]byte, error) {
	if c.Builtin {
		return hostchange.SystemExecutor{}.Run(ctx, c)
	}
	if f.onStep != nil {
		f.onStep(c.Display())
	}
	return f.w.Run(ctx, c)
}

func profileProposal(t *testing.T, layer, text string) control.ProposalShowResult {
	t.Helper()
	return profileProposalOf(t, control.ProposalStationProfile{Layer: layer, Profile: text})
}

func profileProposalOf(t *testing.T, of control.ProposalStationProfile) control.ProposalShowResult {
	t.Helper()
	store := proposals.New(t.TempDir(), "", nil, slog.New(slog.DiscardHandler), func(_ context.Context, _ string, content json.RawMessage) (any, *control.Error) {
		return content, nil
	}, proposals.IDPrefix(control.HostProposalIDPrefix))
	content, err := json.Marshal(of)
	if err != nil {
		t.Fatal(err)
	}
	p, err := store.SubmitAs(t.Context(), proposals.Submitter{UID: 4301, Station: "office"},
		control.ProposalSubmitArgs{Kind: control.ProposalKindStationProfile, Content: content, Reason: "web hosts"})
	if err != nil {
		t.Fatal(err)
	}
	return p.ProposalShowResult
}

func startOffer(t *testing.T) *offerFixture {
	t.Helper()
	root := t.TempDir()
	f := &offerFixture{changeFixture: newChangeFixture(t, 0), dir: filepath.Join(root, profile.Dir), shown: profileProposal(t, "role", offeredText)}
	if err := os.MkdirAll(f.dir, 0o750); err != nil {
		t.Fatal(err)
	}
	f.assign(t, profile.LayerBase, "format: 1\nareas: [deploy]\n")
	changeEnv.unitDir, changeEnv.exec = t.TempDir(), f
	f.steps = map[string][]profile.Step{
		"ssh": {{Action: hostchange.ActionSSHHarden}, {Action: hostchange.ActionSSHPort, Args: []string{"40222"}}},
		"firewall": {{Action: hostchange.ActionFirewallClose, Args: []string{"8080", "tcp"}, Port: &profile.PortUse{Reason: "old app", Listening: []string{"demo-web"}}},
			{Action: hostchange.ActionFirewallEnable}},
		"updates": {{Action: "demo.updates"}},
	}
	reg := hostchange.NewRegistry()
	if err := hostchange.RegisterProfileActions(reg, hostchange.ProfileHost{Root: root}); err != nil {
		t.Fatal(err)
	}
	for id, after := range map[string]time.Duration{"demo.updates": 0, hostchange.ActionSSHHarden: 0, hostchange.ActionFirewallClose: 0,
		hostchange.ActionSSHPort: hostchange.SSHPortRevertAfter, hostchange.ActionFirewallEnable: hostchange.FirewallEnableRevertAfter} {
		d := demoStep(id, after)
		plan := func([]string, []byte) (hostchange.Plan, error) {
			return hostchange.Plan{Sentence: "Run " + id + ".", Commands: []hostchange.Command{{Argv: []string{"demo-set", "step", id}}}, RevertAfter: after,
				Capture: func(context.Context) (json.RawMessage, error) { return json.RawMessage(`{}`), nil }}, nil
		}
		d.Plan = plan
		if err := reg.Register(d); err != nil {
			t.Fatal(err)
		}
	}
	f.useRegistry(reg)
	f.serve(t)
	useControllingTerminal(t, true)
	useStdin(t, strings.NewReader(""))
	oldDir, oldEnv, oldStation, oldFolders := profileDir, profileEnvOf, proposingStation, folders
	t.Cleanup(func() { profileDir, profileEnvOf, proposingStation, folders = oldDir, oldEnv, oldStation, oldFolders })
	folders.euid = func() int { return 0 }
	profileDir, profileEnvOf = func() string { return f.dir }, f.env
	proposingStation = func(string) error { return nil }
	return f
}

func (f *offerFixture) useRegistry(reg *hostchange.Registry) {
	changeEnv.registry = func() *hostchange.Registry { return reg }
}

func (f *offerFixture) assign(t *testing.T, l profile.Layer, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.dir, l.File()), []byte(text), 0o640); err != nil {
		t.Fatal(err)
	}
}

// env is the comparison of the invented host; a block without steps fits.
func (f *offerFixture) env() profile.Env {
	differ := func(block string) (out []string) {
		if len(f.steps[block]) > 0 {
			out = []string{block + " differs"}
		}
		return out
	}
	return profile.Env{Root: true,
		SSH: func(context.Context) (profile.SSHPlanner, error) {
			return func(profile.SSHWant) (profile.SSHNeed, error) {
				return profile.SSHNeed{Differences: differ("ssh"), Steps: f.steps["ssh"]}, nil
			}, nil
		},
		Firewall: func(context.Context, profile.SSHWant) (profile.FirewallPlanner, error) {
			return func([]profile.FirewallPort) profile.FirewallNeed {
				return profile.FirewallNeed{Differences: append(differ("firewall"), profile.FirewallExtraByHand+"3000:3010/tcp"), Steps: f.steps["firewall"]}
			}, nil
		},
		Admin: func(context.Context) (profile.AdminPlanner, error) {
			return func(user string, _ []string) (profile.AdminNeed, error) {
				return profile.AdminNeed{User: user, NoUser: len(f.steps["admin"]) > 0, Steps: f.steps["admin"]}, nil
			}, nil
		},
		Areas: func(context.Context) (profile.AreaPlanner, error) {
			return func([]string) ([]profile.AreaNeed, error) { return nil, nil }, nil
		},
		Updates: func(context.Context) (pkgmgr.AutoUpdates, error) {
			return pkgmgr.AutoUpdates{Supported: true, Active: len(f.steps["updates"]) == 0}, nil
		},
		SetUpUpdates: func(context.Context, pkgmgr.AutoUpdates) (profile.Step, error) { return f.steps["updates"][0], nil },
	}
}

func (f *offerFixture) serve(t *testing.T) {
	t.Helper()
	startFakeService(t, fakeHandlers{})
	startFakeHostService(t, fakeHandlers{
		control.ProposalShowCommand:    func(json.RawMessage) any { return f.shown },
		control.ProposalApproveCommand: func(json.RawMessage) any { return f.shown.ProposalInfo },
		control.ProposalResultCommand: func(raw json.RawMessage) any {
			var a control.ProposalResultArgs
			_ = json.Unmarshal(raw, &a)
			f.reports = append(f.reports, a)
			return f.shown.ProposalInfo
		},
	})
}

func (f *offerFixture) apply(t *testing.T, args ...string) (code int, out, errOut string) {
	t.Helper()
	return run(t, append([]string{"host", "apply", "--proposal", f.shown.ID}, args...)...)
}

// preview reads the preview as another program does.
func (f *offerFixture) preview(t *testing.T, args ...string) (p profileoffer.Preview, errOut string) {
	t.Helper()
	code, out, errOut := f.apply(t, append(args, "--output", "json")...)
	if code != 2 || json.Unmarshal([]byte(out), &p) != nil || p.Effect == "" {
		t.Fatalf("preview: code %d, out %q, err %q", code, out, errOut)
	}
	return p, errOut
}

// ran are the invented changes that ran, in order.
func (f *offerFixture) ran() string {
	var out []string
	for _, c := range f.w.calls {
		if id, ok := strings.CutPrefix(c, "demo-set step "); ok {
			out = append(out, id)
		}
	}
	return strings.Join(out, ",")
}

// untouched checks that nothing of the host changed and nothing was reported.
func (f *offerFixture) untouched(t *testing.T, name string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(f.dir, "role.yaml")); !errors.Is(err, os.ErrNotExist) || len(f.w.calls) != 0 || len(f.reports) != 0 {
		t.Fatalf("%s changed the host: %v, ran %v, reported %+v", name, err, f.w.calls, f.reports)
	}
}

func (f *offerFixture) outcome(t *testing.T, aligned, open int) {
	t.Helper()
	want := control.ProposalProfileOutcome{Aligned: aligned, Open: open}
	if len(f.reports) != 2 || !f.reports[0].Applied || f.reports[0].Profile != nil || f.reports[1].Profile == nil || *f.reports[1].Profile != want || f.reports[1].Message != "" {
		t.Fatalf("reported %+v, want the assignment and then %+v", f.reports, want)
	}
}

func actionsOf(p profileoffer.Preview) string {
	var out []string
	for _, c := range p.Changes {
		out = append(out, c.Action)
	}
	return strings.Join(out, ",")
}

func TestAnOfferedProfileIsShownWholeAndChangesNothingWithoutAConfirmation(t *testing.T) {
	f := startOffer(t)
	f.assign(t, profile.LayerRole, "format: 1\nupdates: {automatic: false}\n")
	p, errOut := f.preview(t)
	if order := actionsOf(p); order != "demo.updates,ssh.harden,firewall.close,ssh.port,firewall.enable" {
		t.Fatalf("order %s", order)
	}
	if p.Profile != offeredText || p.Station != "office" || p.Replaces == nil || p.Replaces.Station != "" || len(p.Blocks) != 4 || p.Changes[0].Access || !p.Changes[1].Access {
		t.Fatalf("preview %+v", p)
	}
	for _, want := range []string{"from control station office", "  | # web hosts", "assigned by hand", "  | -updates: {automatic: false}", "areas, from base", "ssh, from role",
		"Change 4 of 5, ssh, ssh.port", "NOT IN THIS APPROVAL", accessNote, `Port 8080 (tcp) closes: reason "old app", listening "demo-web"`,
		"demo-set step firewall.enable", profile.FirewallExtraByHand + "3000:3010/tcp", "Effect fingerprint: " + p.Effect} {
		if !strings.Contains(errOut, want) {
			t.Errorf("the preview lacks %q:\n%s", want, errOut)
		}
	}
	if len(f.w.calls) != 0 || len(f.reports) != 0 {
		t.Fatalf("the preview ran %v, reported %+v", f.w.calls, f.reports)
	}
}

func TestTheProposalOfAProfileNamesTheWayToItsPreview(t *testing.T) {
	f := startOffer(t)
	p, _ := f.preview(t)
	// A firewall without ports wants them all closed, so the empty list must arrive.
	if value, _ := json.Marshal(p.Blocks[1].Value); string(value) != `{"ports":[]}` {
		t.Errorf("the firewall is wanted as %s", value)
	}
	if code, out, _ := f.apply(t, "--output", "toon"); code != 2 || !strings.Contains(out, p.Effect) {
		t.Errorf("toon: code %d, %q", code, out)
	}
	if _, out, _ := run(t, "proposal", "show", f.shown.ID, "--output", "table"); !strings.Contains(out, "  | ssh: {harden: true, port: 40222}\n") || strings.Contains(out, "content.profile") {
		t.Errorf("show:\n%s", out)
	}
	if _, _, errOut := run(t, "proposal", "approve", f.shown.ID, "--fingerprint", f.shown.Fingerprint, "--confirm"); !strings.Contains(errOut, "host apply --proposal "+f.shown.ID) {
		t.Errorf("proposal approve does not name the way: %q", errOut)
	}
}

// offerResults are the actions of the report with their results.
func offerResults(t *testing.T, out string) string {
	t.Helper()
	var rows []struct{ Action, Result string }
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatal(err)
	}
	var results []string
	for _, r := range rows {
		results = append(results, r.Action+" "+r.Result)
	}
	return strings.Join(results, ",")
}

func TestAnApprovalAssignsAndRunsWhatWasNotLeftOutWithOneDeadlineLast(t *testing.T) {
	f := startOffer(t)
	p, _ := f.preview(t)
	code, out, errOut := f.apply(t, "--expect-effect", p.Effect, "--without", "2", "--confirm", "--output", "json")
	if code != 0 || f.ran() != "demo.updates,firewall.close,ssh.port" {
		t.Fatalf("code %d, ran %q, err %q", code, f.ran(), errOut)
	}
	if got := offerResults(t, out); got != "profile.receive applied,demo.updates applied,ssh.harden left-out,firewall.close applied,ssh.port applied,firewall.enable waits" {
		t.Fatalf("results %s", got)
	}
	if got, _ := os.ReadFile(filepath.Join(f.dir, "role.yaml")); string(got) != offeredText {
		t.Fatalf("assigned %q", got)
	}
	if o, ok, err := profile.ReadOrigin(f.dir, profile.LayerRole); !ok || err != nil || o.Station != "office" {
		t.Fatalf("origin %+v, %v", o, err)
	}
	f.outcome(t, 3, 3) // left out, waiting and only shown
	j, err := changeEnv.openJournal()
	if err != nil {
		t.Fatal(err)
	}
	if entries, _ := j.List(); len(entries) != 4 || !slices.ContainsFunc(entries, hostchange.Entry.RevertOpen) {
		t.Fatalf("journal %+v", entries)
	}
	// The change with the deadline is open now, so nothing of another profile runs beside it.
	f.w.calls, f.reports = nil, nil
	if code, _, errOut := f.apply(t, "--confirm", "--expect-effect", p.Effect); code == 0 || !strings.Contains(errOut, "waits for its confirmation") || len(f.w.calls)+len(f.reports) != 0 {
		t.Fatalf("beside an open deadline: code %d, ran %v, err %q", code, f.w.calls, errOut)
	}
}

func TestARunEndsAtTheFirstFailureOrAnInterruptAndReportsItsNumbers(t *testing.T) {
	for name, set := range map[string]func(f *offerFixture, stop context.CancelFunc){
		"failure":   func(f *offerFixture, _ context.CancelFunc) { f.w.failSet = hostchange.ActionSSHHarden },
		"interrupt": func(f *offerFixture, stop context.CancelFunc) { f.onStep = func(string) { stop() } },
	} {
		t.Run(name, func(t *testing.T) {
			f := startOffer(t)
			ctx, stop := context.WithCancel(t.Context())
			old := handoverInterrupt
			t.Cleanup(func() { stop(); handoverInterrupt = old })
			handoverInterrupt = func(context.Context) (context.Context, context.CancelFunc) { return ctx, func() {} }
			set(f, stop)
			p, _ := f.preview(t)
			code, out, errOut := f.apply(t, "--expect-effect", p.Effect, "--confirm", "--output", "json")
			if code == 0 || !strings.Contains(errOut, "the profile is assigned, but") || !strings.Contains(out, resultNotReached) || strings.Contains(f.ran(), "firewall") {
				t.Fatalf("code %d, ran %q, out %q, err %q", code, f.ran(), out, errOut)
			}
			f.outcome(t, 1, 5)
		})
	}
}

func TestNothingRunsWhenWhatWasShownChanged(t *testing.T) {
	for name, change := range map[string]func(t *testing.T, f *offerFixture){
		"the profile of the layer": func(t *testing.T, f *offerFixture) { f.assign(t, profile.LayerRole, "format: 1\n") },
		"another layer":            func(t *testing.T, f *offerFixture) { f.assign(t, profile.LayerDeviation, "format: 1\n") },
		"the host":                 func(_ *testing.T, f *offerFixture) { f.steps["updates"] = nil },
		"the proposal": func(t *testing.T, f *offerFixture) {
			f.shown = profileProposal(t, "role", "format: 1\nupdates: {automatic: true}\n")
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := startOffer(t)
			p, _ := f.preview(t)
			change(t, f)
			code, out, errOut := f.apply(t, "--expect-effect", p.Effect, "--confirm", "--output", "json")
			var now profileoffer.Preview
			if code == 0 || !strings.Contains(errOut, codeStateChanged) || json.Unmarshal([]byte(out), &now) != nil || now.Effect == p.Effect {
				t.Fatalf("code %d, out %q, err %q", code, out, errOut)
			}
			if len(f.w.calls) != 0 || len(f.reports) != 0 {
				t.Fatalf("ran %v, reported %+v", f.w.calls, f.reports)
			}
		})
	}
	t.Run("between the question and the change", func(t *testing.T) {
		f := startOffer(t)
		p, _ := f.preview(t)
		reads := 0
		read := f.env
		profileEnvOf = func() profile.Env {
			if reads++; reads == 2 {
				f.steps["updates"] = nil
			}
			return read()
		}
		if code, _, errOut := f.apply(t, "--expect-effect", p.Effect, "--confirm"); code == 0 || !strings.Contains(errOut, "It is now:") {
			t.Fatalf("code %d, err %q", code, errOut)
		}
		f.untouched(t, "a changed host")
	})
}

func TestAnOfferedProfileRunsOnlyForAPersonAsRootWithTheEffect(t *testing.T) {
	f := startOffer(t)
	p, _ := f.preview(t)
	expect := []string{"--expect-effect", p.Effect, "--confirm"}
	for name, c := range map[string]struct {
		args []string
		want string
	}{
		"without a confirmation":      {[]string{"--expect-effect", p.Effect}, "confirm"},
		"without the effect":          {[]string{"--fingerprint", f.shown.Fingerprint, "--confirm"}, "pass --expect-effect"},
		"with another fingerprint":    {append([]string{"--fingerprint", "other"}, expect...), "not the one that was shown"},
		"without a change of its own": {append([]string{"--without", "9"}, expect...), "there is no change 9"},
		"by an agent":                 {append([]string{"--agent"}, expect...), ""},
	} {
		if code, _, errOut := f.apply(t, c.args...); code == 0 || !strings.Contains(errOut, c.want) {
			t.Errorf("%s: code %d, err %q", name, code, errOut)
		}
		f.untouched(t, name)
	}
	proposingStation = func(string) error { return hostchange.Refusef("the control station office is not coupled any more") }
	if code, _, errOut := f.apply(t, expect...); code == 0 || !strings.Contains(errOut, "not coupled") {
		t.Errorf("a removed station: code %d, err %q", code, errOut)
	}
	f.untouched(t, "a removed station")
	proposingStation = func(string) error { return nil }
	hostEnv.euid = func() int { return 1000 }
	if code, _, errOut := f.apply(t, expect...); code == 0 || !strings.Contains(errOut, "must run as root") {
		t.Errorf("not root: code %d, err %q", code, errOut)
	}
	f.untouched(t, "not root")
}

func TestAnOfferedProfileIsCheckedAgainAsRoot(t *testing.T) {
	f := startOffer(t)
	forged := f.shown
	forged.Content = json.RawMessage(strings.Replace(string(forged.Content), "40222", "40223", 1))
	for name, shown := range map[string]control.ProposalShowResult{
		"other content under the fingerprint": forged,
		"a control character":                 profileProposal(t, "role", offeredText+"# \x1b[2J\n"),
		"a password":                          profileProposal(t, "base", "format: 1\nadmin: {user: demo, password: hidden-word}\n"),
		"no layer":                            profileProposal(t, "top", offeredText),
	} {
		f.shown = shown
		code, _, errOut := f.apply(t)
		if code == 0 || !strings.Contains(errOut, "does not pass the check") || strings.Contains(errOut, "\x1b") || strings.Contains(errOut, "hidden-word") {
			t.Errorf("%s: code %d, err %q", name, code, errOut)
		}
		f.untouched(t, name)
	}
	f.shown = profileProposal(t, "role", offeredText+"# \x1b[2J\n")
	if _, out, _ := run(t, "proposal", "show", f.shown.ID, "--output", "table"); strings.Contains(out, "\x1b") || !strings.Contains(out, "�[2J") {
		t.Errorf("show %q", out)
	}
}

// TestLeavingOutTheAdministratorLocksNobodyOut runs the real hardening of SSH after the change that would have made an
// administrator complete was left out.
func TestLeavingOutTheAdministratorLocksNobodyOut(t *testing.T) {
	f := startOffer(t)
	key := demoPublicKey(t)
	f.shown = profileProposal(t, "role", "format: 1\nadmin: {user: alice, keys: [\""+key+"\"]}\nssh: {harden: true}\n")
	f.steps = map[string][]profile.Step{"ssh": {{Action: hostchange.ActionSSHHarden}},
		"admin": {{Action: hostchange.ActionUserCreate, Args: []string{"alice", hostchange.OptionAdmin}, Keys: []string{key}, Password: true}}}
	accounts := t.TempDir()
	account := func(name, text string) {
		if err := os.WriteFile(filepath.Join(accounts, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	account("passwd", "demo-user:x:1000:1000:Demo:"+accounts+":/bin/bash\n")
	account("group", "sudo:x:27:\ndemo-user:x:1000:\n")
	account("shadow", "demo-user:*:1::::::\n")
	root := t.TempDir()
	reg := changeEnv.registry()
	real := hostchange.NewRegistry()
	for _, id := range []string{hostchange.ActionProfileReceive} {
		d, _ := reg.Lookup(id)
		if err := real.Register(d); err != nil {
			t.Fatal(err)
		}
	}
	if err := hostchange.RegisterUserActions(real, hostchange.DefaultUserHost()); err != nil {
		t.Fatal(err)
	}
	if err := hostchange.RegisterSSHActions(real, hostchange.SSHHost{Root: root,
		Env: pkgmgr.Env{Run: func(context.Context, string, ...string) ([]byte, error) {
			return []byte("passwordauthentication yes\npermitrootlogin yes\n"), nil
		}},
		Accounts: &hostadmin.Host{PasswdPath: filepath.Join(accounts, "passwd"), GroupPath: filepath.Join(accounts, "group"),
			ShadowPath: filepath.Join(accounts, "shadow"), Privileged: true, Now: time.Now}}); err != nil {
		t.Fatal(err)
	}
	f.useRegistry(real)
	p, errOut := f.preview(t)
	if len(p.Changes) != 2 || !p.Changes[0].Access || !strings.Contains(errOut, "The initial password of alice is asked") || !strings.Contains(errOut, `"demo@example.test"`) {
		t.Fatalf("preview %+v, err %q", p.Changes, errOut)
	}
	code, _, errOut := f.apply(t, "--expect-effect", p.Effect, "--without", "1", "--confirm")
	if code == 0 || !strings.Contains(errOut, "stopped at change 1 of 1 that were to run, ssh.harden") || len(f.w.calls) != 0 {
		t.Fatalf("code %d, ran %v, err %q", code, f.w.calls, errOut)
	}
	if _, err := os.Stat(root + hostchange.SSHDropIn); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("SSH was hardened: %v", err)
	}
	f.outcome(t, 0, 2)
}

func TestAPasswordIsAskedBeforeTheProfileIsAssignedAndShownNowhere(t *testing.T) {
	f := startOffer(t)
	key := demoPublicKey(t)
	f.shown = profileProposal(t, "role", "format: 1\nadmin: {user: alice, keys: [\""+key+"\"]}\n")
	f.steps = map[string][]profile.Step{"admin": {{Action: hostchange.ActionUserCreate, Args: []string{"alice", hostchange.OptionAdmin}, Keys: []string{key}, Password: true}}}
	var secret string
	if err := changeEnv.registry().Register(hostchange.Definition{ID: hostchange.ActionUserCreate, WantsSecret: true, Plan: func(_ []string, in []byte) (hostchange.Plan, error) {
		var a hostchange.CreateInput
		if err := json.Unmarshal(in, &a); err != nil || strings.Contains(a.Password, "short") {
			return hostchange.Plan{}, hostchange.Argf("the password does not fit")
		}
		secret = a.Password
		return hostchange.Plan{Sentence: "Create alice.", NotReversible: "a demo", Commands: []hostchange.Command{{Argv: []string{"demo-set", "step", "user"}, Secret: in}},
			Capture: func(context.Context) (json.RawMessage, error) { return json.RawMessage(`{}`), nil }}, nil
	}}); err != nil {
		t.Fatal(err)
	}
	p, _ := f.preview(t)
	in := func(text string) func() io.Reader { r := strings.NewReader(text); return func() io.Reader { return r } }
	stdinStream = in("short\n")
	if code, _, errOut := f.apply(t, "--expect-effect", p.Effect, "--confirm"); code == 0 || !strings.Contains(errOut, "nothing was applied") {
		t.Fatalf("a refused password: code %d, err %q", code, errOut)
	}
	f.untouched(t, "a refused password")
	stdinStream = in("demo-password\n")
	code, out, errOut := f.apply(t, "--expect-effect", p.Effect, "--confirm")
	if code != 0 || secret != "demo-password" || strings.Contains(out+errOut, "demo-password") {
		t.Fatalf("code %d, out %q, err %q", code, out, errOut)
	}
	files, _ := filepath.Glob(filepath.Join(f.changeFixture.dir, "*"))
	for _, path := range files {
		if data, _ := os.ReadFile(path); strings.Contains(string(data), "demo-password") {
			t.Errorf("%s holds the password", path)
		}
	}
	f.outcome(t, 1, 0)
}
