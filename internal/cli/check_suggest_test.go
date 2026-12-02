package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const suggestCompose = "services:\n  app:\n    image: nextcloud:${NC_VERSION}\n    ports: ['8080:80']\n"

func TestCheckShowsAHintThatIsNoFinding(t *testing.T) {
	e := bindWithFiles(t, map[string]string{"demo-stack/compose.yaml": suggestCompose, "demo-stack/.env": "NC_VERSION=29.0.1\n"})
	e.git.NotIgnored = false
	code, stdout, stderr := run(t, "stack", "check", "demo-stack", "--output", "json")
	if code != 0 || stderr != "" {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	var res control.StacksCheckResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatal(err)
	}
	var hint *control.CheckFinding
	for i, f := range res.Stacks[0].Findings {
		if f.Rule == "no-content-check" {
			hint = &res.Stacks[0].Findings[i]
		}
	}
	if hint == nil || hint.Severity != "hint" || res.Errors != 0 || res.Warnings != 0 {
		t.Fatalf("result = %+v", res)
	}
}

func TestCheckSuggestPrintsTheProposal(t *testing.T) {
	bindWithFiles(t, map[string]string{"demo-stack/compose.yaml": suggestCompose, "demo-stack/.env": "NC_VERSION=29.0.1\n"})
	code, stdout, stderr := run(t, "stack", "check", "--suggest", "demo-stack")
	if code != 0 || stderr != "" {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	for _, want := range []string{"app", "80", "/status.php", `"maintenance":false`} {
		if !strings.Contains(stdout, want) {
			t.Errorf("output lacks %q:\n%s", want, stdout)
		}
	}
}

func TestCheckSuggestUsage(t *testing.T) {
	bindWithFiles(t, map[string]string{"demo-stack/compose.yaml": suggestCompose, "demo-stack/.env": "NC_VERSION=29.0.1\n"})
	for _, args := range [][]string{{"stack", "check", "--probe", "demo-stack"}, {"stack", "check", "--suggest"}, {"stack", "check", "--suggest", "a", "b"}} {
		if code, _, stderr := run(t, args...); code == 0 || !strings.Contains(stderr, "--") {
			t.Errorf("%v: code %d, stderr %q", args, code, stderr)
		}
	}
}
