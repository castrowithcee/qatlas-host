package cli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/ptytest"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// registerFollow adds the action id, which copies what alpha holds to beta, so its commands follow the state of the host.
func registerFollow(t *testing.T, f *changeFixture, id string) {
	t.Helper()
	found := ""
	plan := func(args []string, _ []byte) (hostchange.Plan, error) {
		return hostchange.Plan{Sentence: "Copy alpha " + strings.Join(args, " ") + ".", NotReversible: "demo", Commands: []hostchange.Command{{Argv: []string{"demo-set", "beta", "<alpha>"}}},
			Capture: func(context.Context) (json.RawMessage, error) { found = f.w.values["alpha"]; return nil, nil },
			Resolve: func(context.Context) ([]hostchange.Command, error) {
				return []hostchange.Command{{Argv: []string{"demo-set", "beta", found}}}, nil
			}}, nil
	}
	if err := changeEnv.registry().Register(hostchange.Definition{ID: id, Plan: plan}); err != nil {
		t.Fatal(err)
	}
}

func (f *changeFixture) untouched(t *testing.T) {
	t.Helper()
	if len(f.w.calls) != 0 || journalFiles(t, f.dir) != 0 || len(f.audited) != 0 {
		t.Errorf("ran %v, %d entries, audited %v", f.w.calls, journalFiles(t, f.dir), f.audited)
	}
}

func TestHostApplyAsksOnceForThePlanAsItRuns(t *testing.T) {
	f := newChangeFixture(t, 0)
	registerFollow(t, f, "demo.follow")
	asked := useAnswers(t, nil)
	if code, out, errOut := run(t, "host", "apply", "demo.follow"); code != 2 || out != "" || !strings.Contains(errOut, "demo-set beta old") || len(*asked) != 1 {
		t.Fatalf("no: code %d, stdout %q, stderr %q, asked %q", code, out, errOut, *asked)
	}
	f.untouched(t)
	asked = useAnswers(t, nil, true)
	code, out, errOut := run(t, "host", "apply", "demo.follow", "--output", "json")
	if code != 0 || decode(t, out)["result"] != "applied" || strings.Join(f.w.calls, ",") != "demo-set beta old" || len(*asked) != 1 || (*asked)[0] != "Run demo.follow on this host as shown?" {
		t.Fatalf("yes: code %d, stdout %q, stderr %q, ran %v, asked %q", code, out, errOut, f.w.calls, *asked)
	}
}

func TestHostApplyAsksAgainWhenTheHostChangedMeanwhile(t *testing.T) {
	f := newChangeFixture(t, 0)
	registerFollow(t, f, "demo.follow")
	change := map[int]func(){0: func() { f.w.values["alpha"] = "newer" }}
	asked := useAnswers(t, change, true, false)
	code, _, errOut := run(t, "host", "apply", "demo.follow")
	if code != 2 || len(*asked) != 2 || !strings.Contains(errOut, "It is now:") || !strings.Contains(errOut, "demo-set beta newer") {
		t.Fatalf("no: code %d, asked %q, stderr %q", code, *asked, errOut)
	}
	f.untouched(t)
	f.w.values["alpha"] = "old"
	asked = useAnswers(t, change, true, true)
	if code, _, errOut = run(t, "host", "apply", "demo.follow"); code != 0 || len(*asked) != 2 || strings.Join(f.w.calls, ",") != "demo-set beta newer" {
		t.Fatalf("yes: code %d, asked %q, ran %v, stderr %q", code, *asked, f.w.calls, errOut)
	}
}

func TestHostApplyIsRefusedBeforeTheQuestion(t *testing.T) {
	f := newChangeFixture(t, 0)
	asked := useAnswers(t, nil, true)
	if code, out, errOut := run(t, "host", "apply", "demo.guard", "--output", "json"); code != 1 || decode(t, out)["result"] != "refused" || len(*asked) != 0 {
		t.Fatalf("code %d, stdout %q, stderr %q, asked %q", code, out, errOut, *asked)
	}
	f.untouched(t)
}

