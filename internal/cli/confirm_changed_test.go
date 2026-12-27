package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/release/releasetest"

	"github.com/castrowithcee/qatlas-host/internal/clitext/asktest"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

// changedCase is a command line whose shown state change changes while the question is open. second is what the second
// question or the refusal says; asked is the number of questions when the person says yes once.
type changedCase struct {
	confirmCall
	change func()
	second string
	asked  int
}

// changedCases has one case for each way with a state of its own that is not an action of the host.
var changedCases = map[string]func(*testing.T) changedCase{
	"deploy-service setup": func(t *testing.T) changedCase {
		root, ran := useHostRoot(t, 0)
		return changedCase{setupCall(ran, "deploy-service", "setup"), func() {
			if err := os.Mkdir(filepath.Join(root, "etc/qhost-deploy"), 0o755); err != nil {
				t.Fatal(err)
			}
		}, "It is now:", 2}
	},
	"hook-service setup": func(t *testing.T) changedCase {
		root, ran := useHookHostRoot(t, 0)
		return changedCase{setupCall(ran, "hook-service", "setup"), func() {
			writeTestFile(t, filepath.Join(root, "etc/group"), "root:x:0:\ndocker:x:998:alice\nqhost:x:997:\nqhost-hook:x:995:\n")
		}, "It is now:", 2}
	},
	"uninstall": func(t *testing.T) changedCase {
		root, ran := useUninstallRoot(t, 0)
		return changedCase{setupCall(ran, "uninstall"), func() { writeTestFile(t, filepath.Join(root, "etc/tmpfiles.d/qhost-events.conf"), "invented") }, "qhost-events.conf", 2}
	},
	"update, another unit": func(t *testing.T) changedCase {
		signer := releasetest.NewSigner(t)
		h := useFakeHost(t, newFakeReleases(t, signer, false, "v0.1.0", "v0.2.0"), signer, "v0.1.0")
		return changedCase{setupCall(&h.calls, "update"), func() { writeTestFile(t, h.deployUnit, "unit") }, "restart: qhost, qhost-deploy", 2}
	},
	"update, another program": func(t *testing.T) changedCase {
		signer := releasetest.NewSigner(t)
		h := useFakeHost(t, newFakeReleases(t, signer, false, "v0.1.0", "v0.2.0"), signer, "v0.1.0")
		return changedCase{setupCall(&h.calls, "update"), func() {
			if err := os.Remove(h.exe); err != nil {
				t.Fatal(err)
			}
			writeTestFile(t, h.exe, "newer program")
		}, "changed while you were asked", 1}
	},
	"grant add": func(t *testing.T) changedCase {
		engineHost(t, useFolderHost(t))
		var did []string
		res := control.GrantAddResult{Grant: control.Grant{ID: "g1", User: "demo-admin", Action: control.GrantActionUpdateRun, Stack: "shop"}, Settings: true, Backup: true}
		startFakeService(t, withStatus(confirmedOnly(control.GrantAddCommand, &did, func(bool) any { return res }), nil, "shop"))
		return changedCase{confirmCall{args: []string{"grant", "add", "demo-admin", control.GrantActionUpdateRun, "shop"}, did: func() string { return strings.Join(did, " ") }},
			func() { res.Backup = false }, "It is now:", 2}
	},
	"grant remove": func(t *testing.T) changedCase {
		grant := control.Grant{ID: "g1", User: "demo-admin", Action: control.GrantActionUpdateRun, Stack: "shop"}
		list := []control.GrantInfo{{Grant: grant}}
		fake := startFakeService(t, fakeHandlers{control.GrantListCommand: func(json.RawMessage) any { return control.GrantListResult{Grants: list} },
			control.GrantRemoveCommand: func(json.RawMessage) any { return control.GrantRemoveResult{Grant: grant} }})
		return changedCase{served(fake, control.GrantRemoveCommand, "grant", "remove", "g1"), func() { list = nil }, "no grant has this ID", 1}
	},
	"profile apply, other steps": func(t *testing.T) changedCase {
		_, steps := useDrift(t, 0)
		*steps = []profile.Step{{Action: hostchange.ActionPackagesRefresh}}
		return changedCase{confirmCall{args: []string{"profile", "apply"}}, func() { *steps = []profile.Step{{Action: hostchange.ActionPackagesUpgrade}} }, hostchange.ActionPackagesUpgrade, 2}
	},
	"profile source set, another host key": func(t *testing.T) changedCase {
		probe := control.RepoProbeResult{Host: "git.example.test", Port: "22", KeyType: "ssh-ed25519", Fingerprint: "SHA256:demo-new"}
		fake := startFakeHostService(t, fakeHandlers{control.ProfileSourceProbeCommand: func(json.RawMessage) any { return probe },
			control.ProfileSourceSetCommand: func(json.RawMessage) any { return control.ProfileSourceResult{Set: true} }})
		return changedCase{served(fake, control.ProfileSourceSetCommand, "profile", "source", "set", "ssh://git.example.test/demo.git"),
			func() { probe.Fingerprint = "SHA256:demo-other" }, "Trust the host key SHA256:demo-other", 2}
	},
	"proposal run": func(t *testing.T) changedCase {
		sh, fp := &fakeShell{}, "fp-one"
		startCommandRunEnv(t, 0, &commandRunEnv{enabled: true, commands: []string{"touch /srv/example/a"}, fingerprint: func(int) string { return fp }}, sh)
		return changedCase{confirmCall{args: []string{"proposal", "run", demoHostProposalID}, did: sh.commands}, func() { fp = "fp-two" }, "not the one that was shown; nothing ran", 1}
	},
	"proposal approve": func(t *testing.T) changedCase {
		useFolderHost(t)
		fp := "fp-one"
		env := &settingsEnv{content: settingsContent(), fingerprint: func(int) string { return fp }}
		startSettingsEnv(t, env)
		useReviewedRun(t, "")
		return changedCase{confirmCall{args: []string{"proposal", "approve", approveID, "--fingerprint", "fp-one"}, did: func() string {
			if strings.Contains(env.history(), "approve") {
				return "approve"
			}
			return ""
		}}, func() { fp = "fp-two" }, "nothing was applied", 1}
	},
	"proposal approve of a folder": func(t *testing.T) changedCase {
		useFolderHost(t)
		fp := "fp-one"
		env := &approveEnv{dir: t.TempDir(), fingerprint: func(int) string { return fp }}
		startApproveEnv(t, env)
		useReviewedRun(t, "")
		return changedCase{confirmCall{args: []string{"proposal", "approve", approveID, "--fingerprint", "fp-one"}, did: func() string {
			if strings.Contains(env.history(), "approve") {
				return "approve"
			}
			return ""
		}}, func() { fp = "fp-two" }, "nothing was applied", 1}
	},
	"stack promote": func(t *testing.T) changedCase {
		steps := []control.PromoteStepInfo{{Variable: "APP_VERSION", From: "1.2.0", To: "1.3.0"}}
		system, _, _ := promoteHosts(t, steps, control.PromoteRunResult{Run: "r1", Result: "succeeded"})
		return changedCase{served(system, control.PromoteRunCommand, "stack", "promote", "stage", "prod"), func() { steps[0].To = "1.4.0" }, "1.4.0", 2}
	},
	"stack handover resolve": func(t *testing.T) changedCase {
		h := control.HandoverInfo{ID: "m-1", Stack: "shop", Peer: "old-host", Side: control.HandoverTarget, State: control.HandoverNeedsAdmin}
		engineHost(t, useFolderHost(t))
		fake := startFakeService(t, fakeHandlers{
			control.HandoverListCommand: func(json.RawMessage) any { return control.HandoverListResult{Handovers: []control.HandoverInfo{h}} },
			control.StacksListCommand:   func(json.RawMessage) any { return control.StacksResult{Stacks: []control.StackInfo{{Name: "shop"}}} },
			control.HandoverDoneCommand: func(json.RawMessage) any { return h },
		})
		return changedCase{served(fake, control.HandoverDoneCommand, "stack", "handover", "resolve", "m-1", "--outcome", handoverRuns),
			func() { h.State = control.HandoverImported }, "changed while you were asked; nothing was changed", 1}
	},
}

