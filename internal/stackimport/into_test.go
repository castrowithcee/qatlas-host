package stackimport

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/stackarchive"
)

func previewInto(t *testing.T, m stackarchive.Manifest, source string, items []item) Preview {
	t.Helper()
	pass, file := newPassphrase(t), filepath.Join(t.TempDir(), "shop.tar.age")
	if err := os.WriteFile(file, archive(t, m, pass, items), 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := Read(context.Background(), Options{File: file, Passphrase: pass, Into: source, TempDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestAPreviewIntoASourceNamesTheFolderAndTheSource(t *testing.T) {
	source := t.TempDir()
	// The deploy service says whether the folder is there; here it is, and the preview leaves that to it.
	if err := os.Mkdir(filepath.Join(source, "shop"), 0o755); err != nil {
		t.Fatal(err)
	}
	p := previewInto(t, testManifest(), source, content(testCompose, item{name: "stack/.env", data: "API_PASSWORD=x1\nEMPTY_TOKEN=\nPLAIN=1\n"}))
	if len(p.Blocks) != 0 || p.Folder != filepath.Join(source, "shop") || p.Into.Path != source || p.Into.Remote {
		t.Fatalf("preview = %+v", p)
	}
	if a := p.CheckArgs(); a.Into != source || a.Folder != p.Folder || !slices.Equal(a.SecretKeys, []string{"API_PASSWORD"}) {
		t.Errorf("check = %+v", a)
	}
}

func TestThePreviewTakesWhatTheHostSaysOfTheSource(t *testing.T) {
	const source = "/srv/stacks"
	p := previewInto(t, testManifest(), source, content(testCompose))
	q := p.AddCheck(control.StackImportCheckResult{Into: &control.StackImportSourceInfo{ID: "srv-x", Path: source, Remote: true, URL: "ssh://x"},
		Warnings: []control.StackMoveIssue{{Code: control.MoveSecretsInEnv}}})
	if !q.CanImport() || !q.Into.Remote || q.Into.ID != "srv-x" || len(q.Notes) != 1 || len(p.Notes) != 0 {
		t.Errorf("with the answer of the host: %+v", q)
	}
	if out, err := json.Marshal(q); err != nil || !strings.Contains(string(out), `"into":{"id":"srv-x"`) || !strings.Contains(string(out), `"notes":[{`) {
		t.Errorf("json = %s, %v", out, err)
	}
	if out, _ := json.Marshal(previewOf(t, testManifest(), content(testCompose))); strings.Contains(string(out), `"into"`) {
		t.Errorf("a source of its own names another: %s", out)
	}
}

func TestAPreviewIntoASourceBlocksWhatOnlyFitsASourceOfItsOwn(t *testing.T) {
	root := stackarchive.Issue{Code: control.StackMoveRootStack, Reason: "the stack is the whole folder", Condition: control.StackMoveIntoExisting}
	bind := func(dir string) stackarchive.Issue {
		return stackarchive.Issue{Code: control.StackMoveAbsoluteBind, Reason: "an absolute path", Items: []string{"db: " + dir + "/data"}}
	}
	for name, tc := range map[string]struct {
		warning stackarchive.Issue
		compose string
		want    []string
	}{
		"a root stack":                     {root, testCompose, []string{control.MoveRootStack}},
		"a path into the old folder":       {bind("/srv/old/shop"), testCompose, []string{control.MoveAbsoluteBind}},
		"a path that looks like the new":   {bind("/srv/stacks/shop2"), testCompose, []string{control.MoveAbsoluteBind}},
		"a path that is the new folder":    {bind("/srv/stacks/shop"), testCompose, nil},
		"another condition":                {stackarchive.Issue{Code: "webhook", Reason: "x", Condition: "y"}, testCompose, nil},
		"another name of the Compose file": {stackarchive.Issue{}, "name: store\n" + testCompose, []string{control.MoveProjectName}},
	} {
		m := testManifest()
		m.Warnings = []stackarchive.Issue{tc.warning}
		if got := codes(previewInto(t, m, "/srv/stacks", content(tc.compose))); !slices.Equal(got, tc.want) {
			t.Errorf("%s: blocks %q, want %q", name, got, tc.want)
		}
		if got := codes(previewOf(t, m, content(tc.compose))); tc.want != nil && slices.Equal(got, tc.want) {
			t.Errorf("%s: blocks a source of its own, too", name)
		}
	}
}