// An agent, a caller that only wants the plan and a process without a terminal get the very same answer.
func TestHostApplyAsksNobodyWhoCannotAnswer(t *testing.T) {
	f := newChangeFixture(t, 0)
	registerFollow(t, f, "demo.follow")
	wantCode, wantOut, wantErr := run(t, "host", "apply", "demo.follow")
	if wantCode != 2 || !strings.Contains(wantErr, "demo-set beta '<alpha>'") || !strings.Contains(wantErr, "this request needs --confirm") {
		t.Fatalf("code %d, stderr %q", wantCode, wantErr)
	}
	asked := useAnswers(t, nil, true)
	if code, out, errOut := run(t, "host", "apply", "demo.follow", "--plan"); code != wantCode || out != wantOut || errOut != wantErr {
		t.Errorf("--plan: code %d, stdout %q, stderr %q", code, out, errOut)
	}
	code, _, errOut := run(t, "host", "apply", "demo.follow", "--agent")
	plan, _, _ := strings.Cut(wantErr, "qhost: ")
	if code != wantCode || !strings.HasPrefix(errOut, plan) || !strings.Contains(errOut, "confirmation-required") {
		t.Errorf("--agent: code %d, stderr %q", code, errOut)
	}
	if code, _, _ := run(t, "host", "apply", "demo.follow", "--plan", "--confirm"); code == 0 {
		t.Error("--plan and --confirm go together")
	}
	f.untouched(t)
	if code, _, errOut := run(t, "host", "apply", "demo.follow", "--confirm"); code != 0 || strings.Contains(errOut, "These commands run") {
		t.Errorf("--confirm: code %d, stderr %q", code, errOut)
	}
	if len(*asked) != 0 {
		t.Errorf("asked %q", *asked)
	}
}

func TestHostApplyReadsTheSecretOnlyAfterTheYes(t *testing.T) {
	secret := inventedSecret(t)
	f := newChangeFixture(t, 0)
	useStdin(t, failingReader{t})
	useAnswers(t, nil)
	if code, _, _ := run(t, "host", "apply", "demo.login"); code != 2 {
		t.Fatalf("no: code %d", code)
	}
	f.untouched(t)
	asked := useAnswers(t, map[int]func(){0: func() { useStdin(t, strings.NewReader(secret+"\n")) }}, true)
	code, out, errOut := run(t, "host", "apply", "demo.login")
	if code != 0 || f.w.stdin != secret || len(*asked) != 1 || strings.Contains(out+errOut, secret) {
		t.Fatalf("yes: code %d, stdin %q, asked %q, stdout %q, stderr %q", code, f.w.stdin, *asked, out, errOut)
	}
}

func TestHostUndoAsksForThePlanAsItRuns(t *testing.T) {
	f := newChangeFixture(t, 0)
	id := appliedChange(t)
	calls := len(f.w.calls)
	asked := useAnswers(t, nil)
	if code, _, errOut := run(t, "host", "undo", id); code != 2 || !strings.Contains(errOut, "demo-set alpha old") || len(f.w.calls) != calls || len(*asked) != 1 {
		t.Fatalf("no: code %d, stderr %q, ran %v", code, errOut, f.w.calls)
	}
	// Somebody else took the change back while the question stood.
	asked = useAnswers(t, map[int]func(){0: func() {
		if code, _, errOut := run(t, "host", "undo", id, "--confirm"); code != 0 {
			t.Fatal(errOut)
		}
	}}, true)
	if code, _, errOut := run(t, "host", "undo", id); code == 0 || !strings.Contains(errOut, "cannot be undone") || len(f.w.calls) != calls+1 || len(*asked) != 1 {
		t.Fatalf("undone meanwhile: code %d, stderr %q, ran %v", code, errOut, f.w.calls)
	}
	id = appliedChange(t)
	calls = len(f.w.calls)
	useAnswers(t, nil, true)
	if code, _, errOut := run(t, "host", "undo", id); code != 0 || strings.Join(f.w.calls[calls:], ",") != "demo-set alpha old" {
		t.Fatalf("yes: code %d, stderr %q, ran %v", code, errOut, f.w.calls[calls:])
	}
}

