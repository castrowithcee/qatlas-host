package cli

import (
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const rollbackTestRun = "20300110T120000Z-0123abcd"

// rollbackEnv is a fake deploy service holding one rollback proposal. head is the head the n-th check answers.
type rollbackEnv struct {
	mu      sync.Mutex
	order   []string
	kind    string
	head    func(n int) string
	checks  []control.ReturnArgs
	runs    []control.ReturnArgs
	checkN  int
	result  control.ProposalResultArgs
	runDone string
}

func (e *rollbackEnv) note(s string) {
	e.mu.Lock()
	e.order = append(e.order, s)
	e.mu.Unlock()
}

func (e *rollbackEnv) history() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return strings.Join(e.order, ",")
}

func rollbackPlanOf(a control.ReturnArgs, head string) control.ReturnCheckResult {
	plan := control.ReturnCheckResult{Stack: a.Stack, Run: a.Run, Data: a.Data, Head: head,
		Steps: []control.ReturnStepInfo{{Variable: "APP_VERSION", From: "2.0", To: "1.0"}}}
	if a.Data == control.ReturnRestoreData {
		plan.Backup = "20300110T115900Z-feedbeef"
	}
	return plan
}

func startRollbackEnv(t *testing.T, env *rollbackEnv) {
	t.Helper()
	if env.head == nil {
		env.head = func(int) string { return "head-one" }
	}
	if env.kind == "" {
		env.kind = control.ProposalKindRollback
	}
	if env.runDone == "" {
		env.runDone = "succeeded"
	}
	base := control.RollbackBase(rollbackPlanOf(control.ReturnArgs{Stack: "web", Run: rollbackTestRun}, "head-one"))
	startFakeService(t, fakeHandlers{
		control.ProposalShowCommand: func(json.RawMessage) any {
			env.note("show")
			info := proposalInfo(approveID, control.ProposalOpen)
			info.Kind, info.Fingerprint, info.Reason = env.kind, "fp-one", "the update broke the login"
			content, _ := json.Marshal(control.ProposalRollback{Stack: "web", Run: rollbackTestRun, Base: base})
			return control.ProposalShowResult{ProposalInfo: info, Content: content}
		},
		control.ReturnCheckCommand: func(raw json.RawMessage) any {
			var a control.ReturnArgs
			_ = json.Unmarshal(raw, &a)
			env.mu.Lock()
			env.checkN++
			n := env.checkN
			env.checks = append(env.checks, a)
			env.mu.Unlock()
			env.note("check")
			return rollbackPlanOf(a, env.head(n))
		},
		control.ProposalApproveCommand: func(json.RawMessage) any {
			env.note("approve")
			return proposalInfo(approveID, control.ProposalApproving)
		},
		control.ReturnRunCommand: func(raw json.RawMessage) any {
			var a control.ReturnArgs
			_ = json.Unmarshal(raw, &a)
			env.mu.Lock()
			env.runs = append(env.runs, a)
			env.mu.Unlock()
			env.note("run")
			return control.ReturnRunResult{ReturnCheckResult: rollbackPlanOf(a, ""), ReturnRun: "20300110T121000Z-aaaabbbb",
				Commit: "abc1234", Result: env.runDone}
		},
		control.ProposalResultCommand: func(raw json.RawMessage) any {
			env.note("result")
			_ = json.Unmarshal(raw, &env.result)
			return proposalInfo(approveID, control.ProposalApplied)
		},
	})
}

func approveRollbackReviewed(t *testing.T, extra ...string) (int, string, string) {
	t.Helper()
	useReviewedRun(t, "")
	args := append([]string{"proposal", "approve", approveID, "--fingerprint", "fp-one", "--confirm", "--output", "json"}, extra...)
	return run(t, args...)
}

