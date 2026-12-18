package cli

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/channeltest"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// intoFixture is an importFixture whose deploy service has the source src-x at the folder source.
func intoFixture(t *testing.T, remote bool, conflicts ...control.StackMoveIssue) (f *importFixture, source string) {
	t.Helper()
	f = newImportFixture(t)
	source = filepath.Join(t.TempDir(), "stacks")
	f.handlers[control.SourceListCommand] = func(json.RawMessage) any {
		return control.SourceListResult{Sources: []control.SourceStatus{{ID: "src-x", Path: source}}}
	}
	f.handlers[control.StackImportCheckCommand] = func(raw json.RawMessage) any {
		var a control.StackImportCheckArgs
		_ = json.Unmarshal(raw, &a)
		res := control.StackImportCheckResult{Stack: a.Stack, Conflicts: conflicts, Into: &control.StackImportSourceInfo{ID: "src-x", Path: a.Into, Remote: remote}}
		if remote {
			res.Into.URL = "ssh://git.example.test/demo/stacks.git"
		}
		return res
	}
	f.folder = ""
	startFakeService(t, f.handlers)
	return f, source
}

func TestStackImportIntoASourceNamesItAndSaysWhetherItPushes(t *testing.T) {
	for remote, want := range map[bool]string{true: "pushed to ssh://git.example.test/demo/stacks.git", false: "nothing is pushed"} {
		f, source := intoFixture(t, remote)
		for _, ref := range []string{"src-x", source, source + "/"} {
			code, out, errOut := f.run(t, "--into", ref, "--confirm", "--yes", "--output", "json")
			if code != 0 || decode(t, out)["source"] != source || !strings.Contains(errOut, want) {
				t.Fatalf("%s: code %d, stdout %q, stderr %q", ref, code, out, errOut)
			}
			if len(f.args) != 4 || f.args[1] != filepath.Join(source, "shop") || f.args[3] != hostchange.StackImportInto+source {
				t.Errorf("%s: args = %q", ref, f.args)
			}
		}
		code, out, errOut := f.run(t, "--into", "src-x", "--plan", "--output", "json")
		into, _ := decode(t, out)["into"].(map[string]any)
		if code != 0 || into["path"] != source || into["remote"] != remote || f.args != nil {
			t.Errorf("--plan: code %d, into %v, stderr %q", code, into, errOut)
		}
	}
}

func TestStackImportIntoASourceRefusesWhatDoesNotGoTogether(t *testing.T) {
	f, source := intoFixture(t, false, control.StackMoveIssue{Code: control.MoveTargetExists, Reason: "the folder is there", Fix: "Remove it."})
	for _, args := range [][]string{{"--into", "src-x", "--enable-deploy"}, {"--into", "src-x", "--folder", "/srv/x"}, {"--into", "src-y"}, {"--into", filepath.Dir(source)}} {
		if code, _, _ := f.run(t, append(args, "--confirm", "--yes")...); code == 0 || f.args != nil {
			t.Errorf("%q: code %d", args, code)
		}
	}
	if code, _, errOut := f.run(t, "--into", "src-x", "--confirm", "--yes"); code == 0 || f.args != nil || !strings.Contains(errOut, "the folder is there. Remove it.") {
		t.Errorf("a block: code %d, stderr %q", code, errOut)
	}
	if _, err := newEngineBackend().StackImportPreview(context.Background(), f.file, f.pass, "", "src-y"); err == nil {
		t.Error("the interface took a source that is not bound")
	}
	if p, err := newEngineBackend().StackImportPreview(context.Background(), f.file, f.pass, "", "src-x"); err != nil || p.Into.Path != source || !p.Blocked() {
		t.Errorf("the interface: %+v, %v", p, err)
	}
}

