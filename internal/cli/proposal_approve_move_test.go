package cli

import (
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// moveProposalEnv holds one open source-move proposal on top of the fake service of a move.
type moveProposalEnv struct {
	mu      sync.Mutex
	order   []string
	content control.ProposalSourceMove
	kind    string
	result  control.ProposalResultArgs
}

func (e *moveProposalEnv) note(s string) {
	e.mu.Lock()
	e.order = append(e.order, s)
	e.mu.Unlock()
}

func (e *moveProposalEnv) history() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return strings.Join(e.order, ",")
}

// startMoveProposal starts the fake service of a move with the proposal. bind decides the state the proposal is
// bound to: the preview as the service answers it, or any other text.
func startMoveProposal(t *testing.T, change func(*moveFake), bind func(control.SourceMoveResult) string) (*moveFake, *moveProposalEnv) {
	t.Helper()
	env := &moveProposalEnv{kind: control.ProposalKindSourceMove}
	var f *moveFake
	f = startMove(t, func(f *moveFake) {
		if change != nil {
			change(f)
		}
		f.extra = fakeHandlers{
			control.ProposalShowCommand: func(json.RawMessage) any {
				env.note("show")
				info := proposalInfo(approveID, control.ProposalOpen)
				info.Kind, info.Fingerprint = env.kind, "fp-one"
				content, _ := json.Marshal(env.content)
				return control.ProposalShowResult{ProposalInfo: info, Content: content}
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
	}, true)
	shown := f.preview
	shown.Path, shown.Into, shown.Target = f.path, f.into, f.target
	env.content = control.ProposalSourceMove{Path: f.path, Into: f.into, Target: f.target, Stack: "myapp", Ports: f.ports, Running: 1, Base: bind(shown)}
	return f, env
}

func boundToPreview(res control.SourceMoveResult) string { return res.Binding() }

func approveMove(t *testing.T, answer string) (code int, stdout, stderr string) {
	t.Helper()
	useTerminalStdin(t, answer)
	return run(t, "proposal", "approve", approveID, "--output", "json")
}

func TestSourceMoveApproveMovesTheProjectAndKeepsTheResult(t *testing.T) {
	f, env := startMoveProposal(t, func(f *moveFake) { f.ports = []int{443} }, boundToPreview)
	code, stdout, stderr := approveMove(t, "y\n")
	if code != 0 {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if got := env.history(); got != "show,show,approve,result" {
		t.Fatalf("order %q", got)
	}
	if !env.result.Applied || env.result.Fingerprint != "fp-one" {
		t.Fatalf("result %+v", env.result)
	}
	if got := f.recorded(); !slices.Contains(got, "down") || !slices.Contains(got, "deploy") || !exists(f.target) || exists(f.path) {
		t.Fatalf("events %v, the folder did not move", got)
	}
	var out moveOutput
	if err := json.Unmarshal([]byte(stdout), &out); err != nil || !out.Moved {
		t.Fatalf("%v: %s", err, stdout)
	}
	for _, want := range []string{"stack:    myapp", "port 80 or 443", "down meanwhile"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr lacks %q:\n%s", want, stderr)
		}
	}
}

func TestSourceMoveApproveSaysNothingOfPortsWithoutWebPorts(t *testing.T) {
	_, env := startMoveProposal(t, func(f *moveFake) { f.ports = []int{9000} }, boundToPreview)
	code, _, stderr := approveMove(t, "n\n")
	if code == 0 || strings.Contains(stderr, "port 80 or 443") || strings.Contains(env.history(), "approve") {
		t.Fatalf("code %d, history %q, stderr %q", code, env.history(), stderr)
	}
}

func TestSourceMoveApproveRefusesAChangedStateWithProposalChanged(t *testing.T) {
	f, env := startMoveProposal(t, nil, func(control.SourceMoveResult) string { return "an-earlier-state" })
	code, stdout, stderr := approveMove(t, "y\n")
	if code == 0 || !strings.Contains(stderr, "not in the state the proposal was submitted with") || !strings.Contains(stderr, "nothing was applied") {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if code != 2 {
		t.Errorf("code %d, want the exit code of an invalid request", code)
	}
	if strings.Contains(env.history(), "approve") || strings.Contains(env.history(), "result") || len(f.recorded()) != 0 || !exists(f.path) {
		t.Fatalf("history %q, events %v: something was applied", env.history(), f.recorded())
	}
}

func TestSourceMoveApproveChecksTheBlocksAgain(t *testing.T) {
	block := control.SourceMoveIssue{Code: control.MoveAbsoluteBind, Reason: "a bind mount names a path inside the old folder", Fix: "use a relative path"}
	f, env := startMoveProposal(t, func(f *moveFake) { f.blocks = []control.SourceMoveIssue{block} }, boundToPreview)
	code, stdout, stderr := approveMove(t, "y\n")
	if code == 0 || !strings.Contains(stderr, "blocked ("+control.MoveAbsoluteBind+")") {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if strings.Contains(env.history(), "approve") || len(f.recorded()) != 0 || !exists(f.path) {
		t.Fatalf("history %q, events %v: a blocked move was started", env.history(), f.recorded())
	}
}

func TestSourceMoveApproveKeepsAFailedMoveAsFailed(t *testing.T) {
	f, env := startMoveProposal(t, func(f *moveFake) { f.runResult = "failed" }, boundToPreview)
	code, _, stderr := approveMove(t, "y\n")
	if code != 1 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	if got := env.history(); got != "show,show,approve,result" || env.result.Applied || !strings.Contains(env.result.Message, "taken back") {
		t.Fatalf("history %q, result %+v", got, env.result)
	}
	f.wantBackAsBefore(t)
}

// An older program does not know the kind of a proposal that a newer one stored: it names that and applies nothing.
func TestApproveOfAKindThisProgramDoesNotKnowAppliesNothing(t *testing.T) {
	_, env := startMoveProposal(t, nil, boundToPreview)
	env.kind = "future-kind"
	code, _, stderr := approveMove(t, "y\n")
	if code == 0 || !strings.Contains(stderr, "cannot apply a proposal of the kind future-kind") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	if strings.Contains(env.history(), "approve") {
		t.Fatalf("history %q", env.history())
	}
}

func TestProposalSubmitSendsASourceMove(t *testing.T) {
	useFolderHost(t)
	var got control.ProposalSubmitArgs
	startFakeService(t, fakeHandlers{control.ProposalSubmitCommand: func(raw json.RawMessage) any {
		_ = json.Unmarshal(raw, &got)
		return proposalInfo("p-0123456789abcdef", control.ProposalOpen)
	}})
	withStdin(t, strings.NewReader(`{"path":"/srv/example-app","into":"/srv/stacks"}`))
	if code, _, stderr := run(t, "proposal", "submit", "--kind", "source-move", "--reason", "frees the old folder", "--output", "compact"); code != 0 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	if got.Kind != control.ProposalKindSourceMove || got.Reason != "frees the old folder" || !strings.Contains(string(got.Content), `"/srv/stacks"`) {
		t.Fatalf("sent %+v", got)
	}
}
