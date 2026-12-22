package hostchange

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

// importWorld is a host in a temporary folder: the deploy service, Docker and the folders of the import. fail names the
// step that fails, at cancels the import in a step.
type importWorld struct {
	t      *testing.T
	root   string
	folder string
	file   string
	pass   string
	runner *Runner
	live   bytes.Buffer

	calls   []string
	fail    string
	at      func(step string)
	running context.Context // of the import since it unpacks; an interrupt ends it
	parts   StackImportParts
	ready   error
	checked []bool
	access  bool
	bound   bool
	broken  bool // the service cannot delete the folder at the first attempt
	stuck   bool // the deploy service does not answer when the import is taken back
	volumes map[string]bool
	images  map[string]bool
	mounts  []string

	// into is the source that exists; unclear leaves the stack in it although the commit failed.
	into      string
	unclear   bool
	committed bool

	// eng is the rootless engine of the import; asUser counts what Docker was asked with the rights of its user.
	eng    *RootlessEngine
	asUser int
}

func (w *importWorld) Engine(ctx context.Context, id string) (context.Context, *RootlessEngine, error) {
	if w.eng == nil || id != RootlessPrefix+w.eng.User {
		return ctx, nil, errors.New("no deploy service is set up for " + id)
	}
	return ctx, w.eng, nil
}

func (w *importWorld) step(name string) error {
	w.calls = append(w.calls, name)
	if w.at != nil {
		w.at(name)
	}
	if w.fail != "" && strings.HasPrefix(name, w.fail) {
		return errors.New("the demo " + w.fail + " failed")
	}
	return nil
}

// interrupt sends the signal and returns once the import has it.
func (w *importWorld) interrupt() {
	_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
	testwait.Until(w.t, 10*time.Second, "the interrupt of the import", func() bool { return w.running.Err() != nil })
}

func (w *importWorld) Ready(context.Context) error { return w.ready }
func (w *importWorld) Check(_ context.Context, r StackImportRequest, pass string, service bool) error {
	w.checked = append(w.checked, service)
	if pass != w.pass || r.File != w.file {
		return errors.New("the passphrase does not open the archive")
	}
	return w.step("check")
}

func (w *importWorld) Unpack(ctx context.Context, _ StackImportRequest, _, dir string) (StackImportParts, error) {
	w.running = ctx
	for name, body := range map[string]string{"stack/compose.yaml": "services: {}\n", "stack/secrets.env": "A=1\n", "stack/data/rows": "rows", "settings.yaml": "version: 2\n",
		"volumes/db/f": "v", "dumps/db.sql": "select 1;"} {
		name = filepath.Join(dir, name)
		if err := errors.Join(os.MkdirAll(filepath.Dir(name), 0o777), os.WriteFile(name, []byte(body), 0o666)); err != nil {
			return w.parts, err
		}
	}
	return w.parts, errors.Join(os.Chmod(filepath.Join(dir, "stack"), 0o775), w.step("unpack"))
}

func (w *importWorld) Access(_ context.Context, folder string) (StackImportAccess, error) {
	if _, err := os.Lstat(folder); err != nil {
		w.t.Error("the access comes before the folder")
	}
	w.access = true
	return StackImportAccess{DropIn: true}, w.step("access")
}

func (w *importWorld) Bind(context.Context, string, StackImportParts) error {
	w.bound = true
	return w.step("bind")
}

func (w *importWorld) Load(context.Context, StackImportParts) error {
	w.images["demo/app:1"], w.images["demo/here:1"], w.images["sha256:built"] = true, true, true
	if _, err := os.Lstat(filepath.Join(w.root, "stage")); err == nil {
		w.t.Error("the private folder still takes the space of the images")
	}
	return w.step("load")
}

func (w *importWorld) Start(context.Context, string) (string, error) {
	return "a demo note", w.step("start")
}

func (w *importWorld) Remove(ctx context.Context, r StackImportRequest, stack string, clear func() error) (string, error) {
	folder := r.Folder
	w.calls = append(w.calls, "remove "+stack)
	if ctx.Err() != nil {
		w.t.Error("the way back depends on the context of the import")
	}
	if w.stuck {
		return "", errors.New("the deploy service is not running")
	}
	if r.Into != "" {
		return w.removeInto(r, clear)
	}
	if w.broken {
		if err := clear(); err != nil {
			return "", err
		}
		if _, err := os.Lstat(filepath.Join(folder, "data")); err == nil {
			w.t.Error("clear left the data")
		}
		if _, err := os.Lstat(filepath.Join(folder, ".qatlas")); err != nil {
			w.t.Error("clear took the settings, which the service needs")
		}
	}
	w.bound = false
	return "", nil
}