// TestAYesCountsOnlyForWhatWasShown changes what each command showed before it runs: it asks again or ends, and does
// nothing by the first yes.
func TestAYesCountsOnlyForWhatWasShown(t *testing.T) {
	for name, prepare := range changedCases {
		t.Run(name, func(t *testing.T) {
			newChangeFixture(t, 0)
			useHostWindow(t)
			c := prepare(t)
			ran := &ranActions{}
			changeEnv.exec = ran
			demo := demoActions(t)
			changeEnv.registry = func() *hostchange.Registry { return demo }
			asked := useAnswers(t, map[int]func(){0: c.change}, true)
			code, _, stderr := run(t, c.args...)
			did := strings.Join(*ran, " ")
			if c.did != nil {
				did += c.did()
			}
			if code == 0 || len(*asked) != c.asked || did != "" || !strings.Contains(stderr+strings.Join(*asked, "\n"), c.second) {
				t.Fatalf("code %d, stderr %q, asked %q, did %q", code, stderr, *asked, did)
			}
		})
	}
}

// The interface has the terminal and asks for itself.
func TestProposalApproveOnlyShowsWithPlan(t *testing.T) {
	useFolderHost(t)
	env := &settingsEnv{content: settingsContent()}
	startSettingsEnv(t, env)
	useReviewedRun(t, "")
	args := []string{"proposal", "approve", approveID, "--fingerprint", "fp-one"}
	code, stdout, stderr := run(t, args...)
	asked := useAnswers(t, nil, true)
	planCode, planOut, planErr := run(t, append(args, "--plan")...)
	if code != 2 || planCode != code || planOut != stdout || planErr != stderr || len(*asked) != 0 || strings.Contains(env.history(), "approve") {
		t.Errorf("code %d and %d, %q and %q, asked %q", code, planCode, stderr, planErr, *asked)
	}
	useTerminalStdin(t, "y\n")
	if code, _, stderr := run(t, "proposal", "approve", approveID, "--plan"); code != 2 || !strings.Contains(stderr, "--plan belongs to --fingerprint") {
		t.Errorf("without a fingerprint: code %d, stderr %q", code, stderr)
	}
}

