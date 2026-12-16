package hostchange

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// newIntoWorld is an importWorld whose import goes into the source w.into, which has a stack of its own.
func newIntoWorld(t *testing.T) *importWorld {
	t.Helper()
	w := newImportWorld(t)
	w.into = filepath.Join(w.root, "srv", "stacks")
	w.folder = filepath.Join(w.into, "shop")
	if err := errors.Join(os.MkdirAll(filepath.Join(w.into, "blog"), 0o755), os.WriteFile(filepath.Join(w.into, "blog", "compose.yaml"), []byte("blog"), 0o644)); err != nil {
		t.Fatal(err)
	}
	return w
}

func (w *importWorld) Label(_ context.Context, source, dir string) error {
	if source != w.into || dir != filepath.Join(w.into, StackImportPlace, "shop") {
		w.t.Errorf("labels of %s by the rule of %s", dir, source)
	}
	return w.step("label")
}

// Commit takes the stack out of the hidden folder as the deploy service does, and puts it back when it fails.
func (w *importWorld) Commit(_ context.Context, r StackImportRequest, _ StackImportParts) (string, error) {
	place := filepath.Join(r.Into, StackImportPlace)
	if _, err := os.Lstat(r.Folder); !errors.Is(err, fs.ErrNotExist) {
		w.t.Error("the folder is in the source before the deploy service took it")
	}
	if data, err := os.ReadFile(filepath.Join(place, ".gitignore")); err != nil || string(data) != "*\n" {
		w.t.Errorf("git sees the hidden folder: %q, %v", data, err)
	}
	if !w.volumes["shop_db"] {
		w.t.Error("the files came before the volumes")
	}
	if _, err := os.Lstat(filepath.Join(place, StackImportSettings)); err != nil {
		w.t.Error(err)
	}
	err := w.step("commit")
	if err == nil || w.unclear {
		if merr := os.Rename(filepath.Join(place, "shop"), r.Folder); merr != nil {
			w.t.Error(merr)
		}
	}
	if err != nil {
		return "", err
	}
	w.committed = true
	return "c0ffee", nil
}

func (w *importWorld) removeInto(r StackImportRequest, clear func() error) (string, error) {
	if _, err := os.Lstat(filepath.Join(r.Into, StackImportPlace)); err == nil {
		w.t.Error("the deploy service could still take the folder")
	}
	if w.broken {
		if err := clear(); err != nil {
			return "", err
		}
	}
	if err := os.RemoveAll(r.Folder); err != nil {
		return "", err
	}
	if !w.committed {
		return "", nil
	}
	w.committed = false
	return "beef00", nil
}

// sourceUntouched fails when the source has anything but what it had.
func (w *importWorld) sourceUntouched() {
	w.t.Helper()
	entries, err := os.ReadDir(w.into)
	if err != nil || len(entries) != 1 || entries[0].Name() != "blog" {
		w.t.Errorf("the source holds %v, %v", entries, err)
	}
	if data, _ := os.ReadFile(filepath.Join(w.into, "blog", "compose.yaml")); string(data) != "blog" {
		w.t.Error("the other stack changed")
	}
}

func TestStackImportIntoASourceCopiesTheFilesLast(t *testing.T) {
	w := newIntoWorld(t)
	res, err := w.apply()
	if err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("%+v, %v", res, err)
	}
	if want := []string{"check", "unpack", "volume", "cp db", "cp stack", "cp settings.yaml", "label", "commit", "load", "start"}; !slices.Equal(w.calls, want) {
		t.Errorf("calls = %q", w.calls)
	}
	for name, mode := range map[string]fs.FileMode{"": fs.ModeDir | 0o755, "secrets.env": 0o600, "data/rows": 0} {
		if info, err := os.Lstat(filepath.Join(w.folder, name)); err != nil || mode != 0 && info.Mode() != mode {
			t.Errorf("%s: %v, %v", name, info, err)
		}
	}
	for _, p := range []string{filepath.Join(w.folder, ".qatlas"), filepath.Join(w.into, StackImportPlace), filepath.Join(w.root, "stage"), filepath.Join(w.root, "dumps/shop")} {
		if _, err := os.Lstat(p); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s is there", p)
		}
	}
	if e := res.Entry; !strings.Contains(e.NotReversible, "commits its removal") || strings.Contains(e.NotReversible, "source remove") {
		t.Errorf("entry = %+v", e)
	}
}

