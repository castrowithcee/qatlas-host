package cli

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const promoteTestCommit = "0123456789abcdef0123456789abcdef01234567"

// stackKindEnv serves one open proposal of a kind and records the calls in order; each test adds the handlers of
// its kind.
type stackKindEnv struct {
	mu          sync.Mutex
	order       []string
	showN       int
	fingerprint func(n int) string
	kind        string
	content     any
	result      control.ProposalResultArgs
}

func (e *stackKindEnv) note(s string) {
	e.mu.Lock()
	e.order = append(e.order, s)
	e.mu.Unlock()
}

func (e *stackKindEnv) history() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return strings.Join(e.order, ",")
}

// handlers are those of the proposal itself; extra are the commands of the kind.
func (e *stackKindEnv) handlers(extra fakeHandlers) fakeHandlers {
	if e.fingerprint == nil {
		e.fingerprint = func(int) string { return "fp-one" }
	}
	h := fakeHandlers{
		control.ProposalShowCommand: func(json.RawMessage) any {
			e.mu.Lock()
			e.showN++
			n := e.showN
			e.mu.Unlock()
			e.note("show")
			info := proposalInfo(approveID, control.ProposalOpen)
			info.Kind = e.kind
			info.Fingerprint = e.fingerprint(n)
			content, _ := json.Marshal(e.content)
			return control.ProposalShowResult{ProposalInfo: info, Content: content}
		},
		control.StatusCommand: func(json.RawMessage) any {
			return control.StatusResult{Engine: control.EngineStatus{Stacks: []control.StackStatus{}}}
		},
		control.ProposalApproveCommand: func(json.RawMessage) any {
			e.note("approve")
			return proposalInfo(approveID, control.ProposalApproving)
		},
		control.ProposalResultCommand: func(raw json.RawMessage) any {
			e.note("result")
			_ = json.Unmarshal(raw, &e.result)
			return proposalInfo(approveID, control.ProposalApplied)
		},
	}
	for k, v := range extra {
		h[k] = v
	}
	return h
}

// promoteEnv is a stack-promote proposal for demo-stack from mail-relay. sourceCommit is read on each preview.
type promoteEnv struct {
	stackKindEnv
	steps        []control.PromoteStepInfo
	sourceCommit func(n int) string
	sourceN      int
	runArgs      control.PromoteArgs
	run          control.PromoteRunResult
}

func startPromoteEnv(t *testing.T, e *promoteEnv) {
	t.Helper()
	e.kind = control.ProposalKindStackPromote
	e.content = control.ProposalStackPromote{Stack: "demo-stack", Source: "mail-relay", Reason: "why"}
	if e.steps == nil {
		e.steps = []control.PromoteStepInfo{{Variable: "APP_VERSION", From: "1.4.2", To: "1.5.0"}}
	}
	if e.sourceCommit == nil {
		e.sourceCommit = func(int) string { return promoteTestCommit }
	}
	if e.run.Result == "" {
		e.run = control.PromoteRunResult{Run: "20300110T120000Z-0000000a", Commit: "fedcba98", Result: "succeeded"}
	}
	startFakeService(t, e.handlers(fakeHandlers{
		control.PromoteSourceCommand: func(json.RawMessage) any {
			e.mu.Lock()
			e.sourceN++
			n := e.sourceN
			e.mu.Unlock()
			e.note("source")
			return control.PromoteSource{Stack: "mail-relay", Commit: e.sourceCommit(n), LastResult: "succeeded"}
		},
		control.PromoteCheckCommand: func(raw json.RawMessage) any {
			var a control.PromoteArgs
			_ = json.Unmarshal(raw, &a)
			e.note("check:" + a.Stack)
			return control.PromoteCheckResult{Stack: a.Stack, Source: a.Source.Stack, SourceCommit: a.Source.Commit, Steps: e.steps}
		},
		control.PromoteRunCommand: func(raw json.RawMessage) any {
			_ = json.Unmarshal(raw, &e.runArgs)
			e.note("run:" + e.runArgs.Stack)
			return e.run
		},
	}))
}