// The second change of a command depends on the first one, so its plan is asked again where it is another one by then.
func TestAChangeThatPreparesAnotherIsAskedWithIt(t *testing.T) {
	useVPNFixture(t, false, "")
	f := newChangeFixture(t, 0)
	reg := hostchange.NewRegistry()
	changeEnv.registry = func() *hostchange.Registry { return reg }
	if err := reg.Register(hostchange.Definition{ID: hostchange.ActionRecipeInstall, Plan: func([]string, []byte) (hostchange.Plan, error) {
		return hostchange.Plan{Sentence: "Install.", NotReversible: "demo", Commands: []hostchange.Command{{Argv: []string{"demo-set", "alpha", "installed"}}}}, nil
	}}); err != nil {
		t.Fatal(err)
	}
	registerFollow(t, f, hostchange.ActionVPNHubSetup)
	asked := useAnswers(t, nil, true, false)
	code, _, errOut := run(t, "vpn", "hub", "setup", "vpn.example.org")
	if code != 2 || len(*asked) != 2 || strings.Join(f.w.calls, ",") != "demo-set alpha installed" || !strings.Contains(errOut, "demo-set beta installed") {
		t.Fatalf("code %d, asked %q, ran %v, stderr %q", code, *asked, f.w.calls, errOut)
	}
	if (*asked)[0] != "Make this host the hub vpn.example.org of your own VPN?" {
		t.Errorf("asked %q", *asked)
	}
}

func TestACollectionAsksOnceAndAgainForAStepThatIsAnotherOne(t *testing.T) {
	f := useCollectionActions(t, nil, recipe.NewState(), "")
	asked := useAnswers(t, nil, true)
	code, _, errOut := run(t, "software", "install", "web-host", "proxy=caddy")
	if code != 0 || len(*asked) != 1 || len(f.w.calls) != 3 {
		t.Fatalf("yes: code %d, asked %q, ran %v, stderr %q", code, *asked, f.w.calls, errOut)
	}
	f = useCollectionActions(t, nil, recipe.NewState(), "")
	def, _ := changeEnv.registry().Lookup(hostchange.ActionRecipeInstall)
	reg := hostchange.NewRegistry()
	plan := def.Plan
	def.Plan = func(args []string, secret []byte) (hostchange.Plan, error) {
		p, err := plan(args, secret)
		if args[0] == "caddy" && len(f.w.calls) > 0 {
			p.Sentence = "Install caddy beside docker."
		}
		return p, err
	}
	if err := reg.Register(def); err != nil {
		t.Fatal(err)
	}
	changeEnv.registry = func() *hostchange.Registry { return reg }
	asked = useAnswers(t, nil, true, false)
	code, out, errOut := run(t, "software", "install", "web-host", "proxy=caddy", "--output", "json")
	if code == 0 || len(*asked) != 2 || len(f.w.calls) != 1 || !strings.Contains(errOut, "Install caddy beside docker.") || !strings.Contains(out, "confirmation was declined") {
		t.Fatalf("no: code %d, asked %q, ran %v, stdout %q, stderr %q", code, *asked, f.w.calls, out, errOut)
	}
}

func TestSoftwareSecretsAreStoredOnlyAfterTheYes(t *testing.T) {
	useRecipeActions(t)
	sent := 0
	startFakeHostService(t, fakeHandlers{control.SoftwareSecretsSetCommand: func(json.RawMessage) any { sent++; return struct{}{} }})
	line := []string{"software", "install", "test-tool", "--secrets-stdin"}
	useAnswers(t, map[int]func(){0: func() {
		if sent != 0 {
			t.Error("stored before the answer")
		}
	}})
	if code, _, errOut := runWithStdin(t, `{"token":"plain-x"}`, line...); code != 2 || sent != 0 {
		t.Fatalf("no: code %d, sent %d, stderr %q", code, sent, errOut)
	}
	useAnswers(t, nil, true)
	if _, _, errOut := runWithStdin(t, `{"token":"plain-x"}`, line...); sent != 1 {
		t.Fatalf("yes: sent %d, stderr %q", sent, errOut)
	}
}