func (w *importWorld) Revoke(context.Context, string, StackImportAccess) error {
	w.calls = append(w.calls, "revoke")
	w.access = false
	return nil
}

// run is Docker and cp.
func (w *importWorld) run(ctx context.Context, argv ...string) (string, error) {
	line := strings.Join(argv, " ")
	last := argv[len(argv)-1]
	switch {
	case argv[0] == "cp":
		if err := w.step("cp " + filepath.Base(argv[len(argv)-2])); err != nil {
			return "", err
		}
		return runImportCommand(ctx, append([]string{"cp", "-a", "-T"}, argv[len(argv)-2:]...)...)
	case strings.HasPrefix(line, "docker volume ls"):
		out := ""
		for v := range w.volumes {
			out += v + "\n"
		}
		return out, nil
	case strings.HasPrefix(line, "docker volume create"):
		if !strings.Contains(line, "--label com.docker.compose.project=shop --label com.docker.compose.volume=db") {
			w.t.Errorf("labels: %s", line)
		}
		w.volumes[last] = true
		return last, errors.Join(os.MkdirAll(filepath.Join(w.root, "volumes", last, "_data"), 0o755), w.step("volume"))
	case strings.HasPrefix(line, "docker volume inspect"):
		return filepath.Join(w.root, "volumes", last, "_data") + "\n", nil
	case strings.HasPrefix(line, "docker volume rm"):
		delete(w.volumes, last)
		return "", os.RemoveAll(filepath.Join(w.root, "volumes", last))
	case strings.HasPrefix(line, "docker image inspect"):
		if !w.images[last] {
			return "", errors.New("docker: exit status 1: Error response from daemon: No such image: " + last)
		}
		return "sha256:x", nil
	case strings.HasPrefix(line, "docker image ls"):
		if w.images["sha256:built"] {
			return "sha256:built\n", nil
		}
		return "", nil
	case strings.HasPrefix(line, "docker image rm"):
		delete(w.images, last)
		return "", nil
	}
	return "", fmt.Errorf("unexpected command %s", line)
}

func newImportWorld(t *testing.T) *importWorld {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	pass, err := NewStackPassphrase()
	if err != nil {
		t.Fatal(err)
	}
	w := &importWorld{t: t, root: root, folder: filepath.Join(root, "srv", "new", "shop"), file: filepath.Join(root, "shop.tar.age"), pass: pass,
		volumes: map[string]bool{"other_db": true, "my_shop_db": true}, images: map[string]bool{"demo/here:1": true},
		parts: StackImportParts{Stack: "shop", Volumes: []StackImportVolume{{Key: "db", Name: "shop_db"}}, Dumps: []StackDump{{Service: "db", Kind: "postgresql", File: "db.sql"}},
			Images: []string{"demo/app:1", "demo/here:1"}}}
	if err := errors.Join(os.Mkdir(filepath.Join(root, "srv"), 0o755), os.WriteFile(w.file, []byte("archive"), 0o600)); err != nil {
		t.Fatal(err)
	}
	oldEnv, oldImport, oldDocker := importEnv, stackImport, dockerInstalled
	t.Cleanup(func() { importEnv, stackImport, dockerInstalled = oldEnv, oldImport, oldDocker })
	stackImport, dockerInstalled = w, func() bool { return true }
	importEnv = importHost{stage: filepath.Join(root, "stage"), dumps: filepath.Join(root, "dumps"), volumes: filepath.Join(root, "volumes"),
		run: w.run, chown: func(string, int, int) error { return nil }, mounts: func() ([]string, error) { return w.mounts, nil }}
	j, err := OpenJournal(filepath.Join(root, "host", "journal"), os.Getuid())
	if err != nil {
		t.Fatal(err)
	}
	reg := NewRegistry()
	if err := registerStackImportAction(reg); err != nil {
		t.Fatal(err)
	}
	w.runner = &Runner{Registry: reg, Journal: j, Exec: SystemExecutor{}, SudoUID: os.Getuid(), Now: time.Now, Live: &w.live}
	return w
}

func (w *importWorld) apply(extra ...string) (Result, error) {
	in, _ := json.Marshal(StackImportInput{Passphrase: w.pass})
	if w.into != "" {
		extra = append(extra, StackImportInto+w.into)
	}
	if w.eng != nil {
		extra = append(extra, StackImportEngine+RootlessPrefix+w.eng.User)
	}
	res, err := w.runner.Apply(context.Background(), ActionStackImport, append([]string{w.file, w.folder, strings.Repeat("ab", 32)}, extra...), in)
	b, _ := json.Marshal(res)
	files, _ := filepath.Glob(filepath.Join(w.root, "host", "journal", "*"))
	for _, f := range files {
		data, _ := os.ReadFile(f)
		b = append(b, data...)
	}
	if bytes.Contains(append(b, w.live.Bytes()...), []byte(w.pass)) {
		w.t.Error("the passphrase is in the result, the journal or the output")
	}
	return res, err
}

