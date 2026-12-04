package cli

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
)

// updateVersionEnv is a fake deploy service holding one update-version proposal. current is the version the
// variable has and head the commit of the repository now; runs records update.run.
type updateVersionEnv struct {
	mu      sync.Mutex
	order   []string
	content control.ProposalUpdateVersion
	current string
	head    string
	steps   []control.UpdateStepInfo
	runErr  *control.Error
	runs    []control.UpdateRunArgs
	result  control.ProposalResultArgs
}

func (e *updateVersionEnv) note(s string) {
	e.mu.Lock()
	e.order = append(e.order, s)
	e.mu.Unlock()
}

func (e *updateVersionEnv) history() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return strings.Join(e.order, ",")
}

func newUpdateVersionEnv() *updateVersionEnv {
	return &updateVersionEnv{
		content: control.ProposalUpdateVersion{Stack: "web", Variable: "APP_VERSION", Version: "2.1.0",
			Base: control.ProposalUpdateVersionBase{Version: "1.2.0", Head: "abc123"}},
		current: "1.2.0", head: "abc123",
		steps: []control.UpdateStepInfo{{Variable: "APP_VERSION", From: "1.2.0", To: "2.1.0", Run: "r-1", Commit: "def456", Result: engine.ResultSucceeded}},
	}
}

func startUpdateVersionEnv(t *testing.T, env *updateVersionEnv) {
	t.Helper()
	startFakeService(t, fakeHandlers{
		control.ProposalShowCommand: func(json.RawMessage) any {
			env.note("show")
			info := proposalInfo(approveID, control.ProposalOpen)
			info.Kind = control.ProposalKindUpdateVersion
			info.Fingerprint = "fp-one"
			info.Reason = "security fix\x1b[2J"
			content, _ := json.Marshal(env.content)
			return control.ProposalShowResult{ProposalInfo: info, Content: content}
		},
		control.UpdatesListCommand: func(json.RawMessage) any {
			env.note("updates")
			return control.UpdatesResult{Stacks: []control.StackUpdates{{Name: "web", Items: []control.UpdateInfo{
				{Variable: "APP_VERSION", Current: env.current, Selected: "1.4.0", MajorAvailable: "2.1.0", Status: engine.UpdateAvailable}}}}}
		},
		control.StatusCommand: func(json.RawMessage) any {
			return control.StatusResult{Engine: control.EngineStatus{
				Sources: []control.SourceStatus{{ID: "src-1", Head: env.head}},
				Stacks:  []control.StackStatus{{Name: "web", Source: "src-1"}}}}
		},
		control.ProposalApproveCommand: func(json.RawMessage) any {
			env.note("approve")
			return proposalInfo(approveID, control.ProposalApproving)
		},
		control.UpdateRunCommand: func(raw json.RawMessage) any {
			var a control.UpdateRunArgs
			_ = json.Unmarshal(raw, &a)
			env.mu.Lock()
			env.runs = append(env.runs, a)
			env.mu.Unlock()
			env.note("run")
			if env.runErr != nil {
				return env.runErr
			}
			return control.UpdateRunResult{Stacks: []control.StackUpdateRun{{Name: a.Stacks[0], Steps: env.steps}}}
		},
		control.ProposalResultCommand: func(raw json.RawMessage) any {
			env.note("result")
			_ = json.Unmarshal(raw, &env.result)
			return proposalInfo(approveID, control.ProposalApplied)
		},
	})
}

func approveUpdateReviewed(t *testing.T, extra ...string) (int, string, string) {
	t.Helper()
	useReviewedRun(t, "")
	args := append([]string{"proposal", "approve", approveID, "--fingerprint", "fp-one", "--confirm", "--output", "json"}, extra...)
	return run(t, args...)
}

