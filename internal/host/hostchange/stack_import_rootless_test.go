package hostchange

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/ownermap"
)

// rootlessWorld makes the import of w one into the rootless engine of alice, who has the numbers of whoever runs the
// test. rootPlace says that only root can change the folders above the stack.
func rootlessWorld(t *testing.T, w *importWorld, rootPlace bool) *importWorld {
	t.Helper()
	if os.Getuid() == 0 {
		t.Skip("root owns its files as 0, which no rootless engine holds")
	}
	ids := idsOf(t, fmt.Sprintf("0:%d:1", os.Getuid()), fmt.Sprintf("0:%d:1", os.Getgid()))
	w.eng = &RootlessEngine{User: "alice", Volumes: filepath.Join(w.root, "volumes"), IDs: ids}
	oldEngine, oldOnly := inEngine, rootOnly
	t.Cleanup(func() { inEngine, rootOnly = oldEngine, oldOnly })
	rootOnly = func(fs.FileInfo) bool { return rootPlace }
	inEngine = w.inEngine
	dockerInstalled = func() bool { return false }
	importEnv.run = func(_ context.Context, argv ...string) (string, error) {
		t.Errorf("root ran %q", argv)
		return "", errors.New("as root")
	}
	importEnv.runAs = func(uid, gid int) func(context.Context, ...string) (string, error) {
		if uid != os.Getuid() || gid != os.Getgid() {
			t.Errorf("Docker is asked as %d:%d", uid, gid)
		}
		w.asUser++
		return w.run
	}
	return w
}

// state is where a path of the state folder of the instance lies in the test.
func (w *importWorld) state(p string) string {
	if rel, ok := strings.CutPrefix(p, rootlessState("alice")+"/"); ok {
		return filepath.Join(w.root, "state", rel)
	}
	return p
}

