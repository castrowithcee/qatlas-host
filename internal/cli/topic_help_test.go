package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/helptopics"
)

var plainWords = regexp.MustCompile(`[A-Za-z]+(?: [A-Za-z]+){3}`)

// tailProbe returns four plain words from the end of the complete text, which the short form cannot hold.
func tailProbe(full string) string {
	all := plainWords.FindAllString(strings.Join(strings.Fields(full), " "), -1)
	return all[len(all)-1]
}

func TestEveryTopicWithACompleteTextIsShortForPeopleAndCompleteForAgentsAndManpage(t *testing.T) {
	dir := t.TempDir()
	if code, _, stderr := run(t, "manpage", "--dir", dir); code != 0 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	page, err := os.ReadFile(filepath.Join(dir, "qhost.1"))
	if err != nil {
		t.Fatal(err)
	}
	manual := strings.Join(strings.Fields(string(page)), " ")
	for _, topic := range helptopics.All() {
		if topic.Full == "" {
			continue
		}
		probe := tailProbe(topic.Full)
		fits := strings.Count(topic.Full, "\n")+1 <= 24 // the short form may repeat a complete text that fits
		if !fits && strings.Contains(topic.Text, probe) {
			t.Fatalf("topic %q: the probe %q is in the short form", topic.Name, probe)
		}
		_, short, _ := run(t, "help", topic.Name)
		_, agent, _ := run(t, "help", topic.Name, "--agent")
		if (!fits && strings.Contains(strings.Join(strings.Fields(short), " "), probe)) || !strings.Contains(short, "man qhost") {
			t.Errorf("topic %q is not short for people", topic.Name)
		}
		if !strings.Contains(strings.Join(strings.Fields(agent), " "), probe) {
			t.Errorf("topic %q: --agent lacks the complete text (%q)", topic.Name, probe)
		}
		if !strings.Contains(manual, probe) {
			t.Errorf("topic %q: the manpage lacks the complete text (%q)", topic.Name, probe)
		}
	}
}
