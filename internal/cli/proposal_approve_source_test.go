package cli

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// sourceChangesEnv is a fake deploy service holding one proposal of the kind source-changes.
type sourceChangesEnv struct {
	mu      sync.Mutex
	order   []string
	kind    string
	content control.ProposalSourceChanges
	refuse  *control.Error
	commits []control.SourceCommitArgs
	drops   []control.SourceDiscardArgs
	result  control.ProposalResultArgs
}

func (e *sourceChangesEnv) note(s string) {
	e.mu.Lock()
	e.order = append(e.order, s)
	e.mu.Unlock()
}

func (e *sourceChangesEnv) history() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return strings.Join(e.order, ",")
}

func startSourceChangesEnv(t *testing.T, env *sourceChangesEnv, action string) {
	t.Helper()
	head := strings.Repeat("a", 40)
	if env.content.Source == "" {
		env.content = control.ProposalSourceChanges{Source: "/srv/demo-stacks", Action: action, Files: []string{"web/.env", "web/compose.yaml"},
			Head: head, Hashes: map[string]string{"web/.env": "h1", "web/compose.yaml": "h2"}}
	}
	if env.kind == "" {
		env.kind = control.ProposalKindSourceChanges
	}
	startFakeService(t, fakeHandlers{
		control.ProposalShowCommand: func(json.RawMessage) any {
			env.note("show")
			info := proposalInfo(approveID, control.ProposalOpen)
			info.Kind, info.Fingerprint, info.Reason = env.kind, "fp-one", "fix the image tag\x1b[2J"
			content, _ := json.Marshal(env.content)
			return control.ProposalShowResult{ProposalInfo: info, Content: content}
		},
		control.SourceCommitCommand: func(raw json.RawMessage) any {
			var a control.SourceCommitArgs
			_ = json.Unmarshal(raw, &a)
			env.note("commit")
			if env.refuse != nil {
				return env.refuse
			}
			env.mu.Lock()
			env.commits = append(env.commits, a)
			env.mu.Unlock()
			return control.SourceCommitResult{Path: a.Path, Commit: strings.Repeat("b", 40), Committed: a.Files}
		},
		control.SourceDiscardCommand: func(raw json.RawMessage) any {
			var a control.SourceDiscardArgs
			_ = json.Unmarshal(raw, &a)
			env.note("discard")
			if env.refuse != nil {
				return env.refuse
			}
			env.mu.Lock()
			env.drops = append(env.drops, a)
			env.mu.Unlock()
			return control.SourceDiscardResult{Path: a.Path, Discarded: a.Files}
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
	})
}

func approveSourceChangesReviewed(t *testing.T, extra ...string) (int, string, string) {
	t.Helper()
	useReviewedRun(t, "")
	return run(t, append([]string{"proposal", "approve", approveID, "--fingerprint", "fp-one", "--confirm", "--output", "json"}, extra...)...)
}

func TestSourceChangesApproveCommitsWithTheBindingOfTheProposal(t *testing.T) {
	useFolderHost(t)
	env := &sourceChangesEnv{}
	startSourceChangesEnv(t, env, control.SourceChangesCommit)
	code, stdout, stderr := approveSourceChangesReviewed(t)
	if code != 0 {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if got, want := env.history(), "show,show,approve,commit,result"; got != want {
		t.Fatalf("order %q, want %q", got, want)
	}
	a := env.commits[0]
	if a.Path != "/srv/demo-stacks" || a.Head != env.content.Head || len(a.Files) != 2 || a.Binding == nil ||
		a.Binding.Head != env.content.Head || a.Binding.Hashes["web/.env"] != "h1" || !env.result.Applied {
		t.Fatalf("commit %+v, result %+v", a, env.result)
	}
	if got := decodeObject(t, stdout); got["proposal"] != approveID || got["commit"] != strings.Repeat("b", 40) {
		t.Fatalf("result %v", got)
	}
}

func TestSourceChangesApproveDiscardsAndMarksItAsDeleting(t *testing.T) {
	useFolderHost(t)
	env := &sourceChangesEnv{}
	startSourceChangesEnv(t, env, control.SourceChangesDiscard)
	useReviewedRun(t, "")
	code, stdout, stderr := run(t, "proposal", "approve", approveID, "--fingerprint", "fp-one")
	if code != 2 || stdout != "" || strings.Contains(env.history(), "approve") || len(env.drops) != 0 {
		t.Fatalf("code %d, order %q, stderr %q", code, env.history(), stderr)
	}
	for _, want := range []string{"DELETES", "cannot be brought back", "web/.env", "/srv/demo-stacks", "fix the image tag"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr lacks %q:\n%s", want, stderr)
		}
	}
	if strings.Contains(stderr, "\x1b") {
		t.Errorf("a control character reaches the terminal: %q", stderr)
	}
	code, stdout, stderr = approveSourceChangesReviewed(t)
	if code != 0 || len(env.drops) != 1 || env.drops[0].Binding == nil || len(env.commits) != 0 {
		t.Fatalf("code %d, drops %+v, stderr %q", code, env.drops, stderr)
	}
	if got := decodeObject(t, stdout); got["proposal"] != approveID || got["path"] != "/srv/demo-stacks" {
		t.Fatalf("result %v", got)
	}
}

func TestSourceChangesApproveRefusesAChangedFolderAndKeepsTheFailure(t *testing.T) {
	useFolderHost(t)
	env := &sourceChangesEnv{refuse: control.NewError(control.CodeProposalChanged, "the head or a file changed since the proposal was submitted; nothing was changed")}
	startSourceChangesEnv(t, env, control.SourceChangesCommit)
	code, stdout, stderr := approveSourceChangesReviewed(t)
	if code == 0 || stdout != "" || !strings.Contains(stderr, "changed since the proposal was submitted") {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if env.result.Applied || env.result.Retry || env.result.Message == "" || len(env.commits) != 0 {
		t.Fatalf("result %+v", env.result)
	}
}

func TestSourceChangesApproveRefusals(t *testing.T) {
	for _, tc := range []struct {
		name string
		env  *sourceChangesEnv
		args []string
		root bool
		want string
	}{
		{"wrong fingerprint", &sourceChangesEnv{}, []string{"--fingerprint", "fp-other"}, true, "not the one that was shown"},
		{"no root", &sourceChangesEnv{}, nil, false, "needs root"},
		{"broken content", &sourceChangesEnv{content: control.ProposalSourceChanges{Source: "/srv/x", Action: "commit"}}, nil, true, "cannot be read"},
		{"url flag", &sourceChangesEnv{}, []string{"--url", "ssh://git.example.test/x.git"}, true, "source-add only"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			useFolderHost(t)
			startSourceChangesEnv(t, tc.env, control.SourceChangesCommit)
			if !tc.root {
				folders.euid = func() int { return 1000 }
			}
			code, stdout, stderr := approveSourceChangesReviewed(t, tc.args...)
			if code == 0 || stdout != "" || !strings.Contains(stderr, tc.want) {
				t.Fatalf("code %d, stdout %q, stderr %q, want %q", code, stdout, stderr, tc.want)
			}
			if strings.Contains(tc.env.history(), "approve") || len(tc.env.commits)+len(tc.env.drops) != 0 {
				t.Fatalf("something was applied: %q", tc.env.history())
			}
		})
	}
}

// A program that does not know a kind lists and shows the stored proposal and refuses to apply it, so a
// proposal of a newer kind is never applied wrongly; the same holds for a kind this version has, as long as
// the table of approvers has no entry for a kind that is stored.
func TestAProposalOfAnUnknownKindIsShownAndNeverApplied(t *testing.T) {
	useFolderHost(t)
	env := &sourceChangesEnv{kind: "future-kind"}
	startSourceChangesEnv(t, env, control.SourceChangesCommit)
	code, stdout, stderr := run(t, "proposal", "show", approveID, "--output", "json")
	if code != 0 || !strings.Contains(stdout, "future-kind") {
		t.Fatalf("show: code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	code, _, stderr = approveSourceChangesReviewed(t)
	if code == 0 || !strings.Contains(stderr, "cannot apply a proposal of the kind future-kind") ||
		strings.Contains(env.history(), "approve") || len(env.commits) != 0 {
		t.Fatalf("approve: code %d, order %q, stderr %q", code, env.history(), stderr)
	}
	for kind := range proposalApprovers {
		if kind == "future-kind" {
			t.Fatal("the unknown kind has an approver")
		}
	}
	if _, ok := proposalApprovers[control.ProposalKindSourceChanges]; !ok {
		t.Fatal("source-changes has no approver")
	}
}

func TestSourceChangesProposalShowHasPathsAndHashesOnly(t *testing.T) {
	useFolderHost(t)
	env := &sourceChangesEnv{}
	startSourceChangesEnv(t, env, control.SourceChangesCommit)
	code, stdout, stderr := run(t, "proposal", "show", approveID)
	if code != 0 || !strings.Contains(stdout, "web/.env") || strings.Contains(stdout+stderr, "\x1b") {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}
