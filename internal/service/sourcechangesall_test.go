package service_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func (h *harness) changesAll(t *testing.T) control.SourceChangesAllResult {
	t.Helper()
	var res control.SourceChangesAllResult
	if err := h.call(control.SourceChangesAllCommand, nil, &res); err != nil {
		t.Fatal(err)
	}
	return res
}

// changesLines is each folder in one line: per group its stacks, the reason when it is not ready, and the files.
func changesLines(res control.SourceChangesAllResult) []string {
	var out []string
	for _, f := range res.Folders {
		line := f.Path + ":"
		for _, g := range f.Groups {
			var files []string
			for _, c := range g.Files {
				files = append(files, c.Path)
			}
			if g.Ready != (g.Reason == "") {
				line += " contradictory"
			}
			line += " " + strings.Join(g.Stacks, "+") + "=" + g.Reason + "[" + strings.Join(files, " ") + "]"
		}
		out = append(out, line)
	}
	return out
}

func TestChangesOfAllFoldersAreGroupedByStackWithReadiness(t *testing.T) {
	h, dir := changesHarness(t)
	other := localRepo(t, map[string]string{"shop/compose.yaml": webCompose, "shop/.env": "WEB_VERSION=1.0.0\n"})
	if _, err := h.sourceAdd(other); err != nil {
		t.Fatal(err)
	}
	writeTree(t, dir, map[string]string{"web/compose.yaml": "services: [\n", "db/.env": "WEB_VERSION=2.0.0\n", "README.md": "demo\n",
		"db/secrets.env": "TOKEN=demo\n"})
	writeTree(t, other, map[string]string{"shop/notes.txt": "n\n"})

	res := h.changesAll(t)
	want := []string{dir + ": db=[db/.env] web=unreadable[web/compose.yaml] =[README.md]", other + ": shop=[shop/notes.txt]"}
	if got := changesLines(res); !slices.Equal(got, want) {
		t.Fatalf("folders = %q, want %q", got, want)
	}
	if d := res.Folders[0].Groups[1].Detail; !strings.HasPrefix(d, "the stack web does not load: ") || strings.Contains(d, ": stack web:") {
		t.Errorf("detail = %q", d)
	}

	// What is ready is what a commit takes at the head of the answer.
	if _, err := h.commitPaths(dir, res.Folders[0].Head, "db/.env"); err != nil {
		t.Fatal(err)
	}

	// A folder that cannot be read says so and leaves the other one as it is.
	if err := os.Rename(filepath.Join(dir, ".git"), filepath.Join(dir, "web/data/git")); err != nil {
		t.Fatal(err)
	}
	res = h.changesAll(t)
	if got := changesLines(res); res.Folders[0].Error == "" || !slices.Equal(got, []string{dir + ":", want[1]}) {
		t.Fatalf("folders = %q, %+v", got, res)
	}
}