// The check of the action asks the remote once more, before anything is made.
func TestAnImportIntoASourceNeedsItsRemote(t *testing.T) {
	f, source := intoFixture(t, true)
	p, err := newEngineBackend().StackImportPreview(context.Background(), f.file, f.pass, "", source)
	if err != nil {
		t.Fatal(err)
	}
	r := hostchange.StackImportRequest{File: f.file, Folder: p.Folder, SHA256: p.SHA256, Into: source}
	var answer any = control.RepoFetchResult{}
	f.handlers[control.RepoFetchCommand] = func(raw json.RawMessage) any {
		if !strings.Contains(string(raw), source) {
			t.Errorf("fetched %s", raw)
		}
		return answer
	}
	if err := (stackImporter{}).Check(context.Background(), r, f.pass, true); err != nil {
		t.Errorf("a remote that answers: %v", err)
	}
	answer = control.NewError(control.CodeRemote, "no route")
	if err := (stackImporter{}).Check(context.Background(), r, f.pass, true); err == nil || !strings.Contains(err.Error(), "no route") || !strings.Contains(err.Error(), "qhost repo fetch --dir "+source) {
		t.Errorf("a remote that does not answer: %v", err)
	}
	r.Folder = filepath.Join(source, "store")
	if err := (stackImporter{}).Check(context.Background(), r, f.pass, true); err == nil || !strings.Contains(err.Error(), "goes into the folder") {
		t.Errorf("another folder: %v", err)
	}
}

func TestTheCommitOfAnImportWaitsForOtherRunsAndAnInterruptForItsAnswer(t *testing.T) {
	old := stackRetryEvery
	stackRetryEvery = 1
	t.Cleanup(func() { stackRetryEvery = old })
	if hostchange.StackImportPlace != control.StackImportPlace || hostchange.StackImportSettings != control.StackImportSettingsFile {
		t.Error("the step and the deploy service do not mean the same folder")
	}
	ctx, cancel := context.WithCancel(context.Background())
	asked := 0
	var got control.StackImportCommitArgs
	startFakeService(t, fakeHandlers{control.StackImportCommitCommand: func(raw json.RawMessage) any {
		_ = json.Unmarshal(raw, &got)
		if asked++; asked == 1 {
			return control.NewError(control.CodeBusy, "a run of blog is active")
		}
		cancel()
		return control.StackImportCommitResult{Stack: "shop", Commit: "c0ffee"}
	}})
	c, err := (stackImporter{}).Commit(ctx, hostchange.StackImportRequest{Into: "/srv/stacks", Folder: "/srv/stacks/shop"}, hostchange.StackImportParts{Stack: "shop", Versioned: []string{"README.md"}})
	if err != nil || c != "c0ffee" || asked != 2 || got.Source != "/srv/stacks" || !slices.Equal(got.Versioned, []string{"README.md"}) {
		t.Errorf("%q, %v after %d, args %+v", c, err, asked, got)
	}
}

func TestAnImportIntoASourceIsRevertedAndTheSourceStaysBound(t *testing.T) {
	half := control.StackRemoveResult{Stack: "shop", Commit: "beef00", Parts: []control.StackRemovePart{{Part: control.StackPartFolder, State: control.StackPartFailed, Detail: "not permitted"}}}
	done := control.StackRemoveResult{Stack: "shop", Complete: true}
	r := hostchange.StackImportRequest{Folder: "/srv/shop/shop", Into: "/srv/shop"}
	s, _ := removingService(t, true, half, done)
	revert, err := (stackImporter{}).Remove(context.Background(), r, "shop", func() error { return nil })
	if err != nil || revert != "beef00" || s.count(control.SourceRemoveCommand) != 0 {
		t.Errorf("%q, %v, %d sources released", revert, err, s.count(control.SourceRemoveCommand))
	}
	_, _ = removingService(t, false)
	if _, err := (stackImporter{}).Remove(context.Background(), r, "shop", func() error { return nil }); err == nil {
		t.Error("a source that is gone counts as taken back")
	}
}

func TestTheFolderOfAnImportGetsTheLabelOfItsSource(t *testing.T) {
	useFolderHost(t)
	useEndpoint(t, channeltest.Absent(t))
	source := filepath.Join(t.TempDir(), "stacks")
	dir := filepath.Join(source, control.StackImportPlace, "shop")
	commands := useStackSELinux(t, "1", "var_t", dir)
	if err := (stackImporter{}).Label(context.Background(), source, dir); err != nil || !slices.Equal(*commands, []string{"semanage fcontext --add --type container_file_t " + source + "(/.*)?", "restorecon -R " + dir}) {
		t.Errorf("%v, commands %q", err, *commands)
	}
}
