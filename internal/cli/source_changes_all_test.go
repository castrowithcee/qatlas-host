package cli

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func allChangesHandlers(path string, groups ...control.SourceChangeGroup) fakeHandlers {
	return fakeHandlers{control.SourceChangesAllCommand: func(json.RawMessage) any {
		return control.SourceChangesAllResult{Folders: []control.SourceFolderChanges{{ID: "stacks", Path: path, Head: exampleHead, Groups: groups}}}
	}}
}

func TestSourceChangesWithoutAFolderListsTheStacksOfEveryEngine(t *testing.T) {
	d := useFolderHost(t)
	eps := engineHost(t, d, "alice")
	startFakeService(t, allChangesHandlers("/srv/stacks",
		control.SourceChangeGroup{Stacks: []string{"api", "web"}, Ready: true, Files: []control.SourceChange{{Path: "web/.env", Kind: "modified", Stack: "web"}}},
		control.SourceChangeGroup{Stacks: []string{}, Ready: true, Files: []control.SourceChange{{Path: "README.md", Kind: "new"}}}))
	serveFake(t, eps["alice"], allChangesHandlers("/home/alice/stacks", control.SourceChangeGroup{Stacks: []string{"demo"},
		Reason: control.ChangesHeldRun, Detail: "the stack demo has an active run", Files: []control.SourceChange{{Path: "demo/.env", Kind: "modified", Stack: "demo"}}}))

	code, stdout, stderr := run(t, "source", "changes", "--output", "json")
	var res struct{ Folders []engineFolderChanges }
	if err := json.Unmarshal([]byte(stdout), &res); code != 0 || err != nil {
		t.Fatalf("code %d, stdout %q, stderr %q, err %v", code, stdout, stderr, err)
	}
	var got []string
	for _, f := range res.Folders {
		for _, g := range f.Groups {
			got = append(got, strings.Join([]string{f.Engine, f.Path, f.Head, strings.Join(g.Stacks, "+"), g.Reason}, " "))
		}
	}
	want := []string{"system /srv/stacks " + exampleHead + " api+web ", "system /srv/stacks " + exampleHead + "  ",
		"rootless:alice /home/alice/stacks " + exampleHead + " demo run-active"}
	if !slices.Equal(got, want) {
		t.Fatalf("groups = %q, want %q", got, want)
	}

	code, stdout, _ = run(t, "source", "changes")
	for _, want := range []string{"/srv/stacks", "api, web", "README.md", "the stack demo has an active run"} {
		if code != 0 || !strings.Contains(stdout, want) {
			t.Errorf("code %d, %q is missing in %q", code, want, stdout)
		}
	}
	if code, stdout, stderr := run(t, "source", "changes", "--engine", "rootless:alice"); code != 0 || strings.Contains(stdout, "/srv/stacks") || !strings.Contains(stdout, "demo/.env") {
		t.Errorf("--engine: code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}
