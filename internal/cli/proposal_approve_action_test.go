package cli

import (
	"encoding/json"
	"maps"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// actionApproveEnv serves one open stack-action proposal and records the calls in order.
type actionApproveEnv struct {
	mu          sync.Mutex
	order       []string
	showN       int
	fingerprint func(n int) string
	content     control.ProposalStackAction
	hasStack    bool
	result      control.ProposalResultArgs
	runErr      *control.Error
	// updates is what the stored check offers, updateArgs what the update was asked for.
	updates    []control.UpdateInfo
	updateArgs control.UpdateRunArgs
}

func (e *actionApproveEnv) note(s string) {
	e.mu.Lock()
	e.order = append(e.order, s)
	e.mu.Unlock()
}

func (e *actionApproveEnv) history() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return strings.Join(e.order, ",")
}

func startActionApproveEnv(t *testing.T, env *actionApproveEnv) {
	t.Helper()
	if env.fingerprint == nil {
		env.fingerprint = func(int) string { return "fp-one" }
	}
	run := func(name string, result any) func(json.RawMessage) any {
		return func(raw json.RawMessage) any {
			var a control.StackActionArgs
			_ = json.Unmarshal(raw, &a)
			env.note(name + ":" + a.Stack)
			if env.runErr != nil {
				return env.runErr
			}
			return result
		}
	}
	handlers := fakeHandlers{
		control.ProposalShowCommand: func(json.RawMessage) any {
			env.mu.Lock()
			env.showN++
			n := env.showN
			env.mu.Unlock()
			env.note("show")
			info := proposalInfo(approveID, control.ProposalOpen)
			info.Kind = control.ProposalKindStackAction
			info.Fingerprint = env.fingerprint(n)
			content, _ := json.Marshal(env.content)
			return control.ProposalShowResult{ProposalInfo: info, Content: content}
		},
		control.StatusCommand: func(json.RawMessage) any {
			env.note("status")
			res := control.StatusResult{Engine: control.EngineStatus{Stacks: []control.StackStatus{}}}
			if env.hasStack {
				res.Engine.Stacks = append(res.Engine.Stacks, control.StackStatus{Name: env.content.Stack})
			}
			return res
		},
		control.ProposalApproveCommand: func(json.RawMessage) any {
			env.note("approve")
			return proposalInfo(approveID, control.ProposalApproving)
		},
		control.ProposalResultCommand: func(raw json.RawMessage) any {
			env.note("result")
			_ = json.Unmarshal(raw, &env.result)
			return proposalInfo(approveID, control.ProposalApplied)
		},
		control.StackStartCommand:   run(control.StackStartCommand, control.StackActionResult{Stack: "web", Action: "start"}),
		control.StackStopCommand:    run(control.StackStopCommand, control.StackActionResult{Stack: "web", Action: "stop", Stopped: true}),
		control.StackRestartCommand: run(control.StackRestartCommand, control.StackActionResult{Stack: "web", Action: "restart"}),
		control.DeployCommand:       run(control.DeployCommand, control.DeployResult{ID: "20300110T120000Z-0000000a", Stack: "web"}),
		control.CancelCommand:       run(control.CancelCommand, control.CancelResult{Stack: "web", Run: "20300110T120000Z-0000000a"}),
	}
	maps.Copy(handlers, env.updateHandlers())
	startFakeService(t, handlers)
}

// updateHandlers answer the check of the updates of the stack and its update.
func (e *actionApproveEnv) updateHandlers() fakeHandlers {
	return fakeHandlers{
		control.UpdatesListCommand: func(json.RawMessage) any {
			e.note("updates")
			return control.UpdatesResult{Stacks: []control.StackUpdates{{Name: "web", Items: e.updates}}}
		},
		control.UpdateRunCommand: func(raw json.RawMessage) any {
			e.note(control.UpdateRunCommand)
			_ = json.Unmarshal(raw, &e.updateArgs)
			return control.UpdateRunResult{Stacks: []control.StackUpdateRun{{Name: "web", Steps: []control.UpdateStepInfo{
				{Variable: "APP_VERSION", From: "1.0.0", To: "1.1.0", Result: "succeeded"}}}}}
		},
	}
}

func actionContent(action string) control.ProposalStackAction {
	return control.ProposalStackAction{Stack: "web", Action: action, Reason: "why"}
}

func TestStackActionApproveRunsTheCommandOfEachAction(t *testing.T) {
	commands := map[string]string{
		control.StackActionStart: control.StackStartCommand, control.StackActionStop: control.StackStopCommand,
		control.StackActionRestart: control.StackRestartCommand, control.StackActionDeploy: control.DeployCommand,
		control.StackActionCancel: control.CancelCommand,
	}
	for _, action := range control.StackActions {
		t.Run(action, func(t *testing.T) {
			useFolderHost(t)
			env := &actionApproveEnv{content: actionContent(action), hasStack: true}
			startActionApproveEnv(t, env)
			useTerminalStdin(t, "y\n")
			code, stdout, stderr := run(t, "proposal", "approve", approveID, "--output", "json")
			if code != 0 {
				t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
			}
			ask := ""
			if action != control.StackActionCancel {
				ask = "status," // the question looks for a running observation first
			}
			if got, want := env.history(), "show,status,"+ask+"show,status,approve,"+commands[action]+":web,result"; got != want {
				t.Fatalf("order %q, want %q", got, want)
			}
			if !env.result.Applied || env.result.Fingerprint != "fp-one" {
				t.Fatalf("result %+v", env.result)
			}
			if !strings.Contains(stdout, `"action": "`+action+`"`) && !strings.Contains(stdout, `"action":"`+action+`"`) {
				t.Fatalf("stdout %q", stdout)
			}
			if !strings.Contains(stderr, "Effect:") || !strings.Contains(stderr, "stack:") {
				t.Fatalf("stderr lacks the effect: %q", stderr)
			}
			if action == control.StackActionCancel && !strings.Contains(stderr, "ROLLED BACK") {
				t.Fatalf("the rollback is not named: %q", stderr)
			}
		})
	}
}

