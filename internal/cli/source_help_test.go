package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
)

// Short help is at most this many lines and this wide, so that a reader sees all of it on one screen.
const (
	shortHelpLines = 30
	shortHelpWidth = 80
)

func sourceCommands(t *testing.T) []*cobra.Command {
	t.Helper()
	root, _, _, err := newRoot()
	if err != nil {
		t.Fatal(err)
	}
	group, _, err := root.Find([]string{"source"})
	if err != nil {
		t.Fatal(err)
	}
	return group.Commands()
}

func TestEverySourceCommandHasAShortHelpAndTheCompleteTextInTheAnnotation(t *testing.T) {
	for _, c := range sourceCommands(t) {
		full := c.Annotations[cobracli.FullHelpAnnotation]
		if full == "" || len(c.Long) >= len(full) {
			t.Errorf("source %s: short help (%d bytes) must be shorter than the full text (%d bytes)", c.Name(), len(c.Long), len(full))
		}
		lines := strings.Split(c.Long, "\n")
		if len(lines) > shortHelpLines {
			t.Errorf("source %s: short help has %d lines, at most %d", c.Name(), len(lines), shortHelpLines)
		}
		for _, l := range lines {
			if len(l) > shortHelpWidth {
				t.Errorf("source %s: short help line is %d wide, at most %d: %q", c.Name(), len(l), shortHelpWidth, l)
			}
		}
		if want := "man qhost-source-" + c.Name(); !strings.Contains(c.Long, want) {
			t.Errorf("source %s: short help lacks %q", c.Name(), want)
		}
		if !strings.Contains(c.Long, "\nExample") {
			t.Errorf("source %s: short help has no example", c.Name())
		}
	}
}

func TestHelpShowsTheShortFormAndAgentAndManpageTheCompleteText(t *testing.T) {
	_, short, _ := run(t, "source", "move", "--help")
	if strings.Contains(short, "rollback-incomplete") || !strings.Contains(short, "man qhost-source-move") {
		t.Errorf("--help is not the short form:\n%s", short)
	}
	_, agent, _ := run(t, "source", "move", "--help", "--agent")
	if !strings.Contains(agent, "rollback-incomplete") {
		t.Errorf("--agent lacks the complete text:\n%s", agent)
	}
	_, topicShort, _ := run(t, "help", "sources")
	_, topicAgent, _ := run(t, "help", "sources", "--agent")
	if strings.Contains(topicShort, "Earlier installations") || !strings.Contains(topicShort, "man qhost") ||
		!strings.Contains(topicAgent, "Earlier installations") {
		t.Errorf("the sources topic is not short for people and complete for agents")
	}

	dir := t.TempDir()
	if code, _, stderr := run(t, "manpage", "--dir", dir); code != 0 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	for file, want := range map[string]string{"qhost-source-move.1": "rollback-incomplete", "qhost.1": "Earlier installations"} {
		page, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil || !strings.Contains(string(page), want) {
			t.Errorf("%s lacks the complete text (%q): %v", file, want, err)
		}
	}
	for _, c := range sourceCommands(t) {
		page, err := os.ReadFile(filepath.Join(dir, "qhost-source-"+c.Name()+".1"))
		if err != nil || strings.Contains(string(page), "The complete text is in the manual") {
			t.Errorf("manpage of source %s holds the short form: %v", c.Name(), err)
		}
	}
}
