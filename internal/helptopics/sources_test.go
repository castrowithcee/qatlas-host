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

func TestSourcesShortFormIsShortAndPointsToTheManpage(t *testing.T) {
	if n := strings.Count(sourcesShort, "\n") + 1; n > 24 {
		t.Errorf("the short sources topic has %d lines, at most 24", n)
	}
	if !strings.Contains(sourcesShort, "man qhost") {
		t.Error("the short sources topic does not point to the manpage")
	}
	for _, topic := range All() {
		if topic.Name == "sources" && (topic.Full != sourcesTopic || topic.Text != sourcesShort) {
			t.Error("the sources topic does not carry both forms")
		}
	}
}
