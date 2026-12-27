package gitrepo

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func TestCommitPathsTakesTheRoutesOfAThousandStacksAndOddNames(t *testing.T) {
	ctx := context.Background()
	r, _ := cloneFixture(t, newRemote(t))
	head, err := r.Head(ctx)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{"web/a \"quoted\" name": "quoted\n", "web/two\nlines": "lines\n", "web/ü b": "wide\n"}
	for i := range 1000 {
		files[fmt.Sprintf("web/dynamic/qhost-shop-%04d.example.org.yml", i)] = fmt.Sprintf("route %d\n", i)
	}
	writeTree(t, r.dir, files)
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	id, err := r.CommitPaths(ctx, head, paths, nil, "Commit the routes")
	if err != nil {
		t.Fatal(err)
	}
	if got := fixtureGit(t, r.dir, "status", "--porcelain", "--untracked-files=all"); got != "" {
		t.Errorf("left over: %q", got)
	}
	names := strings.Split(strings.TrimSuffix(fixtureGit(t, r.dir, "diff", "-z", "--name-only", head, id), "\x00"), "\x00")
	if len(names) != len(files) {
		t.Fatalf("%d files committed, want %d", len(names), len(files))
	}
	for _, p := range []string{"web/a \"quoted\" name", "web/two\nlines", "web/ü b", "web/dynamic/qhost-shop-0999.example.org.yml"} {
		if got := fixtureGit(t, r.dir, "show", id+":"+filepath.ToSlash(p)); got+"\n" != files[p] {
			t.Errorf("%q holds %q", p, got)
		}
	}
}