func TestStackPromoteApproveRunsBoundToTheCommitThatWasShown(t *testing.T) {
	useFolderHost(t)
	e := &promoteEnv{}
	startPromoteEnv(t, e)
	useTerminalStdin(t, "y\n")
	code, stdout, stderr := run(t, "proposal", "approve", approveID, "--output", "json")
	if code != 0 {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if got, want := e.history(), "show,source,check:demo-stack,show,source,check:demo-stack,approve,run:demo-stack,result"; got != want {
		t.Fatalf("order %q, want %q", got, want)
	}
	if e.runArgs.Commit != promoteTestCommit || e.runArgs.Source.Commit != promoteTestCommit || e.runArgs.Source.Stack != "mail-relay" {
		t.Fatalf("run args %+v", e.runArgs)
	}
	if !e.result.Applied || e.result.Fingerprint != "fp-one" {
		t.Fatalf("result %+v", e.result)
	}
	for _, want := range []string{"commit " + promoteTestCommit, "APP_VERSION 1.4.2 -> 1.5.0", "Effect:", "why"} {
		if !strings.Contains(stderr, want) {
			t.Fatalf("stderr lacks %q: %s", want, stderr)
		}
	}
	if !strings.Contains(stdout, `"run"`) || !strings.Contains(stdout, e.run.Run) || !strings.Contains(stdout, promoteTestCommit) {
		t.Fatalf("stdout %q", stdout)
	}
}

func TestStackPromoteApproveRefusesWhenTheSourceMovedOrNothingIsToDo(t *testing.T) {
	useFolderHost(t)
	e := &promoteEnv{sourceCommit: func(n int) string {
		return map[bool]string{true: promoteTestCommit, false: strings.Repeat("b", 40)}[n == 1]
	}}
	startPromoteEnv(t, e)
	useTerminalStdin(t, "y\n")
	code, _, stderr := run(t, "proposal", "approve", approveID)
	if code == 0 || !strings.Contains(stderr, "effect of the proposal changed") || strings.Contains(e.history(), "approve,") ||
		strings.Contains(e.history(), "run:") {
		t.Fatalf("moved: code %d, order %q, stderr %q", code, e.history(), stderr)
	}

	e = &promoteEnv{steps: []control.PromoteStepInfo{}}
	startPromoteEnv(t, e)
	useTerminalStdin(t, "y\n")
	code, _, stderr = run(t, "proposal", "approve", approveID)
	if code == 0 || !strings.Contains(stderr, "nothing was applied") || strings.Contains(e.history(), "approve") {
		t.Fatalf("nothing to do: code %d, order %q, stderr %q", code, e.history(), stderr)
	}
}

func TestStackPromoteApproveRefusesAChangedProposalAndAnAgentAndKeepsAFailedRun(t *testing.T) {
	useFolderHost(t)
	e := &promoteEnv{}
	e.fingerprint = func(n int) string { return map[bool]string{true: "fp-one", false: "fp-two"}[n == 1] }
	startPromoteEnv(t, e)
	useTerminalStdin(t, "y\n")
	if code, _, stderr := run(t, "proposal", "approve", approveID); code == 0 || !strings.Contains(stderr, "changed since it was shown") ||
		strings.Contains(e.history(), "approve,") {
		t.Fatalf("changed: code %d, order %q, stderr %q", code, e.history(), stderr)
	}

	e = &promoteEnv{run: control.PromoteRunResult{Run: "20300110T120000Z-0000000b", Result: "rolled-back"}}
	startPromoteEnv(t, e)
	useTerminalStdin(t, "y\n")
	code, _, stderr := run(t, "proposal", "approve", approveID)
	if code == 0 || e.result.Applied || e.result.Message == "" || !strings.HasSuffix(e.history(), "run:demo-stack,result") || !strings.Contains(stderr, "did not succeed") {
		t.Fatalf("failed run: code %d, order %q, result %+v, stderr %q", code, e.history(), e.result, stderr)
	}

	useTerminalStdin(t, "y\n")
	before := e.history()
	if code, _, _ := run(t, "proposal", "approve", approveID, "--agent"); code == 0 || e.history() != before {
		t.Fatalf("agent: code %d, order %q", code, e.history())
	}
}

func TestStackPromoteApproveDeclinedChangesNothing(t *testing.T) {
	useFolderHost(t)
	e := &promoteEnv{}
	startPromoteEnv(t, e)
	useTerminalStdin(t, "n\n")
	if code, _, _ := run(t, "proposal", "approve", approveID); code == 0 || e.history() != "show,source,check:demo-stack" {
		t.Fatalf("declined: code %d, order %q", code, e.history())
	}
}