// nothingLeft fails when the import left anything on the host or touched what was there.
func (w *importWorld) nothingLeft() {
	w.t.Helper()
	for _, p := range []string{"stage", "srv/new", "dumps/shop", "volumes/shop_db"} {
		if _, err := os.Lstat(filepath.Join(w.root, p)); !errors.Is(err, fs.ErrNotExist) {
			w.t.Errorf("%s is left", p)
		}
	}
	if w.access || w.bound || w.volumes["shop_db"] || w.images["demo/app:1"] || w.images["sha256:built"] {
		w.t.Errorf("left: access %v, bound %v, volumes %v, images %v", w.access, w.bound, w.volumes, w.images)
	}
	if !w.volumes["other_db"] || !w.volumes["my_shop_db"] || !w.images["demo/here:1"] {
		w.t.Errorf("gone: volumes %v, images %v", w.volumes, w.images)
	}
	if data, err := os.ReadFile(w.file); err != nil || string(data) != "archive" {
		w.t.Error("the archive changed")
	}
}

func TestStackImportMakesTheStackInItsOrder(t *testing.T) {
	w := newImportWorld(t)
	res, err := w.apply()
	if err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("%+v, %v", res, err)
	}
	if want := []string{"check", "unpack", "cp stack", "volume", "cp db", "access", "bind", "load", "start"}; !slices.Equal(w.calls, want) || !slices.Equal(w.checked, []bool{true}) {
		t.Errorf("calls = %q, checked %v", w.calls, w.checked)
	}
	for name, mode := range map[string]fs.FileMode{"": fs.ModeDir | 0o755, "compose.yaml": 0, "data/rows": 0, "secrets.env": 0o600, ".qatlas/qhost/shop.yaml": 0o644, ".qatlas": fs.ModeDir | 0o755} {
		if info, err := os.Lstat(filepath.Join(w.folder, name)); err != nil || mode != 0 && info.Mode() != mode {
			t.Errorf("%s: %v, %v", name, info, err)
		}
	}
	e := res.Entry
	if e.Reversible || !strings.Contains(e.NotReversible, "sudo qhost stack remove") || len(e.Commands) != 1 || !strings.HasSuffix(e.Commands[0], "< <passphrase>") {
		t.Errorf("entry = %+v", e)
	}
}

func TestStackImportFillsTheVolumesAndTidiesUp(t *testing.T) {
	w := newImportWorld(t)
	if _, err := w.apply(); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(w.root, "volumes", "shop_db", "_data", "f")); err != nil || string(data) != "v" {
		t.Errorf("volume: %q, %v", data, err)
	}
	for _, gone := range []string{"stage", "dumps/shop"} {
		if _, err := os.Lstat(filepath.Join(w.root, gone)); err == nil {
			t.Errorf("%s is left", gone)
		}
	}
	if !strings.Contains(w.live.String(), "Starting the stack") || !strings.Contains(w.live.String(), "a demo note") {
		t.Errorf("progress = %q", w.live.String())
	}
}

func TestStackImportTakesEverythingBackAfterEveryStep(t *testing.T) {
	for _, step := range []string{"unpack", "cp stack", "volume", "cp db", "access", "bind", "load", "start"} {
		for _, broken := range []bool{false, true} {
			w := newImportWorld(t)
			w.fail, w.broken = step, broken
			res, err := w.apply()
			if err != nil || res.Entry.Result != ResultFailed || !strings.Contains(res.Entry.Error, "the demo "+step+" failed") || !strings.Contains(res.Entry.Error, "nothing is left") {
				t.Fatalf("%s: %+v, %v", step, res, err)
			}
			if strings.Contains(res.Entry.Error, "no step of this change") {
				t.Errorf("%s: the runner adds its own account: %s", step, res.Entry.Error)
			}
			asked := slices.Contains([]string{"bind", "load", "start"}, step)
			if slices.Contains(w.calls, "remove shop") != asked {
				t.Errorf("%s: calls %q", step, w.calls)
			}
			w.nothingLeft()
		}
	}
}

func TestStackImportTakesEverythingBackAfterASignal(t *testing.T) {
	for _, step := range []string{"unpack", "cp stack", "bind", "start"} {
		w := newImportWorld(t)
		w.at = func(s string) {
			if s == step {
				w.interrupt()
				if step == "start" {
					w.fail = "start"
				}
			}
		}
		res, err := w.apply()
		if err != nil || res.Entry.Result != ResultFailed || !strings.Contains(res.Entry.Error, "interrupted") {
			t.Fatalf("%s: %+v, %v", step, res, err)
		}
		w.nothingLeft()
	}
}

