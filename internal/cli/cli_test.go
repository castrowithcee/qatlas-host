package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func run(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	if rootlessDefault != nil && len(args) > 1 && args[0] == "source" && (args[1] == "add" || args[1] == "inspect") {
		args = append(slices.Clone(args), "--engine", "rootless:alice")
	}
	code = Run(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestNoArgumentsShowsHelp(t *testing.T) {
	code, stdout, _ := run(t)
	if code != 0 || !strings.Contains(stdout, "Usage:") || !strings.Contains(stdout, "run") {
		t.Fatalf("code %d, stdout %q", code, stdout)
	}
}

func TestVersionJSON(t *testing.T) {
	code, stdout, stderr := run(t, "version", "--output", "json")
	if code != 0 || stderr != "" {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("invalid JSON %q: %v", stdout, err)
	}
	if got["version"] != version {
		t.Fatalf("version = %v, want %s", got["version"], version)
	}
}

func TestVersionTable(t *testing.T) {
	code, stdout, _ := run(t, "version")
	if code != 0 || !strings.Contains(stdout, version) {
		t.Fatalf("code %d, stdout %q", code, stdout)
	}
}

func TestUnknownCommandIsUsageError(t *testing.T) {
	if code, _, _ := run(t, "nonsense"); code != 2 {
		t.Fatalf("code %d, want 2", code)
	}
}

func TestHelpTopic(t *testing.T) {
	code, stdout, _ := run(t, "help", "qhost")
	if code != 0 || !strings.Contains(stdout, "Docker stacks") {
		t.Fatalf("code %d, stdout %q", code, stdout)
	}
}

// The manpages of a release are written by the program of a host, so they describe the user installation too.
func TestManpagesDescribeBothInstallations(t *testing.T) {
	dir := t.TempDir()
	if code, _, stderr := run(t, "manpage", "--dir", dir); code != 0 {
		t.Fatalf("manpage = %d, %s", code, stderr)
	}
	for page, wants := range map[string][]string{
		"qhost-update.1":    {"sudo qhost", "install-user.sh", "without root"},
		"qhost-uninstall.1": {"needs root", "install-user.sh", "--delete-vault"},
		"qhost-control.1":   {"without root"},
	} {
		body, err := os.ReadFile(filepath.Join(dir, page))
		if err != nil {
			t.Fatal(err)
		}
		// Roff escapes hyphens.
		text := strings.ReplaceAll(string(body), `\-`, "-")
		for _, want := range wants {
			if !strings.Contains(text, want) {
				t.Errorf("%s lacks %q", page, want)
			}
		}
	}
}

func TestManpage(t *testing.T) {
	dir := t.TempDir()
	if code, _, stderr := run(t, "manpage", "--dir", dir); code != 0 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	page, err := os.ReadFile(filepath.Join(dir, "qhost.1"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(page), "qhost") || !strings.Contains(string(page), "HELP TOPICS") {
		t.Fatalf("unexpected manpage:\n%s", page)
	}
	if code, _, _ := run(t, "manpage"); code != 2 {
		t.Fatalf("manpage without --dir: code %d, want 2", code)
	}
}

func TestCommandTree(t *testing.T) {
	stackCommands := []string{"admit", "backup", "cancel", "changelog", "check", "datadir", "deploy", "export", "handover", "held", "import", "limits", "list", "log", "move-check", "network", "pause", "pin", "promote", "remove", "restart", "resume", "rollback", "runs",
		"secret", "settings", "size", "start", "stop", "unpause", "unpin", "update", "updates"}
	root, _, _, err := newRoot()
	if err != nil {
		t.Fatal(err)
	}
	// Help topics are registered by the kit as commands without an action; they are not part of the surface.
	var top []string
	for _, c := range root.Commands() {
		if c.Runnable() || c.HasSubCommands() {
			top = append(top, c.Name())
		}
	}
	slices.Sort(top)
	want := []string{"agent-guide", "area", "audit", "backup", "break-in-reaction", "container", "control", "credential", "deploy-service", "diagnose", "doctor", "file-check", "grant", "heavy", "hook", "hook-service", "host", "key", "logs", "manpage", "mcp", "network", "notify", "profile", "program-check", "proposal", "repo", "root-helper", "route", "run", "schedule", "security", "service", "setup", "software", "source", "stack", "station-runner", "status", "storage", "tui", "uninstall", "update", "vault", "version", "vpn", "window"}
	// Cobra adds help and completion itself; they are not part of the qhost surface.
	var got []string
	for _, n := range top {
		if n != "completion" && n != "help" {
			got = append(got, n)
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("top level commands = %v, want %v", got, want)
	}
	var stack, proposal *cobra.Command
	for _, c := range root.Commands() {
		switch c.Name() {
		case "stack":
			stack = c
		case "proposal":
			proposal = c
		}
	}
	var proposalSub []string
	for _, c := range proposal.Commands() {
		proposalSub = append(proposalSub, c.Name())
	}
	slices.Sort(proposalSub)
	if want := []string{"approve", "commands", "list", "reject", "run", "show", "submit", "withdraw"}; !slices.Equal(proposalSub, want) {
		t.Fatalf("proposal commands = %v, want %v", proposalSub, want)
	}
	var commandsSub []string
	for _, c := range proposal.Commands() {
		if c.Name() == "commands" {
			for _, s := range c.Commands() {
				commandsSub = append(commandsSub, s.Name())
			}
		}
	}
	slices.Sort(commandsSub)
	if want := []string{"disable", "enable", "status"}; !slices.Equal(commandsSub, want) {
		t.Fatalf("proposal commands subcommands = %v, want %v", commandsSub, want)
	}
	var sub []string
	for _, c := range stack.Commands() {
		sub = append(sub, c.Name())
	}
	slices.Sort(sub)
	if !slices.Equal(sub, stackCommands) {
		t.Fatalf("stack commands = %v, want %v", sub, stackCommands)
	}
}
