package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// stillAtOldVersion reports whether a plain update still starts from the version the stack had before.
func stillAtOldVersion(t *testing.T) bool {
	t.Helper()
	code, out, _ := run(t, "stack", "update", "demo-stack", "--output", "json")
	return code == 0 && (strings.Contains(out, `"from": "1.2.3"`) || strings.Contains(out, `"from":"1.2.3"`))
}

func TestUpdateAboveCeilingWithoutTerminalNeedsYes(t *testing.T) {
	for _, extra := range [][]string{nil, {"--agent"}} {
		dep := &checkDeployer{}
		startUpdate(t, dep)
		useStdin(t, strings.NewReader(""))
		args := append([]string{"stack", "update", "demo-stack", "--version", "2.0.0"}, extra...)
		code, stdout, stderr := run(t, args...)
		if code == 0 || stdout != "" || !strings.Contains(stderr, "--yes") || !strings.Contains(stderr, "above the ceiling") ||
			!strings.Contains(stderr, "DEMO_APP_VERSION 1.2.3 -> 2.0.0") || !strings.Contains(stderr, "only proves that the containers run") ||
			!strings.Contains(stderr, "Release notes not read") {
			t.Fatalf("%v: code %d, stdout %q, stderr %q", extra, code, stdout, stderr)
		}
		if !stillAtOldVersion(t) {
			t.Fatalf("%v: a refused update moved the version", extra)
		}
	}
}

func TestUpdateAboveCeilingWithYesStarts(t *testing.T) {
	startUpdate(t, okDeployer{})
	useStdin(t, strings.NewReader(""))
	code, out, stderr := run(t, "stack", "update", "demo-stack", "--version", "2.0.0", "--yes", "--output", "json")
	if code != 0 || !strings.Contains(out, "2.0.0") || !strings.Contains(stderr, "above the ceiling") {
		t.Fatalf("code %d, out %q, stderr %q", code, out, stderr)
	}
}

func TestUpdateAboveCeilingAsksAtTerminal(t *testing.T) {
	startUpdate(t, okDeployer{})
	useTerminalStdin(t, "n\n")
	code, _, stderr := run(t, "stack", "update", "demo-stack", "--version", "2.0.0")
	if code == 0 || !strings.Contains(stderr, "Update demo-stack to 2.0.0? [y/N]") || !strings.Contains(stderr, "not confirmed") {
		t.Fatalf("declined: code %d, stderr %q", code, stderr)
	}
	if !stillAtOldVersion(t) {
		t.Fatal("a declined update moved the version")
	}
	useTerminalStdin(t, "y\n")
	if code, out, stderr := run(t, "stack", "update", "demo-stack", "--version", "2.0.0", "--output", "json"); code != 0 || !strings.Contains(out, "2.0.0") {
		t.Fatalf("confirmed: code %d, out %q, stderr %q", code, out, stderr)
	}
}

func TestUpdateWithinCeilingAsksNothing(t *testing.T) {
	startUpdate(t, okDeployer{})
	useTerminalStdin(t, "n\n")
	code, out, stderr := run(t, "stack", "update", "demo-stack", "--version", "1.3.0", "--output", "json")
	if code != 0 || !strings.Contains(out, "1.3.0") || strings.Contains(stderr, "[y/N]") {
		t.Fatalf("code %d, out %q, stderr %q", code, out, stderr)
	}
}

func TestCeilingJumpText(t *testing.T) {
	jump := aboveCeiling{stack: "demo-stack", variable: "DEMO_APP_VERSION", current: "1.2.3", target: "3.0.0", ceiling: "minor"}
	contains := "Welcome"
	jump.http = &control.StackHTTPSettings{URL: "http://localhost:8080/", Contains: contains}
	var b bytes.Buffer
	printCeilingJump(&b, jump, &control.ChangelogInfo{Link: "https://example.invalid/demo/releases", Releases: []control.ChangelogRelease{
		{Version: "v1.3.0", URL: "https://example.invalid/r/1.3.0", Excerpt: "excerpt only, read the full notes\nminor line"},
		{Version: "v2.0.0", URL: "https://example.invalid/r/2.0.0", Excerpt: "excerpt only, read the full notes\nBreaking: new required service \x1b[31mdb"},
	}})
	got := b.String()
	for _, want := range []string{`only proves that http://localhost:8080/ contains "Welcome"`, "not from qhost", "v2.0.0 https://example.invalid/r/2.0.0",
		"    Breaking: new required service", "excerpt only, read the full notes", "All release notes: https://example.invalid/demo/releases"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
	if strings.Contains(got, "1.3.0 https") || strings.Contains(got, "\x1b") {
		t.Errorf("a release within the ceiling or a control character is shown: %q", got)
	}

	b.Reset()
	printCeilingJump(&b, jump, &control.ChangelogInfo{Link: "https://example.invalid/demo/releases"})
	if got := b.String(); !strings.Contains(got, "Release notes not read") || !strings.Contains(got, "https://example.invalid/demo/releases") {
		t.Errorf("unread notes: %q", got)
	}
}
