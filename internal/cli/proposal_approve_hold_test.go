package cli

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

type holdApproveEnv struct {
	mu          sync.Mutex
	order       []string
	showN       int
	fingerprint func(n int) string
	content     control.ProposalStackHold
	stack       func(n int) *control.StackStatus // nil: the stack does not exist
	statusN     int
	result      control.ProposalResultArgs
	holdErr     *control.Error
}

func (e *holdApproveEnv) note(s string) {
	e.mu.Lock()
	e.order = append(e.order, s)
	e.mu.Unlock()
}

func (e *holdApproveEnv) history() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return strings.Join(e.order, ",")
}

func startHoldApproveEnv(t *testing.T, env *holdApproveEnv) {
	t.Helper()
	if env.fingerprint == nil {
		env.fingerprint = func(int) string { return "fp-one" }
	}
	command := func(name string) func(json.RawMessage) any {
		return func(raw json.RawMessage) any {
			var a control.HoldArgs
			_ = json.Unmarshal(raw, &a)
			env.note(name + ":" + a.Stack)
			if env.holdErr != nil {
				return env.holdErr
			}
			if name == control.ResumeCommand {
				return control.ResumeResult{Stack: a.Stack}
			}
			return control.HoldResult{Stack: a.Stack, Active: true, Changed: true}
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
			info.Kind = control.ProposalKindStackHold
			info.Fingerprint = env.fingerprint(n)
			content, _ := json.Marshal(env.content)
			return control.ProposalShowResult{ProposalInfo: info, Content: content}
		},
		control.StatusCommand: func(json.RawMessage) any {
			env.mu.Lock()
			env.statusN++
			n := env.statusN
			env.mu.Unlock()
			env.note("status")
			res := control.StatusResult{Engine: control.EngineStatus{Stacks: []control.StackStatus{}}}
			if s := env.stack(n); s != nil {
				res.Engine.Stacks = append(res.Engine.Stacks, *s)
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
	}
	for _, c := range []string{control.PauseCommand, control.UnpauseCommand, control.PinCommand, control.UnpinCommand, control.ResumeCommand} {
		handlers[c] = command(c)
	}
	startFakeService(t, handlers)
}

var holdSince = time.Date(2030, 1, 9, 8, 0, 0, 0, time.UTC)

// holdStateFor is a stack whose mark is in the state in which the action changes something.
func holdStateFor(action string) control.StackStatus {
	st := control.StackStatus{Name: "web"}
	switch action {
	case control.HoldActionUnpause:
		st.OperatorPause = &control.HoldInfo{Since: holdSince}
	case control.HoldActionUnpin:
		st.Pinned = &control.HoldInfo{Since: holdSince}
	case control.HoldActionResume:
		st.Paused = &control.PauseInfo{Since: holdSince, Run: "run-1", Reason: "rollback failed at the demo step"}
	}
	return st
}

func holdContent(action string) control.ProposalStackHold {
	return control.ProposalStackHold{Stack: "web", Action: action, Reason: "why", Base: control.HoldBase(action, holdStateFor(action))}
}

func TestStackHoldApproveRunsTheCommandOfEachAction(t *testing.T) {
	for _, action := range control.HoldActions {
		t.Run(action, func(t *testing.T) {
			useFolderHost(t)
			st := holdStateFor(action)
			env := &holdApproveEnv{content: holdContent(action), stack: func(int) *control.StackStatus { return &st }}
			startHoldApproveEnv(t, env)
			useTerminalStdin(t, "y\n")
			code, stdout, stderr := run(t, "proposal", "approve", approveID, "--output", "json")
			if code != 0 {
				t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
			}
			if got, want := env.history(), "show,status,show,status,approve,"+action+":web,result"; got != want {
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
			if action == control.HoldActionResume && !strings.Contains(stderr, "rollback failed at the demo step") {
				t.Fatalf("the reason of the pause is not shown: %q", stderr)
			}
		})
	}
}

func TestStackHoldApproveRefusesAChangedStateOrAGoneStack(t *testing.T) {
	changed := holdStateFor(control.HoldActionUnpause)
	changed.OperatorPause = &control.HoldInfo{Since: holdSince.Add(time.Hour)}
	gone := func(int) *control.StackStatus { return nil }
	for name, tc := range map[string]struct {
		stack func(int) *control.StackStatus
		want  string
	}{
		"mark changed before the first look": {func(int) *control.StackStatus { return &changed }, "changed since the proposal was submitted"},
		"stack gone":                         {gone, "does not exist"},
	} {
		t.Run(name, func(t *testing.T) {
			useFolderHost(t)
			env := &holdApproveEnv{content: holdContent(control.HoldActionUnpause), stack: tc.stack}
			startHoldApproveEnv(t, env)
			useTerminalStdin(t, "y\n")
			code, _, stderr := run(t, "proposal", "approve", approveID)
			if code == 0 || !strings.Contains(stderr, tc.want) || strings.Contains(env.history(), "approve") {
				t.Fatalf("code %d, order %q, stderr %q", code, env.history(), stderr)
			}
		})
	}
}

func TestStackHoldApproveRefusesAStateThatChangedAfterTheQuestion(t *testing.T) {
	useFolderHost(t)
	st := holdStateFor(control.HoldActionUnpause)
	moved := st
	moved.OperatorPause = &control.HoldInfo{Since: holdSince.Add(time.Hour)}
	env := &holdApproveEnv{content: holdContent(control.HoldActionUnpause), stack: func(n int) *control.StackStatus {
		if n > 1 {
			return &moved
		}
		return &st
	}}
	startHoldApproveEnv(t, env)
	useTerminalStdin(t, "y\n")
	code, _, _ := run(t, "proposal", "approve", approveID)
	if code == 0 || strings.Contains(env.history(), "approve") || strings.Contains(env.history(), "unpause") {
		t.Fatalf("code %d, order %q", code, env.history())
	}
}

func TestStackHoldApproveRefusesAChangedProposalAndDeclines(t *testing.T) {
	useFolderHost(t)
	st := holdStateFor(control.HoldActionPause)
	env := &holdApproveEnv{content: holdContent(control.HoldActionPause), stack: func(int) *control.StackStatus { return &st },
		fingerprint: func(n int) string { return map[bool]string{true: "fp-one", false: "fp-two"}[n == 1] }}
	startHoldApproveEnv(t, env)
	useTerminalStdin(t, "y\n")
	code, _, stderr := run(t, "proposal", "approve", approveID)
	if code == 0 || !strings.Contains(stderr, "changed since it was shown") || strings.Contains(env.history(), "approve") {
		t.Fatalf("code %d, order %q, stderr %q", code, env.history(), stderr)
	}
	env2 := &holdApproveEnv{content: holdContent(control.HoldActionPause), stack: func(int) *control.StackStatus { return &st }}
	startHoldApproveEnv(t, env2)
	useTerminalStdin(t, "n\n")
	if code, _, _ := run(t, "proposal", "approve", approveID); code == 0 || env2.history() != "show,status" {
		t.Fatalf("declined: code %d, order %q", code, env2.history())
	}
}

func TestStackHoldApproveKeepsAFailureOnTheProposalAndNeedsAPerson(t *testing.T) {
	useFolderHost(t)
	st := holdStateFor(control.HoldActionPause)
	env := &holdApproveEnv{content: holdContent(control.HoldActionPause), stack: func(int) *control.StackStatus { return &st },
		holdErr: control.NewError(control.CodeBusy, "the stack is busy")}
	startHoldApproveEnv(t, env)
	useTerminalStdin(t, "y\n")
	code, _, _ := run(t, "proposal", "approve", approveID)
	if code == 0 || env.result.Applied || env.result.Message == "" || !strings.HasSuffix(env.history(), "pause:web,result") {
		t.Fatalf("code %d, order %q, result %+v", code, env.history(), env.result)
	}
	useTerminalStdin(t, "y\n")
	before := env.history()
	if code, _, _ := run(t, "proposal", "approve", approveID, "--agent"); code == 0 || env.history() != before {
		t.Fatalf("agent: code %d, order %q", code, env.history())
	}
}
