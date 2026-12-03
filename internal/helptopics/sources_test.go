package helptopics

import (
	"strings"
	"testing"
)

func TestSourcesTopicNamesTheGitCheckAndNoLongerAdvisesGroupAccess(t *testing.T) {
	for _, want := range []string{"git-unsafe", "source secure", "only for root"} {
		if !strings.Contains(sourcesTopic, want) {
			t.Errorf("the sources topic lacks %q", want)
		}
	}
	for _, gone := range []string{"safe.directory", "umask 002", "usermod", "sudo -u qhost-deploy"} {
		if strings.Contains(sourcesTopic, gone) {
			t.Errorf("the sources topic still names %q", gone)
		}
	}
}

// pendingTwoLevels lists the topics that do not carry a short form and a complete text yet. It shrinks to empty
// and is then removed together with its use below.
var pendingTwoLevels = map[string]bool{"notifications": true}

func TestEveryTopicHasAShortFormThatPointsToTheManpage(t *testing.T) {
	for _, topic := range All() {
		if pendingTwoLevels[topic.Name] {
			if topic.Full != "" {
				t.Errorf("topic %q has a complete text and is no longer pending", topic.Name)
			}
			continue
		}
		// A complete text that already fits may be repeated by the short form with its example and reference.
		if topic.Full == "" || (strings.Count(topic.Full, "\n")+1 > 24 && len(topic.Text) >= len(topic.Full)) {
			t.Errorf("topic %q: the short form (%d bytes) must be shorter than the complete text (%d bytes)", topic.Name, len(topic.Text), len(topic.Full))
		}
		if n := strings.Count(topic.Text, "\n") + 1; n > 24 {
			t.Errorf("topic %q: the short form has %d lines, at most 24", topic.Name, n)
		}
		if !strings.Contains(topic.Text, "The complete text is in the manual: man qhost.") {
			t.Errorf("topic %q: the short form does not point to the manpage", topic.Name)
		}
		if !strings.Contains(topic.Text, "Example") {
			t.Errorf("topic %q: the short form has no example", topic.Name)
		}
	}
}

func TestSourcesTopicCarriesBothForms(t *testing.T) {
	for _, topic := range All() {
		if topic.Name == "sources" && (topic.Full != sourcesTopic || topic.Text != sourcesShort) {
			t.Error("the sources topic does not carry both forms")
		}
	}
}