func TestARestoreStepReadsTheEntriesAgainWhenTheServerChanged(t *testing.T) {
	open, changed := false, false
	f := useRestoreFirewall(t, &open)
	check := restoreFirewall
	restoreFirewall = func(ctx context.Context, old hostchange.OldFirewall, ports []int, openings []hostchange.OldOpening) ([]hostchange.RestoreCheck, error) {
		found, err := check(ctx, old, ports, openings)
		for i := range found {
			found[i].Present = changed && found[i].ID == "8080/tcp"
		}
		return found, err
	}
	def, _ := changeEnv.registry().Lookup(hostchange.ActionBackupRestoreFirewall)
	plan := def.Plan
	def.Plan = func(args []string, secret []byte) (hostchange.Plan, error) {
		p, err := plan(args, secret)
		if changed {
			p.Sentence = "Open the demo ports beside 8080."
		}
		return p, err
	}
	reg := hostchange.NewRegistry()
	if err := reg.Register(def); err != nil {
		t.Fatal(err)
	}
	changeEnv.registry = func() *hostchange.Registry { return reg }
	asked := useAnswers(t, map[int]func(){0: func() { changed = true }}, true, true)
	code, stdout, stderr := run(t, "backup", "restore-firewall", "disk", "0123abcd", "--output", "json")
	if code != 0 || len(*asked) != 2 || !slices.Contains(f.w.calls, "demo-set 443/tcp alpha") || slices.Contains(f.w.calls, "demo-set 443/tcp,8080/tcp alpha") || !json.Valid([]byte(stdout)) {
		t.Fatalf("code %d, asked %q, ran %v, stdout %q, stderr %q", code, *asked, f.w.calls, stdout, stderr)
	}
}

func TestHostApplyProposalAsksOnceAndTakesTheApprovalAfterTheYes(t *testing.T) {
	env := &hostProposalEnv{content: control.ProposalHostChange{Action: "demo.set", Args: []string{"alpha", "new"}}}
	f, _ := startHostProposalEnv(t, env)
	useStdin(t, failingReader{t})
	line := []string{"host", "apply", "--proposal", demoHostProposalID}
	asked := useAnswers(t, nil)
	if code, _, errOut := run(t, line...); code != 2 || env.history() != "show" || len(*asked) != 1 || !strings.Contains(errOut, "demo-set alpha new") {
		t.Fatalf("no: code %d, order %q, asked %q, stderr %q", code, env.history(), *asked, errOut)
	}
	f.untouched(t)
	if code, _, _ := run(t, append(line, "--agent")...); code == 0 || len(*asked) != 1 {
		t.Fatalf("an agent applied a proposal: code %d, asked %q", code, *asked)
	}
	asked = useAnswers(t, nil, true)
	code, out, errOut := run(t, append(line, "--output", "json")...)
	if code != 0 || decode(t, out)["proposal_id"] != demoHostProposalID || env.history() != "show,show,show,approve,result" || len(*asked) != 1 {
		t.Fatalf("yes: code %d, order %q, asked %q, stderr %q", code, env.history(), *asked, errOut)
	}
}

func TestHostApplyProposalStaysOpenWhenThePlanIsAnotherOne(t *testing.T) {
	env := &hostProposalEnv{content: control.ProposalHostChange{Action: "demo.set", Args: []string{"alpha", "new"}}}
	f, _ := startHostProposalEnv(t, env)
	def, _ := changeEnv.registry().Lookup("demo.set")
	plan, word := def.Plan, "Set"
	def.Plan = func(args []string, secret []byte) (hostchange.Plan, error) {
		p, err := plan(args, secret)
		p.Sentence = word + " it."
		return p, err
	}
	reg := hostchange.NewRegistry()
	if err := reg.Register(def); err != nil {
		t.Fatal(err)
	}
	changeEnv.registry = func() *hostchange.Registry { return reg }
	asked := useAnswers(t, map[int]func(){0: func() { word = "Replace" }}, true, false)
	code, _, errOut := run(t, "host", "apply", "--proposal", demoHostProposalID)
	if code != 2 || len(*asked) != 2 || !strings.Contains(errOut, "Replace it.") || strings.Contains(env.history(), "approve") {
		t.Fatalf("code %d, asked %q, order %q, stderr %q", code, *asked, env.history(), errOut)
	}
	f.untouched(t)
}

