package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestSourceMergeRemotePreviewsWithoutFlagsAndMergesWithBoth(t *testing.T) {
	var seen []json.RawMessage
	startFakeService(t, withStatus(fakeHandlers{
		control.SourceMergeRemoteCommand: func(raw json.RawMessage) any {
			seen = append(seen, raw)
			var a control.SourceMergeRemoteArgs
			_ = json.Unmarshal(raw, &a)
			res := control.SourceMergeRemoteResult{Path: a.Path, Head: followHeadID, Remote: followRemoteID,
				Commits:  []control.SourceFollowCommit{{ID: followHeadID, Author: "Ada", Subject: "local deploy commit"}},
				Redeploy: []string{"web"}}
			if a.Head != "" {
				res.Merged, res.Commit = true, strings.Repeat("c", 40)
			}
			return res
		},
	}, []string{"/srv/stacks"}, "web"))

	code, stdout, stderr := run(t, "source", "merge-remote", "/srv/stacks")
	if code != 0 || string(seen[0]) != `{"path":"/srv/stacks"}` || !strings.Contains(stdout, "local deploy commit") || !strings.Contains(stdout, "MERGED") ||
		!strings.Contains(stderr, "Nothing was changed") || !strings.Contains(stderr, "merge-remote /srv/stacks --head "+followHeadID+" --remote "+followRemoteID) {
		t.Fatalf("preview: code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	code, stdout, stderr = run(t, "source", "merge-remote", "/srv/stacks", "--head", followHeadID, "--remote", followRemoteID, "--output", "json")
	var res control.SourceMergeRemoteResult
	if err := json.Unmarshal([]byte(stdout), &res); code != 0 || err != nil || !res.Merged || res.Commit != strings.Repeat("c", 40) {
		t.Fatalf("merge: code %d, stdout %q, stderr %q, err %v", code, stdout, stderr, err)
	}
	for name, args := range map[string][]string{"head alone": {"--head", followHeadID}, "short commit": {"--head", "abc", "--remote", followRemoteID}} {
		if code, _, stderr := run(t, append([]string{"source", "merge-remote", "/srv/stacks"}, args...)...); code != 2 || len(seen) != 2 {
			t.Errorf("%s: code %d, stderr %q, calls %d", name, code, stderr, len(seen))
		}
	}
}