// inEngine does the job without a namespace; the owners of the stream are checked, not given.
func (w *importWorld) inEngine(ctx context.Context, n ownermap.Namespace, job string, folders []string, feed func(io.Writer) error) error {
	if !n.Equal(w.eng.IDs) {
		w.t.Errorf("the job %s runs in another range", job)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	for _, f := range folders {
		dir := w.state(f)
		var err error
		switch job {
		case ownermap.JobPlace:
			if err = w.step("place " + strings.Replace(filepath.Base(dir), "_data", "volume", 1)); err == nil {
				err = w.untar(dir, feed)
			}
		default:
			err = map[string]func(string) error{ownermap.JobClear: ownermap.Clear, ownermap.JobCheck: ownermap.Writable, ownermap.JobStrip: ownermap.Strip,
				ownermap.JobWithdraw: ownermap.Withdraw, ownermap.JobPrune: ownermap.Prune}[job](dir)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (w *importWorld) untar(dir string, feed func(io.Writer) error) error {
	var b bytes.Buffer
	if err := errors.Join(feed(&b), os.RemoveAll(dir), os.MkdirAll(dir, 0o755)); err != nil {
		return err
	}
	tr := tar.NewReader(&b)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if h.Uid != 0 || h.Gid != 0 {
			w.t.Errorf("%s belongs to %d:%d in the containers", h.Name, h.Uid, h.Gid)
		}
		name := filepath.Join(dir, h.Name)
		if h.Typeflag == tar.TypeDir {
			err = errors.Join(os.MkdirAll(name, 0o755), os.Chmod(name, fs.FileMode(h.Mode).Perm()|0o700))
		} else {
			data, rerr := io.ReadAll(tr)
			err = errors.Join(rerr, os.WriteFile(name, data, fs.FileMode(h.Mode).Perm()))
		}
		if err != nil {
			return err
		}
	}
}

func (w *importWorld) rootlessNothingLeft() {
	w.t.Helper()
	w.nothingLeft()
	if _, err := os.Lstat(w.state(RootlessStageDir("alice", "shop"))); !errors.Is(err, fs.ErrNotExist) {
		w.t.Error("the dumps are left")
	}
}

// rootlessFolder checks the order of the steps and the folder of a stack that came in.
func (w *importWorld) rootlessFolder() {
	w.t.Helper()
	if want := []string{"check", "unpack", "place shop", "volume", "place volume", "place shop", "access", "bind", "load", "start"}; !slices.Equal(w.calls, want) {
		w.t.Errorf("calls = %q", w.calls)
	}
	for name, mode := range map[string]fs.FileMode{"compose.yaml": 0, "data/rows": 0, "secrets.env": 0o600, ".qatlas/qhost/shop.yaml": 0o644} {
		if info, err := os.Lstat(filepath.Join(w.folder, name)); err != nil || mode != 0 && info.Mode() != mode {
			w.t.Errorf("%s: %v, %v", name, info, err)
		}
	}
}

func TestAnImportIntoARootlessEngineWritesOnlyThroughIt(t *testing.T) {
	for _, rootPlace := range []bool{true, false} {
		w := rootlessWorld(t, newImportWorld(t), rootPlace)
		dumps := ""
		w.at = func(s string) {
			if s == "load" {
				b, _ := os.ReadFile(w.state(RootlessStageDir("alice", "shop") + "/db.sql"))
				dumps = string(b)
			}
		}
		res, err := w.apply()
		if err != nil || res.Entry.Result != ResultApplied {
			t.Fatalf("%+v, %v", res, err)
		}
		w.rootlessFolder()
		if _, err := os.Lstat(filepath.Join(w.root, "volumes/shop_db/_data/f")); err != nil || dumps != "select 1;" || w.asUser != 1 {
			t.Errorf("volume %v, dump %q, asked %d times as the user", err, dumps, w.asUser)
		}
		if _, err := os.Lstat(w.state(RootlessStageDir("alice", "shop"))); err == nil {
			t.Error("the dumps are left")
		}
		e := res.Entry
		if !strings.Contains(e.Sentence, "rootless engine of alice") || strings.Contains(e.NotReversible, "stack remove") || !strings.Contains(e.Commands[0], "engine=rootless:alice") {
			t.Errorf("entry = %+v", e)
		}
	}
}

func TestAnImportIntoARootlessEngineIsTakenBackAfterEveryStep(t *testing.T) {
	for _, into := range []bool{false, true} {
		for _, rootPlace := range []bool{true, false} {
			for _, step := range []string{"unpack", "place shop", "volume", "place volume", "place .qhost-import", "label", "commit", "access", "bind", "load", "start"} {
				for _, broken := range []bool{false, true} {
					name := fmt.Sprintf("into %v, root %v, %s, broken %v", into, rootPlace, step, broken)
					w := newImportWorld(t)
					if into {
						w = newIntoWorld(t)
					}
					w = rootlessWorld(t, w, rootPlace)
					w.fail, w.broken = step, broken
					res, err := w.apply()
					if err != nil {
						t.Fatalf("%s: %v", name, err)
					}
					if !slices.Contains(w.calls, step) {
						continue // not a step of this import
					}
					if res.Entry.Result != ResultFailed || !strings.Contains(res.Entry.Error, "the demo "+step+" failed") || step != "place shop" && !strings.Contains(res.Entry.Error, "nothing is left") {
						t.Fatalf("%s: %+v", name, res)
					}
					if step != "place shop" || !rootPlace {
						w.rootlessNothingLeft()
					}
					if into {
						w.sourceUntouched()
					}
				}
			}
		}
	}
}

func TestAnImportIntoARootlessEngineIsTakenBackAfterASignal(t *testing.T) {
	for _, step := range []string{"unpack", "place volume", "bind", "load"} {
		w := rootlessWorld(t, newImportWorld(t), true)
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
		w.rootlessNothingLeft()
	}
}

func TestAnImportIntoARootlessEngineNamesWhatItCouldNotTakeBack(t *testing.T) {
	w := rootlessWorld(t, newImportWorld(t), true)
	w.fail, w.stuck = "load", true
	res, _ := w.apply()
	socket := fmt.Sprintf("docker -H unix:///run/user/%d/docker.sock ", os.Getuid())
	for _, want := range []string{"rootless:alice did not remove the stack", "sudo -u alice " + socket + "compose -p shop down -v", "sudo qhost source remove " + w.folder, socket + "volume rm shop_db"} {
		if !strings.Contains(res.Entry.Error, want) {
			t.Errorf("%q is missing in %s", want, res.Entry.Error)
		}
	}
	if _, err := os.Lstat(filepath.Join(w.folder, "data/rows")); err != nil || !w.volumes["shop_db"] || strings.Contains(res.Entry.Error, "stack remove") {
		t.Errorf("the data went although the stack may run on it: %s", res.Entry.Error)
	}
}

func TestAnImportIntoARootlessEngineRefusesBeforeItMakesAnything(t *testing.T) {
	for name, tc := range map[string]struct {
		prepare func(w *importWorld)
		want    string
	}{
		"no such engine":       {func(w *importWorld) { w.eng = &RootlessEngine{User: "bob"}; stackImport = otherEngine{w} }, "deploy-service setup --rootless"},
		"no deploy service":    {func(w *importWorld) { w.ready = errors.New("not running") }, "cannot be asked: not running"},
		"a folder of somebody": {func(w *importWorld) { _ = os.Chmod(filepath.Join(w.root, "srv"), 0o500) }, "cannot get the folder"},
		"the folder exists":    {func(w *importWorld) { _ = os.MkdirAll(w.folder, 0o755) }, "exists already"},
		"the preview blocks":   {func(w *importWorld) { w.fail = "check" }, "the demo check failed"},
	} {
		w := rootlessWorld(t, newImportWorld(t), false)
		tc.prepare(w)
		_, err := w.apply()
		var refused *RefusedError
		if !errors.As(err, &refused) || !strings.Contains(err.Error(), tc.want) || slices.Contains(w.calls, "unpack") {
			t.Errorf("%s: %v, calls %q", name, err, w.calls)
		}
	}
	sum := strings.Repeat("ab", 32)
	for _, args := range [][]string{{StackImportEnableDeploy, "engine=rootless:alice"}, {"engine=system"}, {"engine=rootless:"}, {"engine=rootless:a b"}, {"engine=rootless:alice", "engine=rootless:alice"}} {
		if _, _, err := parseStackImport(append([]string{"/x.tar.age", "/srv/shop", sum}, args...)); err == nil {
			t.Errorf("%q was taken", args)
		}
	}
	r, _, err := parseStackImport([]string{"/x.tar.age", "/srv/stacks/shop", sum, "into=/srv/stacks", "engine=rootless:alice"})
	if err != nil || r.Into != "/srv/stacks" || r.Engine != "rootless:alice" {
		t.Errorf("%+v, %v", r, err)
	}
}

type otherEngine struct{ *importWorld }

func (otherEngine) Engine(ctx context.Context, _ string) (context.Context, *RootlessEngine, error) {
	return ctx, nil, errors.New("no deploy service is set up")
}

// An owner that is not one of the engine ends the import although the archive was let through.
func TestTheStageOfAnImportIsReadOnceMore(t *testing.T) {
	w := rootlessWorld(t, newImportWorld(t), true)
	w.eng.IDs = idsOf(t, "0:1200:1,1:300000:65536", "0:1200:1,1:300000:65536")
	importEnv.runAs = func(int, int) func(context.Context, ...string) (string, error) { return w.run }
	res, err := w.apply()
	if err != nil || res.Entry.Result != ResultFailed || !strings.Contains(res.Entry.Error, "is outside the range") || slices.Contains(w.calls, "volume") {
		t.Errorf("%+v, %v", res, err)
	}
	w.rootlessNothingLeft()
}
