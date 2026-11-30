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
