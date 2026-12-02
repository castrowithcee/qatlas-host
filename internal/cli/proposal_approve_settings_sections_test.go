package cli

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// sectionsContent proposes only the check section, with the stand of the stack's settings at submission.
func sectionsContent(t *testing.T, at *control.StackSettings) control.ProposalStackSettings {
	t.Helper()
	off := false
	c := control.ProposalStackSettings{Stack: "web", Settings: control.StackSettings{Version: 1,
		Check: &control.StackCheckSettings{Containers: &off}}}
	base, err := c.SectionBase(at)
	if err != nil {
		t.Fatal(err)
	}
	c.Base = base
	return c
}

func approveSections(t *testing.T, env *settingsEnv) (int, string) {
	t.Helper()
	useFolderHost(t)
	startSettingsEnv(t, env)
	useTerminalStdin(t, "y\n")
	code, _, stderr := run(t, "proposal", "approve", approveID)
	return code, stderr
}

func TestSectionProposalChangesOnlyItsSectionAndKeepsTheOthers(t *testing.T) {
	at := &control.StackSettings{Version: 1, Update: &control.StackUpdateSettings{Mode: "manual"}}
	// The update section changed after submission, but the proposal names only check.
	now := &control.StackSettings{Version: 1, Update: &control.StackUpdateSettings{Mode: "automatic"}}
	env := &settingsEnv{content: sectionsContent(t, at), current: func(int) *control.StackSettings { return now }}
	code, stderr := approveSections(t, env)
	if code != 0 || !env.result.Applied {
		t.Fatalf("code %d, result %+v, stderr %q", code, env.result, stderr)
	}
	if env.set.Settings.Update == nil || env.set.Settings.Update.Mode != "automatic" || env.set.Settings.Check == nil {
		t.Fatalf("set %+v", env.set.Settings)
	}
	if strings.Contains(stderr, "update.mode") || !strings.Contains(stderr, "check.containers") {
		t.Fatalf("the effect names more than the proposed section:\n%s", stderr)
	}
}

func TestSectionProposalIsRefusedForGoodWhenItsSectionChangedSinceSubmission(t *testing.T) {
	at := &control.StackSettings{Version: 1, Check: &control.StackCheckSettings{}}
	now := &control.StackSettings{Version: 1, Check: &control.StackCheckSettings{HTTP: &control.StackHTTPSettings{URL: "http://web.example.test/"}}}
	env := &settingsEnv{content: sectionsContent(t, at), current: func(int) *control.StackSettings { return now }}
	code, stderr := approveSections(t, env)
	if code == 0 || !strings.Contains(stderr, "section check changed since the proposal was submitted") ||
		strings.Contains(env.history(), "set") || env.result.Applied || env.result.Retry || !strings.Contains(env.result.Message, "check") {
		t.Fatalf("code %d, order %q, result %+v, stderr %q", code, env.history(), env.result, stderr)
	}
}
