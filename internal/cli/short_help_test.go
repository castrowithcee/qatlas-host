package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/helptopics"
)

// Short help is at most this many lines and this wide, so that a reader sees all of it on one screen.
const (
	shortHelpLines = 30
	shortHelpWidth = 80
)

// pendingShortHelp lists the commands, by path without the program name, that do not carry a short form yet. It
// shrinks to empty and is then removed together with its use below.
var pendingShortHelp = pathSet("hook", "hook add", "hook list", "hook remove", "hook-service", "hook-service setup",
	"host", "host apply", "host file", "host journal", "host undo", "host usage", "host usage-history",
	"host usage-history-settings", "key", "key generate", "key set", "key show", "notify", "notify add", "notify list",
	"notify remove", "notify test", "proposal", "proposal approve", "proposal commands", "proposal list",
	"proposal reject", "proposal run", "proposal show", "proposal submit", "proposal withdraw", "repo", "repo fetch",
	"repo probe", "repo set", "run", "service", "service log", "stack", "stack datadir", "stack list", "stack promote",
	"stack restart", "stack rollback", "stack secret", "stack secret delete", "stack secret list", "stack secret set",
	"stack settings", "stack settings remove", "stack settings set", "stack size", "stack start", "stack stop",
	"stack update", "stack updates", "status", "tui", "uninstall", "update", "update status", "window", "window reset",
	"window set", "window show")

func pathSet(paths ...string) map[string]bool {
	set := map[string]bool{}
	for _, p := range paths {
		set[p] = true
	}
	return set
}

// documentedCommands returns the commands that have a manpage and a Long, with their path without the program name.
func documentedCommands(t *testing.T) map[string]*cobra.Command {
	t.Helper()
	root, _, _, err := newRoot()
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]*cobra.Command{}
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		if c.IsAvailableCommand() && c.Long != "" {
			found[strings.TrimSpace(strings.TrimPrefix(c.CommandPath(), root.Name()))] = c
		}
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(root)
	return found
}

func TestEveryCommandWithALongTextHasAShortFormAndTheCompleteTextInTheAnnotation(t *testing.T) {
	for key, c := range documentedCommands(t) {
		full := c.Annotations[cobracli.FullHelpAnnotation]
		if pendingShortHelp[key] {
			if full != "" {
				t.Errorf("%q has a short form and is no longer pending", key)
			}
			continue
		}
		if full == "" {
			t.Errorf("%q has no complete text in the annotation", key)
			continue
		}
		lines := strings.Split(c.Long, "\n")
		if len(lines) > shortHelpLines {
			t.Errorf("%q: short help has %d lines, at most %d", key, len(lines), shortHelpLines)
		}
		for _, l := range lines {
			if len(l) > shortHelpWidth {
				t.Errorf("%q: short help line is %d wide, at most %d: %q", key, len(l), shortHelpWidth, l)
			}
		}
		// A full text that already fits may be repeated by the short form with its example and reference.
		if strings.Count(helptopics.Wrap(full, shortHelpWidth), "\n")+1 > shortHelpLines && len(c.Long) >= len(full) {
			t.Errorf("%q: short help (%d bytes) must be shorter than the complete text (%d bytes)", key, len(c.Long), len(full))
		}
		if want := "man " + strings.ReplaceAll(c.CommandPath(), " ", "-"); !strings.Contains(c.Long, want) {
			t.Errorf("%q: short help lacks %q", key, want)
		}
		if !strings.Contains(c.Long, "\nExample") {
			t.Errorf("%q: short help has no example", key)
		}
	}
}

func TestHelpIsShortAndAgentAndManpageHoldTheCompleteTextOfEveryCommand(t *testing.T) {
	dir := t.TempDir()
	if code, _, stderr := run(t, "manpage", "--dir", dir); code != 0 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	for key, c := range documentedCommands(t) {
		full := c.Annotations[cobracli.FullHelpAnnotation]
		if pendingShortHelp[key] {
			continue
		}
		args := strings.Fields(key)
		_, short, _ := run(t, append(args, "--help")...)
		_, agent, _ := run(t, append(args, "--help", "--agent")...)
		page, err := os.ReadFile(filepath.Join(dir, strings.ReplaceAll(c.CommandPath(), " ", "-")+".1"))
		if err != nil {
			t.Errorf("%q: no manpage: %v", key, err)
			continue
		}
		probe := tailProbe(full)
		flat := func(s string) string { return strings.Join(strings.Fields(s), " ") }
		if !strings.Contains(flat(agent), probe) || !strings.Contains(flat(string(page)), probe) {
			t.Errorf("%q: --agent or the manpage lacks the complete text (%q)", key, probe)
		}
		if strings.Contains(string(page), "The complete text is in the manual") {
			t.Errorf("%q: the manpage holds the short form", key)
		}
		if !strings.Contains(short, "man "+strings.ReplaceAll(c.CommandPath(), " ", "-")) {
			t.Errorf("%q: --help is not the short form:\n%s", key, short)
		}
		if strings.Contains(flat(c.Long), probe) {
			continue // the short form repeats a full text that is short already
		}
		if strings.Contains(flat(short), probe) {
			t.Errorf("%q: --help shows the complete text (%q)", key, probe)
		}
	}
}
