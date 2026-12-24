package gitrepo

import (
	"context"
	"slices"
	"strings"
	"testing"
)

func TestChangedSinceAgreesWithChangedFolders(t *testing.T) {
	ctx := context.Background()
	f := layoutRemote(t, "")
	r, _ := cloneFixture(t, f)
	first, _ := r.Head(ctx)
	settings := f.commit(map[string]string{".qatlas/qhost/web.yaml": "s2\n"})
	added := f.commit(map[string]string{"new app/compose.yaml": "a\n"})
	last := f.commit(map[string]string{"new app/data/x": "b\n", "top.txt": "b\n"})
	if err := r.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	var ask []FolderSince
	for _, folder := range []string{"new app", "sub", "absent", "top.txt"} {
		for _, commit := range []string{first, settings, added, last} {
			ask = append(ask, FolderSince{folder, commit})
		}
	}
	got, err := r.ChangedSince(ctx, last, ask)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range ask {
		folders, err := r.ChangedFolders(ctx, a.Commit, last)
		if err != nil {
			t.Fatal(err)
		}
		if changed, ok := got[a]; !ok || changed != slices.Contains(folders, a.Folder) {
			t.Errorf("%+v: changed %v, %v; folders %v", a, changed, ok, folders)
		}
	}
	// What it cannot tell is left out, and never counts as unchanged.
	unknown := strings.Repeat("0", len(last))
	got, err = r.ChangedSince(ctx, last, []FolderSince{{RootStack, first}, {"a\nb", first}, {"sub", unknown}})
	if err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v", got, err)
	}
	if _, err := r.ChangedSince(ctx, unknown, nil); err == nil {
		t.Fatal("a commit the repository does not have was taken")
	}
}

func TestIgnoredPathsAgreesWithIsIgnored(t *testing.T) {
	ctx := context.Background()
	f := layoutRemote(t, "")
	f.commit(map[string]string{".gitignore": "secrets.env\ndata/\n!sub/secrets.env\n"})
	r, _ := cloneFixture(t, f)
	paths := []string{"web/secrets.env", "sub/secrets.env", "web/data/x", "web/compose.yaml"}
	got, err := r.IgnoredPaths(ctx, paths)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range paths {
		if want, err := r.IsIgnored(ctx, p); err != nil || got[p] != want {
			t.Errorf("%s: ignored %v, want %v, %v", p, got[p], want, err)
		}
	}
	if got, err := r.IgnoredPaths(ctx, []string{"web/compose.yaml"}); err != nil || len(got) != 0 {
		t.Fatalf("none is ignored: %v, %v", got, err)
	}
	if _, err := r.IgnoredPaths(ctx, []string{"../x"}); err == nil {
		t.Fatal("a path outside the working copy was taken")
	}
}
