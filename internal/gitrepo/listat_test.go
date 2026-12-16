package gitrepo

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestFilesAtListsTheCommitAndTellsLinksApart(t *testing.T) {
	ctx := context.Background()
	r := localFixture(t)
	if err := os.Symlink("README.md", filepath.Join(r.dir, "link.yaml")); err != nil {
		t.Fatal(err)
	}
	first := localCommit(t, r.dir, map[string]string{"hosts/web server.yaml": "format: 1\n"})
	localCommit(t, r.dir, map[string]string{"later.yaml": "x\n"})

	files, err := r.FilesAt(ctx, first)
	if err != nil {
		t.Fatal(err)
	}
	want := []TreeFile{{"README.md", 2, true}, {"db/compose.yaml", 2, true}, {"hosts/web server.yaml", 10, true},
		{"link.yaml", 9, false}, {"web/.env", 18, true}}
	if !slices.Equal(files, want) {
		t.Fatalf("got %+v, want %+v", files, want)
	}
	if _, err := r.FilesAt(ctx, "main"); err == nil {
		t.Fatal("a branch name was accepted as a commit")
	}
}
