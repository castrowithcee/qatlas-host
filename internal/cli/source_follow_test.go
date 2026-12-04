package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

var (
	followHeadID   = strings.Repeat("a", 40)
	followRemoteID = strings.Repeat("b", 40)
)

func followHandlers(seen *[]json.RawMessage) fakeHandlers {
	return fakeHandlers{
		control.SourceFollowRemoteCommand: func(raw json.RawMessage) any {
			*seen = append(*seen, raw)
			var a control.SourceFollowRemoteArgs
			_ = json.Unmarshal(raw, &a)
			res := control.SourceFollowRemoteResult{Path: a.Path, Head: followHeadID, Remote: followRemoteID,
				Commits:  []control.SourceFollowCommit{{ID: followHeadID, Author: "Ada", Subject: "local deploy commit"}},
				Redeploy: []string{"web"}}
			if a.Head != "" {
				res.Followed, res.Ref = true, "refs/qhost/kept/20260102T030405Z"
			}
			return res
		},
		control.SourceFollowUndoCommand: func(raw json.RawMessage) any {
			*seen = append(*seen, raw)
			var a control.SourceFollowUndoArgs
			_ = json.Unmarshal(raw, &a)
			return control.SourceFollowUndoResult{Path: a.Path, Ref: a.Ref}
		},
		control.SourceLogCommand: func(json.RawMessage) any {
			return control.SourceLogResult{Path: "/srv/stacks", Kept: []control.SourceKeptRef{
				{Ref: "refs/qhost/kept/20260102T030405Z", Commit: followHeadID, Date: "2026-01-02T03:04:05Z", Subject: "local deploy commit"}}}
		},
	}
}

func TestSourceFollowRemotePreviewsWithoutFlagsAndFollowsWithBoth(t *testing.T) {
	var seen []json.RawMessage
	startFakeService(t, withStatus(followHandlers(&seen), []string{"/srv/stacks"}, "web"))

	code, stdout, stderr := run(t, "source", "follow-remote", "/srv/stacks")
	if code != 0 || string(seen[0]) != `{"path":"/srv/stacks"}` || !strings.Contains(stdout, "local deploy commit") || !strings.Contains(stdout, "web") ||
		!strings.Contains(stderr, "Nothing was changed") || !strings.Contains(stderr, "--head "+followHeadID+" --remote "+followRemoteID) {
		t.Fatalf("preview: code %d, stdout %q, stderr %q, arguments %s", code, stdout, stderr, seen[0])
	}

	code, stdout, stderr = run(t, "source", "follow-remote", "/srv/stacks", "--head", followHeadID, "--remote", followRemoteID, "--output", "json")
	var res control.SourceFollowRemoteResult
	if err := json.Unmarshal([]byte(stdout), &res); code != 0 || err != nil || !res.Followed || res.Ref != "refs/qhost/kept/20260102T030405Z" || len(res.Commits) != 1 {
		t.Fatalf("follow: code %d, stdout %q, stderr %q, err %v", code, stdout, stderr, err)
	}
	if want := `{"path":"/srv/stacks","head":"` + followHeadID + `","remote":"` + followRemoteID + `"}`; string(seen[1]) != want {
		t.Fatalf("follow arguments = %s", seen[1])
	}
}

func TestSourceFollowRemoteUndoAndFlagErrors(t *testing.T) {
	var seen []json.RawMessage
	startFakeService(t, withStatus(followHandlers(&seen), []string{"/srv/stacks"}, "web"))

	code, stdout, stderr := run(t, "source", "follow-remote", "/srv/stacks", "--undo", "refs/qhost/kept/20260102T030405Z", "--head", followRemoteID)
	if want := `{"path":"/srv/stacks","ref":"refs/qhost/kept/20260102T030405Z","head":"` + followRemoteID + `"}`; code != 0 || string(seen[0]) != want ||
		!strings.Contains(stdout, "refs/qhost/kept/20260102T030405Z") {
		t.Fatalf("undo: code %d, stdout %q, stderr %q, arguments %s", code, stdout, stderr, seen)
	}
	for name, args := range map[string][]string{
		"head alone":        {"--head", followHeadID},
		"remote alone":      {"--remote", followRemoteID},
		"short commit":      {"--head", "abc123", "--remote", followRemoteID},
		"undo without head": {"--undo", "refs/qhost/kept/x"},
		"undo with remote":  {"--undo", "refs/qhost/kept/x", "--head", followHeadID, "--remote", followRemoteID},
	} {
		if code, _, stderr := run(t, append([]string{"source", "follow-remote", "/srv/stacks"}, args...)...); code != 2 || len(seen) != 1 {
			t.Errorf("%s: code %d, stderr %q, calls %d", name, code, stderr, len(seen))
		}
	}
}

func TestSourceLogListsTheKeptRefs(t *testing.T) {
	var seen []json.RawMessage
	startFakeService(t, withStatus(followHandlers(&seen), []string{"/srv/stacks"}, "web"))

	code, stdout, stderr := run(t, "source", "log", "/srv/stacks")
	if code != 0 || !strings.Contains(stdout, "refs/qhost/kept/20260102T030405Z") || !strings.Contains(stdout, "aaaaaaaaaaaa") {
		t.Fatalf("log: code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	code, stdout, _ = run(t, "source", "log", "/srv/stacks", "--output", "json")
	var res control.SourceLogResult
	if err := json.Unmarshal([]byte(stdout), &res); code != 0 || err != nil || len(res.Kept) != 1 {
		t.Fatalf("json: code %d, stdout %q, err %v", code, stdout, err)
	}
}
