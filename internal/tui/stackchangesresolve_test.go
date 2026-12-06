package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/exteditor"
	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// mergeBackend is conflictBackend with a second file in conflict, so that a resolution leaves one.
func mergeBackend() *fakeBackend {
	b := conflictBackend()
	b.changes[stackDir][0].Kind = control.ChangeConflict
	return b
}

// markConflict marks the file of the list; the list is in the order of the service.
func markConflict(t *testing.T, m *Model, file string) {
	t.Helper()
	for range 3 {
		if ch, ok := m.selectedChange(); ok && ch.Path == file {
			return
		}
		send(m, "down")
	}
	t.Fatalf("could not mark %s:\n%s", file, m.render())
}

// The action overview of the conflict list keeps the sentence of editing the conflict file, though the key is the
// standard edit.
func TestOverviewOfAConflictNamesTheEditOfTheConflictFile(t *testing.T) {
	m, _ := changesModel(t, mergeBackend(), false)
	markConflict(t, m, envFile)
	send(m, "k")
	containsFlat(t, m, "Edits the marked conflict file in the editor, then settles it with the result, after asking.")
}

// The keys that settle a merge exist only for a merge in conflict, on a conflict file; a rebase has the abort alone.
func TestResolveActionsOnlyForAMergeConflict(t *testing.T) {
	m, _ := changesModel(t, mergeBackend(), false)
	markConflict(t, m, envFile)
	containsFlat(t, m, "take mine", "take theirs", "edit", "Merge open")
	for _, key := range []string{takeMineKey, takeTheirsKey, editConflictKey, commitMergeKey} {
		if strings.Contains(m.render(), key+" commit merge") {
			t.Fatalf("the merge commit is offered while a file is in conflict:\n%s", m.render())
		}
	}

	rebase := mergeBackend()
	rebase.operations = map[string]string{stackDir: "rebase"}
	r, _ := changesModel(t, rebase, false)
	markConflict(t, r, envFile)
	for _, word := range []string{"take mine", "take theirs", "commit merge"} {
		if strings.Contains(r.render(), word) {
			t.Fatalf("a rebase offers %q:\n%s", word, r.render())
		}
	}
	containsFlat(t, r, "abort conflict")
	send(r, takeMineKey, takeTheirsKey, editConflictKey, commitMergeKey)
	if r.modal != nil || r.sf.view.edit != nil {
		t.Fatalf("a key settled a rebase:\n%s", r.render())
	}

	clean, _ := changesModel(t, changesBackend(), false)
	send(clean, takeMineKey, commitMergeKey)
	if clean.modal != nil {
		t.Fatalf("a folder without conflict asked:\n%s", clean.render())
	}

	de := newTestModel(t, i18n.German, mergeBackend(), wideWidth, 40)
	de.euid = func() int { return 1000 }
	send(de, "up", "N")
	markConflict(t, de, envFile)
	containsFlat(t, de, "Meins nehmen", "Ihres nehmen", "Bearbeiten")
}

// Without root each take asks with the file and runs the exact command; cancel runs nothing.
func TestTakeAsksAndRunsTheCommand(t *testing.T) {
	for _, tt := range []struct{ key, take, ask string }{
		{takeMineKey, "mine", "with mine"}, {takeTheirsKey, "theirs", "with theirs"},
	} {
		m, f := changesModel(t, mergeBackend(), false)
		f.reports = func([]string) string {
			return jsonOf(t, control.SourceResolveResult{Path: stackDir, File: envFile, Take: tt.take})
		}
		markConflict(t, m, envFile)
		send(m, tt.key)
		containsFlat(t, m, "Resolve "+envFile, tt.ask, "Edits in the file are lost")
		showsCommand(t, m, []string{"source", "resolve", "--take", tt.take, "--yes", "--output", "json", "--", stackDir, envFile})
		send(m, "n")
		if len(commandsOf(f)) != 0 {
			t.Fatalf("cancel ran %q", commandsOf(f))
		}
		send(m, tt.key, "y")
		if len(commandsOf(f)) != 1 {
			t.Fatalf("commands %q", commandsOf(f))
		}
	}
}

// As root the service gets the file, the take and the commits of the merge as the list read them; the list is read
// again and the merge commit is offered once no file is left.
func TestRootResolvesWithTheBindingAndThenCommitsTheMerge(t *testing.T) {
	b := mergeBackend()
	m, _ := changesModel(t, b, true)
	markConflict(t, m, envFile)
	send(m, takeMineKey, "y")
	markConflict(t, m, composeFile)
	send(m, takeTheirsKey, "y")
	want := []control.SourceResolveArgs{
		{Path: stackDir, File: envFile, Take: "mine", Head: commitA, MergeHead: commitB},
		{Path: stackDir, File: composeFile, Take: "theirs", Head: commitA, MergeHead: commitB}}
	if !slices.Equal(b.resolves, want) {
		t.Fatalf("resolves %+v, want %+v", b.resolves, want)
	}
	containsFlat(t, m, "Every path is settled", "commit merge")
	send(m, commitMergeKey)
	containsFlat(t, m, "Commit the merge of", "in "+stackDir, "cannot be undone")
	send(m, "n")
	if len(b.mergeCommits) != 0 {
		t.Fatalf("cancel committed: %+v", b.mergeCommits)
	}
	send(m, commitMergeKey, "y")
	if len(b.mergeCommits) != 1 || b.mergeCommits[0] != (control.SourceCommitMergeArgs{Path: stackDir, Head: commitA, MergeHead: commitB, SudoUID: 1000}) {
		t.Fatalf("merge commits %+v", b.mergeCommits)
	}
	if m.sf.changes.hasConflict() {
		t.Fatalf("the list came back with the merge open:\n%s", m.render())
	}
}