func TestStackImportIntoASourceIsTakenBackAfterEveryStep(t *testing.T) {
	for _, step := range []string{"unpack", "volume", "cp db", "cp stack", "cp settings.yaml", "label", "commit", "load", "start"} {
		for _, broken := range []bool{false, true} {
			w := newIntoWorld(t)
			w.fail, w.broken = step, broken
			res, err := w.apply()
			if err != nil || res.Entry.Result != ResultFailed || !strings.Contains(res.Entry.Error, "the demo "+step+" failed") || !strings.Contains(res.Entry.Error, "nothing is left") {
				t.Fatalf("%s: %+v, %v", step, res, err)
			}
			committed := step == "load" || step == "start"
			if slices.Contains(w.calls, "remove shop") != committed || strings.Contains(res.Entry.Error, "the commit c0ffee of the import and the commit beef00, which reverts it") != committed {
				t.Errorf("%s: calls %q, %s", step, w.calls, res.Entry.Error)
			}
			w.sourceUntouched()
			w.nothingLeft()
		}
	}
}

func TestStackImportTakesBackACommitNobodyIsSureOf(t *testing.T) {
	w := newIntoWorld(t)
	w.fail, w.unclear = "commit", true
	res, _ := w.apply()
	if !strings.Contains(res.Entry.Error, "nothing is left") || !slices.Contains(w.calls, "remove shop") {
		t.Errorf("%s, calls %q", res.Entry.Error, w.calls)
	}
	w.sourceUntouched()
	w.nothingLeft()

	w = newIntoWorld(t)
	w.fail, w.unclear, w.stuck = "commit", true, true
	res, _ = w.apply()
	for _, want := range []string{"the demo commit failed", "deploy service is not running", "sudo qhost stack remove shop", "docker volume rm shop_db", w.folder} {
		if !strings.Contains(res.Entry.Error, want) {
			t.Errorf("%q is missing in %s", want, res.Entry.Error)
		}
	}
	if strings.Contains(res.Entry.Error, "source remove") || strings.Contains(res.Entry.Error, "rm -r") {
		t.Errorf("the advice goes against the source: %s", res.Entry.Error)
	}
	if _, err := os.Lstat(filepath.Join(w.folder, "data/rows")); err != nil || !w.volumes["shop_db"] {
		t.Error("the data went although the stack may run on it")
	}
}

func TestStackImportIntoASourceIsTakenBackAfterASignal(t *testing.T) {
	for _, step := range []string{"cp stack", "commit", "load"} {
		w := newIntoWorld(t)
		w.at = func(s string) {
			if s == step {
				_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
				time.Sleep(50 * time.Millisecond)
			}
		}
		res, err := w.apply()
		if err != nil || res.Entry.Result != ResultFailed || !strings.Contains(res.Entry.Error, "interrupted") {
			t.Fatalf("%s: %+v, %v", step, res, err)
		}
		w.sourceUntouched()
		w.nothingLeft()
	}
}

func TestStackImportIntoASourceRefusesBeforeItMakesAnything(t *testing.T) {
	w := newIntoWorld(t)
	w.ready = errors.New("not running")
	if _, err := w.apply(); err == nil || strings.Contains(err.Error(), "--enable-deploy") || !strings.Contains(err.Error(), "which has the source") {
		t.Errorf("without a deploy service: %v", err)
	}
	w = newIntoWorld(t)
	if err := os.Mkdir(w.folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := w.apply(); err == nil || !strings.Contains(err.Error(), "exists already") {
		t.Errorf("a folder that is there: %v", err)
	}
	sum := strings.Repeat("ab", 32)
	for _, args := range [][]string{{"/x.tar.age", "/srv/stacks/shop", sum, StackImportEnableDeploy, "into=/srv/stacks"}, {"/x.tar.age", "/srv/stacks/shop", sum, "into=/srv/other"},
		{"/x.tar.age", "/srv/stacks/shop", sum, "into=stacks"}, {"/x.tar.age", "/srv/stacks/shop", sum, "into="}} {
		if _, _, err := parseStackImport(args); err == nil {
			t.Errorf("%q was taken", args)
		}
	}
}