func TestUpdateVersionApproveRunsTheUpdateWithVersionAndVariable(t *testing.T) {
	useFolderHost(t)
	env := newUpdateVersionEnv()
	startUpdateVersionEnv(t, env)
	code, stdout, stderr := approveUpdateReviewed(t)
	if code != 0 {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if got, want := env.history(), "show,updates,show,updates,approve,run,result"; got != want {
		t.Fatalf("order %q, want %q", got, want)
	}
	if len(env.runs) != 1 || strings.Join(env.runs[0].Stacks, ",") != "web" || env.runs[0].Version != "2.1.0" || env.runs[0].Variable != "APP_VERSION" || !env.result.Applied {
		t.Fatalf("runs %+v, result %+v", env.runs, env.result)
	}
	if got := decodeObject(t, stdout); got["proposal"] != approveID || got["version"] != "2.1.0" || got["result"] != engine.ResultSucceeded {
		t.Fatalf("result %v", got)
	}
}

func TestUpdateVersionApproveWithoutConfirmShowsTheMoveAndRunsNothing(t *testing.T) {
	useFolderHost(t)
	env := newUpdateVersionEnv()
	startUpdateVersionEnv(t, env)
	useReviewedRun(t, "")
	code, stdout, stderr := run(t, "proposal", "approve", approveID, "--fingerprint", "fp-one")
	if code != 2 || stdout != "" || strings.Contains(env.history(), "run") || strings.Contains(env.history(), "approve") {
		t.Fatalf("code %d, order %q, stdout %q, stderr %q", code, env.history(), stdout, stderr)
	}
	for _, want := range []string{"APP_VERSION", "1.2.0 -> 2.1.0", "above the stack's ceiling", "security fix"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr lacks %q:\n%s", want, stderr)
		}
	}
	if strings.ContainsRune(stderr, 0x1b) {
		t.Errorf("stderr holds a control character: %q", stderr)
	}
}

func TestUpdateVersionApproveRefusesAChangedVersionOrHead(t *testing.T) {
	for name, change := range map[string]func(*updateVersionEnv){
		"version": func(e *updateVersionEnv) { e.current = "1.3.0" },
		"head":    func(e *updateVersionEnv) { e.head = "fff999" },
	} {
		t.Run(name, func(t *testing.T) {
			useFolderHost(t)
			env := newUpdateVersionEnv()
			change(env)
			startUpdateVersionEnv(t, env)
			code, stdout, stderr := approveUpdateReviewed(t)
			if code == 0 || stdout != "" || !strings.Contains(stderr, "nothing was applied") {
				t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
			}
			if h := env.history(); strings.Contains(h, "approve") || strings.Contains(h, "run") {
				t.Fatalf("something was applied: %q", h)
			}
		})
	}
}

func TestUpdateVersionApproveFailureIsKeptOnTheProposal(t *testing.T) {
	useFolderHost(t)
	env := newUpdateVersionEnv()
	env.steps[0].Result = engine.ResultFailed
	startUpdateVersionEnv(t, env)
	code, stdout, _ := approveUpdateReviewed(t)
	if code == 0 || stdout != "" || env.result.Applied || env.result.Message == "" {
		t.Fatalf("code %d, stdout %q, result %+v", code, stdout, env.result)
	}
}

func TestUpdateVersionApproveNeedsRoot(t *testing.T) {
	useFolderHost(t)
	env := newUpdateVersionEnv()
	startUpdateVersionEnv(t, env)
	folders.euid = func() int { return 1000 }
	code, _, stderr := approveUpdateReviewed(t)
	if code == 0 || !strings.Contains(stderr, "needs root") || env.history() != "" {
		t.Fatalf("code %d, order %q, stderr %q", code, env.history(), stderr)
	}
}

// A proposal of a kind this version does not know is refused before anything is asked or applied; this holds
// for update-version on a program that predates it as well.
func TestApproveRefusesAKindThisVersionCannotApply(t *testing.T) {
	useFolderHost(t)
	var mu sync.Mutex
	var calls []string
	startFakeService(t, fakeHandlers{
		control.ProposalShowCommand: func(json.RawMessage) any {
			info := proposalInfo(approveID, control.ProposalOpen)
			info.Kind = "from-a-newer-version"
			info.Fingerprint = "fp-one"
			return control.ProposalShowResult{ProposalInfo: info, Content: json.RawMessage(`{}`)}
		},
		control.ProposalApproveCommand: func(json.RawMessage) any {
			mu.Lock()
			calls = append(calls, "approve")
			mu.Unlock()
			return proposalInfo(approveID, control.ProposalApproving)
		},
	})
	code, _, stderr := approveUpdateReviewed(t)
	mu.Lock()
	defer mu.Unlock()
	if code == 0 || !strings.Contains(stderr, "cannot apply a proposal of the kind") || len(calls) != 0 {
		t.Fatalf("code %d, calls %v, stderr %q", code, calls, stderr)
	}
}