// Without root the merge commit asks with the warning about the push and runs the exact command.
func TestCommitMergeWithoutRootAsksWithTheWarning(t *testing.T) {
	b := mergeBackend()
	b.changes[stackDir][0].Kind, b.changes[stackDir][1].Kind = control.ChangeModified, control.ChangeModified
	m, f := changesModel(t, b, false)
	f.reports = func([]string) string {
		return jsonOf(t, control.SourceCommitMergeResult{Path: stackDir, Commit: commitB})
	}
	send(m, commitMergeKey)
	containsFlat(t, m, "Commit the merge of", "pushes it", "cannot be undone")
	showsCommand(t, m, []string{"source", "commit-merge", "--head", commitA, "--merge-head", commitB, "--yes", "--output", "json", "--", stackDir})
	send(m, "y")
	if len(commandsOf(f)) != 1 {
		t.Fatalf("commands %q", commandsOf(f))
	}
}

// The words of a refusal name the way on: markers in an edited file, a merge that moved, files that are left.
func TestResolveRefusalsAreUnderstandable(t *testing.T) {
	invalid := func(msg string) error { return &control.Error{Code: control.CodeInvalid, Message: msg} }
	for _, tt := range []struct {
		err  error
		want string
	}{
		{invalid("the file still has conflict markers; edit it first, nothing was changed"), "still has conflict markers"},
		{&control.Error{Code: control.CodeHeadMoved, Message: "moved"}, "no longer the one that was shown"},
		{&control.Error{Code: control.CodeConflictChanged, Message: "changed"}, "no longer the one that was shown"},
		{&control.Error{Code: control.CodeRunActive, Message: "run"}, "a run of a stack of the folder is under way"},
	} {
		b := mergeBackend()
		b.errs = map[string]error{"sourceresolve:" + stackDir: tt.err}
		m, _ := changesModel(t, b, true)
		markConflict(t, m, envFile)
		send(m, takeMineKey, "y")
		containsFlat(t, m, "Nothing was changed", tt.want)
	}

	sudo, f := changesModel(t, mergeBackend(), false)
	f.runErr = errors.New("exit status 1")
	f.stderr = "qhost: invalid-argument: the file still has conflict markers; edit it first, nothing was changed\n"
	markConflict(t, sudo, envFile)
	send(sudo, takeMineKey, "y")
	containsFlat(t, sudo, "Nothing was changed", "still has conflict markers")

	b := mergeBackend()
	b.errs = map[string]error{"sourcecommitmerge:" + stackDir: &control.Error{Code: control.CodeSecrets, Message: "secret-like files"}}
	b.changes[stackDir][0].Kind, b.changes[stackDir][1].Kind = control.ChangeModified, control.ChangeModified
	root, _ := changesModel(t, b, true)
	send(root, commitMergeKey, "y")
	containsFlat(t, root, "Nothing was committed", "secret-like files")
}

// Edited hands the file to the editor, writes the result and then asks to resolve with it; an unchanged file asks as
// well, and the service refuses markers with the words for them.
func TestEditedWritesTheFileAndAsksToResolveWithIt(t *testing.T) {
	b := mergeBackend()
	m, f := changesModel(t, b, false)
	f.reports = func(argv []string) string {
		if slices.Contains(argv, "apply") {
			return appliedReport("file.write")
		}
		return jsonOf(t, control.SourceResolveResult{Path: stackDir, File: composeFile, Take: "working"})
	}
	fakeStackFiles(m)
	e := fakeEditIn(t, m, &m.sf.view)
	markConflict(t, m, composeFile)
	send(m, editConflictKey)
	if len(e.reqs) != 1 || e.reqs[0].Name != "compose.yaml" {
		t.Fatalf("editor requests %+v, notice %q, failure %q:\n%s", e.reqs, m.notice, m.failure, m.render())
	}
	edited(m, exteditor.ChangedMsg{Text: []byte("services: {}\n")})
	containsFlat(t, m, "Write the edited file")
	send(m, "y")
	containsFlat(t, m, "Resolve "+composeFile, "file as you edited it")
	showsCommand(t, m, []string{"source", "resolve", "--take", "working", "--yes", "--output", "json", "--", stackDir, composeFile})
	send(m, "y")
	if got := commandsOf(f); len(got) != 2 {
		t.Fatalf("commands %q", got)
	}
}

// A file the editor left unchanged still asks to resolve, and a refusal for markers names the file.
func TestEditedUnchangedAsksAndMarkersAreRefused(t *testing.T) {
	b := mergeBackend()
	b.errs = map[string]error{"sourceresolve:" + stackDir: &control.Error{Code: control.CodeInvalid,
		Message: "the file still has conflict markers; edit it first, nothing was changed"}}
	m, _ := changesModel(t, b, false)
	fakeStackFiles(m)
	e := fakeEditIn(t, m, &m.sf.view)
	markConflict(t, m, composeFile)
	send(m, editConflictKey)
	if len(e.reqs) != 1 {
		t.Fatalf("editor requests %+v:\n%s", e.reqs, m.render())
	}
	edited(m, exteditor.UnchangedMsg{})
	containsFlat(t, m, "Resolve "+composeFile, "file as you edited it")
	send(m, "n")
	if m.modal != nil || len(b.resolves) != 0 {
		t.Fatalf("no must resolve nothing, got %+v", b.resolves)
	}

	root, _ := changesModel(t, b, true)
	root.askResolve(composeFile, takeWorking)
	send(root, "y")
	containsFlat(t, root, composeFile+" still has conflict markers")
}
