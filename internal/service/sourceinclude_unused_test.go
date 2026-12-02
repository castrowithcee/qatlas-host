package service_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func unusedFiles() map[string]string {
	files := unclearFiles()
	files["web/README.md"] = "# demo\n"
	files["web/data/dump.sql"] = "x\n"
	files["web/secrets.env"] = "TOKEN=example-value\n"
	return files
}

func TestInspectOffersUnusedFilesAndTakesTheChosenOne(t *testing.T) {
	h := realGitService(t)
	dir := newFolder(t)
	writeTree(t, dir, unusedFiles())

	plain := h.inspect(dir, "")
	selectable := map[string]bool{}
	for _, e := range plain.Excluded {
		if e.Selectable {
			selectable[e.Path] = true
		}
	}
	if !selectable["web/README.md"] || selectable["web/secrets.env"] || selectable["web/data"] || selectable["web/data/dump.sql"] {
		t.Fatalf("selectable = %v, excluded = %+v", selectable, plain.Excluded)
	}
	if slices.Contains(plain.PlannedFiles, "web/README.md") || !slices.Contains(plain.Ignore.Lines, "/web/README.md") {
		t.Fatalf("without a choice: planned %q, ignore %v", plain.PlannedFiles, plain.Ignore.Lines)
	}

	res, err := h.inspectWith(dir, []string{"web/README.md"})
	if err != nil {
		t.Fatal(err)
	}
	want := []control.SourceExcluded{{Path: "web/README.md", Reason: control.SourceExcludedNotReferenced}}
	if !slices.Contains(res.PlannedFiles, "web/README.md") || !slices.Equal(res.Included, want) ||
		slices.Contains(res.Ignore.Lines, "/web/README.md") {
		t.Fatalf("chosen: planned %q, included %+v, ignore %v", res.PlannedFiles, res.Included, res.Ignore.Lines)
	}
}

func TestInspectRefusesUnusedFilesThatAreDataSecretsOrNoFile(t *testing.T) {
	h := realGitService(t)
	dir := newFolder(t)
	files := unusedFiles()
	writeTree(t, dir, files)
	if err := os.Symlink("README.md", filepath.Join(dir, "web/link.md")); err != nil {
		t.Fatal(err)
	}
	for path, why := range map[string]string{
		"web/data/dump.sql": "data folder", "web/secrets.env": "secrets.env", "web/data": "cannot be chosen",
		"web/link.md": "cannot be taken", "../outside.md": "cannot be chosen", "/etc/hostname": "cannot be chosen",
	} {
		_, err := h.inspectWith(dir, []string{"web/README.md", path})
		wantCode(t, err, control.CodeInvalid)
		if !strings.Contains(err.Error(), why) {
			t.Errorf("%s: err = %v, want %q", path, err, why)
		}
	}
}

func TestMoveTakesAChosenUnusedFileIntoTheCommit(t *testing.T) {
	notRoot(t)
	h, into := moveSource(t, &fakeDocker{}, nil)
	files := projectFiles()
	files["README.md"] = "# demo\n"
	dir := project(t, "myapp", files)

	var preview control.SourceMoveResult
	if err := h.call(control.SourceMoveCommand, control.SourceMoveArgs{Path: dir, Into: into, Include: []string{"README.md"}}, &preview); err != nil {
		t.Fatal(err)
	}
	if len(preview.Blocks) != 0 || !slices.Contains(preview.PlannedFiles, "README.md") || len(preview.Included) != 1 ||
		slices.Contains(preview.Ignore.Lines, "/README.md") {
		t.Fatalf("preview = %+v", preview)
	}
	plain := h.move(dir, into)
	if !slices.Contains(plain.Ignore.Lines, "/README.md") || !slices.ContainsFunc(plain.Excluded, func(e control.SourceExcluded) bool {
		return e.Path == "README.md" && e.Selectable
	}) {
		t.Fatalf("without a choice: %+v", plain)
	}

	writeTree(t, filepath.Join(into, "myapp"), files)
	head := headOf(t, into)
	// The commit refuses the list of the choice unless it gets the choice too.
	if _, err := h.commitFolder(into, "myapp", head, preview.PlannedFiles...); err == nil {
		t.Fatal("a commit without the choice took the list of a preview made with it")
	}
	var res control.SourceFolderCommitResult
	err := h.call(control.SourceFolderCommitCommand, control.SourceFolderCommitArgs{Path: into, Folder: "myapp", Files: preview.PlannedFiles,
		Include: []string{"README.md"}, Head: head, SudoUID: 1000}, &res)
	if err != nil {
		t.Fatal(err)
	}
	if names := gitOutput(t, into, "show", "--name-only", "--format=%B", "HEAD"); !strings.Contains(names, "myapp/README.md") {
		t.Fatalf("the commit lacks the README: %s", names)
	}
	if text := fileText(t, filepath.Join(into, "myapp/.gitignore")); strings.Contains(text, "README.md") {
		t.Fatalf(".gitignore = %q", text)
	}
}

func TestMoveNeverTakesAWritableOrSecretFileByChoice(t *testing.T) {
	notRoot(t)
	h, into := moveSource(t, &fakeDocker{}, nil)
	compose := moveCompose + "      - ./acme.json:/acme.json\nsecrets:\n  token:\n    file: ./token.txt\n"
	files := map[string]string{"compose.yaml": compose, ".env": "WEB_VERSION=1.2.3\n", "acme.json": "{}\n", "token.txt": "example\n"}
	dir := project(t, "myapp", files)

	plain := h.move(dir, into)
	for _, e := range plain.Excluded {
		if e.Selectable {
			t.Errorf("%s (%s) is marked selectable", e.Path, e.Reason)
		}
	}
	for _, name := range []string{"acme.json", "token.txt"} {
		var res control.SourceMoveResult
		err := h.call(control.SourceMoveCommand, control.SourceMoveArgs{Path: dir, Into: into, Include: []string{name}}, &res)
		wantCode(t, err, control.CodeInvalid)
		if !strings.Contains(err.Error(), "cannot be chosen for a move") {
			t.Errorf("%s: err = %v", name, err)
		}
		writeTree(t, filepath.Join(into, "myapp"), files)
		var c control.SourceFolderCommitResult
		err = h.call(control.SourceFolderCommitCommand, control.SourceFolderCommitArgs{Path: into, Folder: "myapp", Files: plain.PlannedFiles,
			Include: []string{name}, Head: headOf(t, into), SudoUID: 1000}, &c)
		wantCode(t, err, control.CodeInvalid)
	}
}