func TestStackActionApproveRefusesAGoneStackAndAChangedProposal(t *testing.T) {
	useFolderHost(t)
	env := &actionApproveEnv{content: actionContent(control.StackActionStop)}
	startActionApproveEnv(t, env)
	useTerminalStdin(t, "y\n")
	code, _, stderr := run(t, "proposal", "approve", approveID)
	if code == 0 || !strings.Contains(stderr, "does not exist") || strings.Contains(env.history(), "approve") {
		t.Fatalf("gone: code %d, order %q, stderr %q", code, env.history(), stderr)
	}

	env = &actionApproveEnv{content: actionContent(control.StackActionStop), hasStack: true,
		fingerprint: func(n int) string { return map[bool]string{true: "fp-one", false: "fp-two"}[n == 1] }}
	startActionApproveEnv(t, env)
	useTerminalStdin(t, "y\n")
	code, _, stderr = run(t, "proposal", "approve", approveID)
	if code == 0 || !strings.Contains(stderr, "changed since it was shown") || strings.Contains(env.history(), "approve") {
		t.Fatalf("changed: code %d, order %q, stderr %q", code, env.history(), stderr)
	}
}

func TestStackActionApproveDeclinedAndFailedKeepsTheResultAndNeedsAPerson(t *testing.T) {
	useFolderHost(t)
	env := &actionApproveEnv{content: actionContent(control.StackActionCancel), hasStack: true}
	startActionApproveEnv(t, env)
	useTerminalStdin(t, "n\n")
	if code, _, _ := run(t, "proposal", "approve", approveID); code == 0 || env.history() != "show,status" {
		t.Fatalf("declined: code %d, order %q", code, env.history())
	}

	env = &actionApproveEnv{content: actionContent(control.StackActionCancel), hasStack: true,
		runErr: control.NewError(control.CodeNoRun, "the stack has no run in progress")}
	startActionApproveEnv(t, env)
	useTerminalStdin(t, "y\n")
	code, _, _ := run(t, "proposal", "approve", approveID)
	if code == 0 || env.result.Applied || env.result.Message == "" || !strings.HasSuffix(env.history(), "cancel:web,result") {
		t.Fatalf("code %d, order %q, result %+v", code, env.history(), env.result)
	}
	useTerminalStdin(t, "y\n")
	before := env.history()
	if code, _, _ := run(t, "proposal", "approve", approveID, "--agent"); code == 0 || env.history() != before {
		t.Fatalf("agent: code %d, order %q", code, env.history())
	}
}

func TestAnUpdateProposalShowsTheVersionsItTakesAndRunsTheUpdateOfTheStackAlone(t *testing.T) {
	useFolderHost(t)
	env := &actionApproveEnv{content: actionContent(control.StackActionUpdate), hasStack: true,
		updates: []control.UpdateInfo{{Variable: "APP_VERSION", Current: "1.0.0", Selected: "1.1.0", Status: "update"},
			{Variable: "DB_VERSION", Current: "16.1", Status: "current"}}}
	startActionApproveEnv(t, env)
	useTerminalStdin(t, "y\n")
	code, stdout, stderr := run(t, "proposal", "approve", approveID, "--output", "json")
	if code != 0 || !strings.Contains(stderr, "APP_VERSION 1.0.0 -> 1.1.0") || strings.Contains(stderr, "DB_VERSION") {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if want := (control.UpdateRunArgs{Stacks: []string{"web"}}); env.updateArgs.Version != "" || len(env.updateArgs.Stacks) != 1 || env.updateArgs.Stacks[0] != want.Stacks[0] {
		t.Fatalf("update asked for %+v", env.updateArgs)
	}
	if !env.result.Applied || !strings.Contains(env.history(), "approve,"+control.UpdateRunCommand+",result") {
		t.Fatalf("order %q, result %+v", env.history(), env.result)
	}
}

func TestAnUpdateProposalWithNothingOfferedAnyMoreChangesNothing(t *testing.T) {
	useFolderHost(t)
	env := &actionApproveEnv{content: actionContent(control.StackActionUpdate), hasStack: true,
		updates: []control.UpdateInfo{{Variable: "APP_VERSION", Current: "1.1.0", Status: "current"}}}
	startActionApproveEnv(t, env)
	useTerminalStdin(t, "y\n")
	if code, _, _ := run(t, "proposal", "approve", approveID, "--output", "json"); code == 0 || strings.Contains(env.history(), "approve,") {
		t.Fatalf("code %d, order %q", code, env.history())
	}
}
