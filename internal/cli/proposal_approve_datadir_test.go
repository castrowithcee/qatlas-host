package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func startDatadirEnv(t *testing.T, e *stackKindEnv, content control.ProposalStackDatadir) {
	t.Helper()
	e.kind, e.content = control.ProposalKindStackDatadir, content
	startFakeService(t, e.handlers(nil))
}

func TestStackDatadirApproveCreatesWithTheStoredOwnerAndModeAndDeploys(t *testing.T) {
	useFolderHost(t)
	f := newFakeDatadir(t, "99999:99999")
	useDatadir(t, f, 0)
	e := &stackKindEnv{}
	startDatadirEnv(t, e, control.ProposalStackDatadir{Stack: "demo", Owner: selfOwner(), Mode: "0755", Reason: "why"})
	useTerminalStdin(t, "y\n")
	code, stdout, stderr := run(t, "proposal", "approve", approveID, "--output", "json")
	if code != 0 {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if got, want := e.history(), "show,show,approve,result"; got != want {
		t.Fatalf("order %q, want %q", got, want)
	}
	if fi, err := os.Stat(filepath.Join(f.dir, "data", "db")); err != nil || fi.Mode().Perm() != 0o755 {
		t.Fatalf("%v %v", fi, err)
	}
	if len(f.deployed) != 1 || !e.result.Applied {
		t.Fatalf("deployed %v, result %+v", f.deployed, e.result)
	}
	for _, want := range []string{"data/db", "logs", "owner:    " + selfOwner(), "0755", "never changed", "a run of the stack starts", "why"} {
		if !strings.Contains(stderr, want) {
			t.Fatalf("stderr lacks %q: %s", want, stderr)
		}
	}
	if !strings.Contains(stdout, `"created"`) || !strings.Contains(stdout, `"proposal"`) {
		t.Fatalf("stdout %q", stdout)
	}
}

func TestStackDatadirApproveWithoutOwnerTakesTheOneOfTheFinding(t *testing.T) {
	useFolderHost(t)
	f := newFakeDatadir(t, selfOwner())
	useDatadir(t, f, 0)
	e := &stackKindEnv{}
	startDatadirEnv(t, e, control.ProposalStackDatadir{Stack: "demo", Mode: "0750"})
	useTerminalStdin(t, "y\n")
	if code, _, stderr := run(t, "proposal", "approve", approveID); code != 0 || !strings.Contains(stderr, "owner:    "+selfOwner()) {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}

	f = newFakeDatadir(t, "")
	useDatadir(t, f, 0)
	e = &stackKindEnv{}
	startDatadirEnv(t, e, control.ProposalStackDatadir{Stack: "demo", Mode: "0750"})
	useTerminalStdin(t, "y\n")
	code, _, stderr := run(t, "proposal", "approve", approveID)
	if code == 0 || !strings.Contains(stderr, "no single owner") || strings.Contains(e.history(), "approve") || len(f.deployed) != 0 {
		t.Fatalf("no owner: code %d, order %q, stderr %q", code, e.history(), stderr)
	}
}

func TestStackDatadirApproveRefusesGoneStackNoFindingChangedProposalAndAgent(t *testing.T) {
	for name, f := range map[string]*fakeDatadir{
		"gone stack": {known: false},
		"no finding": {known: true, dir: t.TempDir()},
	} {
		useFolderHost(t)
		useDatadir(t, f, 0)
		e := &stackKindEnv{}
		startDatadirEnv(t, e, control.ProposalStackDatadir{Stack: "demo", Owner: selfOwner(), Mode: "0750"})
		useTerminalStdin(t, "y\n")
		code, _, stderr := run(t, "proposal", "approve", approveID)
		if code == 0 || !strings.Contains(stderr, "nothing was applied") || strings.Contains(e.history(), "approve") {
			t.Fatalf("%s: code %d, order %q, stderr %q", name, code, e.history(), stderr)
		}
	}

	useFolderHost(t)
	f := newFakeDatadir(t, selfOwner())
	useDatadir(t, f, 0)
	e := &stackKindEnv{fingerprint: func(n int) string { return map[bool]string{true: "fp-one", false: "fp-two"}[n == 1] }}
	startDatadirEnv(t, e, control.ProposalStackDatadir{Stack: "demo", Owner: selfOwner(), Mode: "0750"})
	useTerminalStdin(t, "y\n")
	if code, _, stderr := run(t, "proposal", "approve", approveID); code == 0 || !strings.Contains(stderr, "changed since it was shown") ||
		strings.Contains(e.history(), "approve") {
		t.Fatalf("changed: code %d, order %q, stderr %q", code, e.history(), stderr)
	}
	if entries, _ := os.ReadDir(f.dir); len(entries) != 0 || len(f.deployed) != 0 {
		t.Fatalf("created %v, deployed %v", entries, f.deployed)
	}

	before := e.history()
	useTerminalStdin(t, "y\n")
	if code, _, _ := run(t, "proposal", "approve", approveID, "--agent"); code == 0 || e.history() != before {
		t.Fatalf("agent: code %d, order %q", code, e.history())
	}
}

func TestStackDatadirApproveRefusesAnUnreadableMode(t *testing.T) {
	useFolderHost(t)
	f := newFakeDatadir(t, selfOwner())
	useDatadir(t, f, 0)
	e := &stackKindEnv{}
	startDatadirEnv(t, e, control.ProposalStackDatadir{Stack: "demo", Mode: "4755"})
	useTerminalStdin(t, "y\n")
	code, _, stderr := run(t, "proposal", "approve", approveID)
	if code == 0 || !strings.Contains(stderr, "cannot be read") || strings.Contains(e.history(), "approve") {
		t.Fatalf("code %d, order %q, stderr %q", code, e.history(), stderr)
	}
}