func TestTheRemovalOfAHandoverIsAskedOnceAtATerminal(t *testing.T) {
	e := newRemovalEnv(t)
	bound := []string{"--fingerprint", e.proposal().Fingerprint, "--confirm-stack", "shop"}
	asked := useAnswers(t, nil)
	if code, _, stderr := e.approve("", bound...); code != 2 || len(*asked) != 1 || !strings.Contains((*asked)[0], "remove the stack shop") || len(e.r.order) != 0 {
		t.Fatalf("no: code %d, stderr %q, asked %q", code, stderr, *asked)
	}
	// Without the name the person types it, and that is the answer.
	e.r.plans = []control.StackRemovePlan{shopPlan()}
	if code, _, stderr := e.approve("other\n", bound[:2]...); code != 2 || len(*asked) != 1 || !strings.Contains(stderr, "the name was not repeated") || len(e.r.order) != 0 {
		t.Fatalf("another name: code %d, stderr %q, asked %q", code, stderr, *asked)
	}
	e.r.plans = []control.StackRemovePlan{shopPlan(), shopPlan(), restPlan()}
	asked = useAnswers(t, nil, true)
	if code, out, stderr := e.approve("", bound...); code != 0 || len(*asked) != 1 || decode(t, out)["state"] != control.HandoverRemoved || !slices.Contains(e.r.order, "service") {
		t.Fatalf("yes: code %d, stdout %q, stderr %q, asked %q", code, out, stderr, *asked)
	}
}

func TestProfileSourceSetNeverTakesAChangedHostKeyByAYes(t *testing.T) {
	newChangeFixture(t, 0)
	probe := control.RepoProbeResult{Host: "git.example.test", Port: "22", Fingerprint: "SHA256:demo-new", Changed: true, PinnedFingerprint: "SHA256:demo-old"}
	fake := startFakeHostService(t, fakeHandlers{control.ProfileSourceProbeCommand: func(json.RawMessage) any { return probe },
		control.ProfileSourceSetCommand: func(json.RawMessage) any { return control.ProfileSourceResult{Set: true} }})
	args := []string{"profile", "source", "set", "ssh://git.example.test/demo.git"}
	asked := asktest.Answers(t, nil, true)
	if code, _, stderr := run(t, args...); code == 0 || len(*asked) != 0 || !strings.Contains(stderr, "This is NOT the host key you confirmed before") {
		t.Fatalf("changed: code %d, stderr %q, asked %q", code, stderr, *asked)
	}
	if code, _, stderr := run(t, append(args, "--fingerprint", "SHA256:demo-other")...); code == 0 || len(*asked) != 0 || !strings.Contains(stderr, "not the expected") {
		t.Fatalf("another one: code %d, stderr %q, asked %q", code, stderr, *asked)
	}
	if code, _, stderr := run(t, append(args, "--fingerprint", "SHA256:demo-new")...); code != 0 || len(*asked) != 1 || fake.count(control.ProfileSourceSetCommand) != 1 {
		t.Fatalf("named: code %d, stderr %q, asked %q", code, stderr, *asked)
	}
}
