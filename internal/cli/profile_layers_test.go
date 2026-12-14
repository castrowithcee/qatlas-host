package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

func useProfileDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "profile")
	old := profileDir
	t.Cleanup(func() { profileDir = old })
	profileDir = func() string { return dir }
	return dir
}

func TestProfileShowWithoutAssignmentPrintsNothing(t *testing.T) {
	useProfileDir(t)
	code, out, errOut := run(t, "profile", "show", "--output", "json")
	if code != 0 || strings.Contains(out, "layer\":") {
		t.Fatalf("code %d, out %q, err %q", code, out, errOut)
	}
}

func TestProfileShowNamesTheLayerOfEachBlock(t *testing.T) {
	dir := useProfileDir(t)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	files := map[profile.Layer]string{
		profile.LayerBase:      "format: 1\nupdates:\n  automatic: true\nrecipes:\n  - demo-tool\n",
		profile.LayerDeviation: "format: 1\nrecipes:\n  - other-tool\n",
	}
	for l, text := range files {
		if err := os.WriteFile(filepath.Join(dir, l.File()), []byte(text), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	code, out, errOut := run(t, "profile", "show", "--output", "json")
	if code != 0 {
		t.Fatalf("code %d, err %q", code, errOut)
	}
	for _, want := range []string{`"block":"updates"`, `"layer":"base"`, `"layer":"deviation"`, "other-tool"} {
		if !strings.Contains(strings.ReplaceAll(out, ": ", ":"), want) {
			t.Errorf("output lacks %s:\n%s", want, out)
		}
	}
	if strings.Contains(out, "demo-tool") {
		t.Errorf("the replaced list of the base is shown:\n%s", out)
	}
	var rows []struct {
		Block string
		Value any
	}
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("output is no list of rows: %v\n%s", err, out)
	}
	for _, r := range rows {
		if r.Block == "recipes" {
			if list, ok := r.Value.([]any); !ok || len(list) != 1 || list[0] != "other-tool" {
				t.Errorf("value of recipes is not the list itself: %#v", r.Value)
			}
		}
	}
	_, table, _ := run(t, "profile", "show")
	if !strings.Contains(table, `["other-tool"]`) {
		t.Errorf("the table lacks the compact value:\n%s", table)
	}
}

func TestProfileShowReportsAnInvalidFile(t *testing.T) {
	dir := useProfileDir(t)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, profile.LayerRole.File()), []byte("format: 1\ndemo: 1\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := run(t, "profile", "show")
	if code == 0 || !strings.Contains(errOut, "role") {
		t.Errorf("code %d, err %q", code, errOut)
	}
}

func TestProfileAssignAndUnassignNeedRoot(t *testing.T) {
	newChangeFixture(t, 1000)
	file := filepath.Join(t.TempDir(), "demo.yaml")
	if err := os.WriteFile(file, []byte("format: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"profile", "assign", "base", file, "--confirm"}, {"profile", "unassign", "base", "--confirm"}} {
		if code, _, errOut := run(t, args...); code == 0 || !strings.Contains(errOut, "must run as root") {
			t.Errorf("%v: code %d, err %q", args, code, errOut)
		}
	}
}

func TestProfileAssignRefusesAnInvalidFileBeforeAnyPlan(t *testing.T) {
	f := newChangeFixture(t, 0)
	file := filepath.Join(t.TempDir(), "demo.yaml")
	if err := os.WriteFile(file, []byte("format: 1\nadmin:\n  user: demo-admin\n  keys: [demo-key]\n  password: demo-secret-value\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := run(t, "profile", "assign", "base", file, "--confirm")
	if code == 0 || strings.Contains(out+errOut, "demo-secret-value") || len(f.w.calls) != 0 {
		t.Errorf("code %d, out %q, err %q, calls %v", code, out, errOut, f.w.calls)
	}
	if code, _, errOut = run(t, "profile", "assign", "top", file, "--confirm"); code == 0 || len(f.w.calls) != 0 {
		t.Errorf("unknown layer: code %d, err %q", code, errOut)
	}
}

func TestProfileAssignWritesTheFileOnlyWithConfirm(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "etc", "qhost"), 0o750); err != nil {
		t.Fatal(err)
	}
	f := newChangeFixture(t, 0)
	reg := hostchange.NewRegistry()
	if err := hostchange.RegisterProfileActions(reg, hostchange.ProfileHost{Root: root}); err != nil {
		t.Fatal(err)
	}
	changeEnv.registry = func() *hostchange.Registry { return reg }
	changeEnv.exec = hostchange.SystemExecutor{}
	file := filepath.Join(t.TempDir(), "demo.yaml")
	if err := os.WriteFile(file, []byte("format: 1\nupdates:\n  automatic: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(root, profile.Dir, "base.yaml")
	if code, _, errOut := run(t, "profile", "assign", "base", file); code != 2 || !strings.Contains(errOut, "These commands run as root") {
		t.Fatalf("preview: code %d, err %q", code, errOut)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("the preview wrote the file: %v", err)
	}
	if code, _, errOut := run(t, "profile", "assign", "base", file, "--confirm"); code != 0 {
		t.Fatalf("assign: code %d, err %q", code, errOut)
	}
	if data, _ := os.ReadFile(target); !strings.Contains(string(data), "automatic: true") {
		t.Errorf("file holds %q", data)
	}
	if code, _, errOut := run(t, "profile", "unassign", "base", "--confirm"); code != 0 {
		t.Fatalf("unassign: code %d, err %q", code, errOut)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Errorf("the file is still there: %v", err)
	}
	if len(f.audited) != 2 {
		t.Errorf("audited %d changes, want 2", len(f.audited))
	}
}