func TestStackImportNamesWhatItCouldNotTakeBack(t *testing.T) {
	w := newImportWorld(t)
	w.fail, w.stuck = "load", true
	res, _ := w.apply()
	for _, want := range []string{"the demo load failed", "deploy service is not running", "sudo qhost stack remove shop", "sudo qhost source remove " + w.folder, "sudo rm -r " + w.folder, "docker volume rm shop_db"} {
		if !strings.Contains(res.Entry.Error, want) {
			t.Errorf("%q is missing in %s", want, res.Entry.Error)
		}
	}
	if _, err := os.Lstat(filepath.Join(w.folder, "data/rows")); err != nil || !w.volumes["shop_db"] {
		t.Error("the data went although the stack may run on it")
	}

	w = newImportWorld(t)
	w.fail, w.mounts = "access", []string{"/", filepath.Join(w.folder, "data")}
	res, _ = w.apply()
	if !strings.Contains(res.Entry.Error, "this is left: the folder "+w.folder) || !strings.Contains(res.Entry.Error, "mounted") || w.volumes["shop_db"] {
		t.Errorf("a mount: %s", res.Entry.Error)
	}
}

func TestStackImportRefusesBeforeItMakesAnything(t *testing.T) {
	for name, tc := range map[string]struct {
		prepare func(w *importWorld)
		want    string
	}{
		"the folder exists":  {func(w *importWorld) { _ = os.MkdirAll(w.folder, 0o755) }, "exists already"},
		"a link above it":    {func(w *importWorld) { _ = os.Symlink(w.root, filepath.Join(w.root, "srv", "new")) }, "leads through a link"},
		"the preview blocks": {func(w *importWorld) { w.fail = "check" }, "the demo check failed"},
		"no Docker":          {func(*importWorld) { dockerInstalled = func() bool { return false } }, "software install docker"},
		"no deploy service":  {func(w *importWorld) { w.ready = errors.New("not running") }, "--enable-deploy"},
	} {
		w := newImportWorld(t)
		tc.prepare(w)
		_, err := w.apply()
		var refused *RefusedError
		if !errors.As(err, &refused) || !strings.Contains(err.Error(), tc.want) || slices.Contains(w.calls, "unpack") {
			t.Errorf("%s: %v, calls %q", name, err, w.calls)
		}
	}
}

func TestStackImportNeverTouchesWhatCameUpMeanwhile(t *testing.T) {
	w := newImportWorld(t)
	w.at = func(s string) {
		if s == "unpack" {
			w.volumes["shop_db"] = true
		}
	}
	res, _ := w.apply()
	if !strings.Contains(res.Entry.Error, "the volume shop_db exists already") || !w.volumes["shop_db"] {
		t.Errorf("a volume: %s, %v", res.Entry.Error, w.volumes)
	}
	w = newImportWorld(t)
	w.at = func(s string) {
		if s == "unpack" {
			_ = os.MkdirAll(filepath.Join(w.folder, "mine"), 0o755)
		}
	}
	res, _ = w.apply()
	if _, err := os.Lstat(filepath.Join(w.folder, "mine")); err != nil || !strings.Contains(res.Entry.Error, "exists already") {
		t.Errorf("a folder: %s, %v", res.Entry.Error, err)
	}
}

func TestStackImportSetsUpAMissingDeployServiceOnlyWhenAsked(t *testing.T) {
	w := newImportWorld(t)
	exec := &recordingExec{}
	w.runner.Exec = exec
	w.ready = errors.New("not running")
	if res, err := w.apply(StackImportEnableDeploy); err != nil || len(res.Entry.Commands) != 3 || !strings.Contains(res.Entry.Commands[0], "deploy-service setup") || !slices.Equal(w.checked, []bool{false}) {
		t.Errorf("%+v, %v, checked %v", res, err, w.checked)
	}
	w.ready, exec.ran = nil, nil
	if res, err := w.apply(StackImportEnableDeploy); err != nil || len(res.Entry.Commands) != 1 {
		t.Errorf("with a deploy service: %+v, %v", res, err)
	}
	for _, args := range [][]string{{"x"}, {StackImportEnableDeploy, "x"}} {
		if _, err := w.apply(args...); err == nil {
			t.Errorf("%q was taken", args)
		}
	}
}

type recordingExec struct{ ran []string }

func (e *recordingExec) Run(_ context.Context, c Command) ([]byte, error) {
	e.ran = append(e.ran, c.Display())
	return nil, nil
}