func TestAProfileProposalAsksOnceForAllItsChanges(t *testing.T) {
	f := startOffer(t)
	asked := useAnswers(t, nil)
	if code, _, _ := f.apply(t); code != 2 || len(*asked) != 1 {
		t.Fatalf("no: code %d, asked %q", code, *asked)
	}
	f.untouched(t, "no")
	if code, out, _ := f.apply(t, "--plan", "--output", "json"); code != 2 || !strings.Contains(out, `"effect"`) || len(*asked) != 1 {
		t.Fatalf("--plan: code %d, asked %q, stdout %q", code, *asked, out)
	}
	asked = useAnswers(t, nil, true)
	code, _, errOut := f.apply(t)
	if code != 0 || len(*asked) != 1 || (*asked)[0] != "Assign this profile and run the changes?" || f.ran() == "" {
		t.Fatalf("yes: code %d, asked %q, ran %s, stderr %q", code, *asked, f.ran(), errOut)
	}
}

func TestAProfileProposalAsksAgainForAChangeThatIsAnotherOne(t *testing.T) {
	f := startOffer(t)
	def, _ := changeEnv.registry().Lookup("demo.updates")
	word := "Run"
	reg := hostchange.NewRegistry()
	for _, id := range changeEnv.registry().IDs() {
		d, _ := changeEnv.registry().Lookup(id)
		if id == def.ID {
			d.Plan = func(args []string, secret []byte) (hostchange.Plan, error) {
				p, err := def.Plan(args, secret)
				p.Capture = func(context.Context) (json.RawMessage, error) { return json.RawMessage(`{}`), nil }
				p.Resolve = func(context.Context) ([]hostchange.Command, error) {
					return []hostchange.Command{{Argv: []string{"demo-set", "step", word}}}, nil
				}
				return p, err
			}
		}
		if err := reg.Register(d); err != nil {
			t.Fatal(err)
		}
	}
	f.useRegistry(reg)
	asked := useAnswers(t, map[int]func(){0: func() { word = "Replace" }}, true, false)
	code, out, errOut := f.apply(t)
	if code == 0 || len(*asked) != 2 || !strings.Contains(errOut, "demo-set step Replace") || strings.Contains(f.ran(), "Replace") || !strings.Contains(out, "declined") {
		t.Fatalf("code %d, asked %q, ran %s, stdout %q, stderr %q", code, *asked, f.ran(), out, errOut)
	}
}

// cliChange makes the child of the terminal tests run in the change fixture.
const cliChange = "QHOST_CLI_PTY_CHANGE"

// The question goes to the terminal itself, so standard input stays free for the secret. What was typed or pasted before
// the question is no answer to it.
func TestTheQuestionComesFromTheTerminal(t *testing.T) {
	for typed, want := range map[string]int{"|y\n": 0, "|n\n": cli.ExitUsage, "y\n|n\n": cli.ExitUsage} {
		before, answer, _ := strings.Cut(typed, "|")
		path, args, env := childCommand(t, "host", "apply", "demo.set", "alpha", "new")
		term, err := ptytest.Start(ptytest.Command{Path: path, Args: args, Env: append(env, cliChange+"=1"), Size: ptytest.Size{Columns: 100, Rows: 24}})
		if errors.Is(err, errors.ErrUnsupported) {
			t.Skip(err)
		}
		if err != nil {
			t.Fatal(err)
		}
		defer term.Close()
		if _, err := term.Write([]byte(before)); err != nil {
			t.Fatal(err)
		}
		if err := term.WaitForText(10*time.Second, "Run demo.set alpha new on this host as shown? [y/N]"); err != nil {
			t.Fatalf("%v\n%q", err, term.Output())
		}
		if _, err := term.Write([]byte(answer)); err != nil {
			t.Fatal(err)
		}
		if code, err := term.Wait(10 * time.Second); err != nil || code != want || strings.Contains(string(term.Output()), "applied") != (want == 0) {
			t.Fatalf("%q: exit code %d, %v\n%q", typed, code, err, term.Output())
		}
	}
}

// useChildChange gives the child its fixture and the real terminal.
func useChildChange(t *testing.T) {
	if os.Getenv(cliChange) == "1" {
		clitext.Terminal = realTerminal
		newChangeFixture(t, 0)
	}
}