func TestRollbackApproveWithoutDataChoiceIsRefusedBeforeAnyEffect(t *testing.T) {
	useFolderHost(t)
	env := &rollbackEnv{}
	startRollbackEnv(t, env)
	code, stdout, stderr := approveRollbackReviewed(t)
	if code == 0 || stdout != "" || !strings.Contains(stderr, "exactly one of --keep-data and --restore-data") {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if h := env.history(); strings.Contains(h, "approve") || strings.Contains(h, "run") {
		t.Fatalf("something was applied: %q", h)
	}
}

func TestRollbackApproveWithBothChoicesIsRefusedBeforeTheServiceIsAsked(t *testing.T) {
	useFolderHost(t)
	env := &rollbackEnv{}
	startRollbackEnv(t, env)
	code, _, stderr := approveRollbackReviewed(t, "--keep-data", "--restore-data")
	if code == 0 || !strings.Contains(stderr, "exclude each other") || env.history() != "" {
		t.Fatalf("code %d, order %q, stderr %q", code, env.history(), stderr)
	}
}

func TestRollbackApproveWithKeepDataRunsTheReturnWithThatChoice(t *testing.T) {
	useFolderHost(t)
	env := &rollbackEnv{}
	startRollbackEnv(t, env)
	code, stdout, stderr := approveRollbackReviewed(t, "--keep-data")
	if code != 0 {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if got, want := env.history(), "show,check,show,check,approve,run,result"; got != want {
		t.Fatalf("order %q, want %q", got, want)
	}
	if len(env.runs) != 1 || env.runs[0] != (control.ReturnArgs{Stack: "web", Run: rollbackTestRun, Data: control.ReturnKeepData}) || !env.result.Applied {
		t.Fatalf("runs %+v, result %+v", env.runs, env.result)
	}
	got := decodeObject(t, stdout)
	if got["proposal"] != approveID || got["stack"] != "web" || got["data"] != "keep" || got["result"] != "succeeded" {
		t.Fatalf("result %v", got)
	}
	if strings.Contains(stderr, "WARNING") {
		t.Errorf("keeping the data shows the warning:\n%s", stderr)
	}
}

func TestRollbackApproveWithRestoreDataWarnsBeforeTheLastQuestion(t *testing.T) {
	useFolderHost(t)
	env := &rollbackEnv{}
	startRollbackEnv(t, env)
	useTerminalStdin(t, "y\n")
	code, _, stderr := run(t, "proposal", "approve", approveID, "--restore-data")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	warn, ask := strings.Index(stderr, "WARNING"), strings.Index(stderr, "[y/N]")
	if warn < 0 || ask < 0 || warn > ask || !strings.Contains(stderr, "discards everything written") {
		t.Fatalf("warning at %d, question at %d:\n%s", warn, ask, stderr)
	}
	if len(env.runs) != 1 || env.runs[0].Data != control.ReturnRestoreData {
		t.Fatalf("runs %+v", env.runs)
	}
}

func TestRollbackApproveWithoutConfirmShowsTheWayBackAndAppliesNothing(t *testing.T) {
	useFolderHost(t)
	env := &rollbackEnv{}
	startRollbackEnv(t, env)
	useReviewedRun(t, "")
	code, stdout, stderr := run(t, "proposal", "approve", approveID, "--fingerprint", "fp-one", "--restore-data")
	if code != 2 || stdout != "" || strings.Contains(env.history(), "approve") || strings.Contains(env.history(), "run") {
		t.Fatalf("code %d, order %q, stdout %q, stderr %q", code, env.history(), stdout, stderr)
	}
	for _, want := range []string{"web", rollbackTestRun, "APP_VERSION 2.0 -> 1.0", "WARNING", "the update broke the login"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr lacks %q:\n%s", want, stderr)
		}
	}
}

func TestRollbackApproveRefusesAHeadThatChangedSinceSubmission(t *testing.T) {
	for name, head := range map[string]func(int) string{
		"before the first look": func(int) string { return "head-two" },
		"before the run": func(n int) string {
			if n == 1 {
				return "head-one"
			}
			return "head-two"
		},
	} {
		t.Run(name, func(t *testing.T) {
			useFolderHost(t)
			env := &rollbackEnv{head: head}
			startRollbackEnv(t, env)
			code, stdout, stderr := approveRollbackReviewed(t, "--keep-data")
			if code == 0 || stdout != "" || !strings.Contains(stderr, "changed since") {
				t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
			}
			if h := env.history(); strings.Contains(h, "approve") || strings.Contains(h, "run") {
				t.Fatalf("something was applied: %q", h)
			}
		})
	}
}

func TestProposalChangedRefusalCarriesTheServiceCode(t *testing.T) {
	var remote *control.Error
	if !errors.As(rollbackChanged("x"), &remote) || remote.Code != control.CodeProposalChanged {
		t.Fatalf("no proposal-changed cause: %v", remote)
	}
}

func TestDataChoiceIsRefusedForAnotherKind(t *testing.T) {
	useFolderHost(t)
	env := &windowEnv{content: control.WindowSetArgs{Days: []string{"sat"}}}
	startWindowEnv(t, env)
	useReviewedRun(t, "")
	code, _, stderr := run(t, "proposal", "approve", approveID, "--fingerprint", "fp-one", "--confirm", "--keep-data")
	if code == 0 || !strings.Contains(stderr, "kind rollback only") || strings.Contains(env.history(), "approve") {
		t.Fatalf("code %d, order %q, stderr %q", code, env.history(), stderr)
	}
}

// A program that does not know a kind keeps and lists the stored proposal, and refuses to approve it without
// asking the service to take the approval.
func TestProposalOfAnUnknownKindIsRefusedOnApprovalAndChangesNothing(t *testing.T) {
	useFolderHost(t)
	env := &rollbackEnv{kind: "kind-from-a-newer-version"}
	startRollbackEnv(t, env)
	code, stdout, stderr := approveRollbackReviewed(t)
	if code == 0 || stdout != "" || !strings.Contains(stderr, "cannot apply a proposal of the kind") {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if h := env.history(); strings.Contains(h, "approve") || strings.Contains(h, "run") || strings.Contains(h, "check") {
		t.Fatalf("something was applied: %q", h)
	}
}
