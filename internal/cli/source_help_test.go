package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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
}
