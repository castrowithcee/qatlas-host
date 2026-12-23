package service_test

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-kit/docker"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/service"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
	"github.com/castrowithcee/qatlas-host/internal/stacksize"
)

// volumeEngine knows the volume pgdata of demo-stack and where its folder lies.
type volumeEngine struct{ noEngine }

func (volumeEngine) VolumeNames(context.Context, stacks.Stack) (map[string]string, error) {
	return map[string]string{"pgdata": "demo-stack_pgdata"}, nil
}
func (volumeEngine) VolumeMountpoint(_ context.Context, name string) (string, error) {
	return "/var/lib/docker/volumes/" + name + "/_data", nil
}

// fakeLoad stands in for docker exec with standard input: it records the container, the name of the script and what
// it read.
type fakeLoad struct {
	mu    sync.Mutex
	calls []string
}

func (f *fakeLoad) load(_ context.Context, container string, argv []string, in io.Reader) error {
	b, err := io.ReadAll(in)
	f.mu.Lock()
	f.calls = append(f.calls, container+" "+argv[len(argv)-1]+" "+string(b))
	f.mu.Unlock()
	return err
}

func withDumpLoad() func(*service.Config) {
	return func(c *service.Config) { c.DumpLoad = (&fakeLoad{}).load }
}

const restoreCompose = "services:\n  db:\n    image: postgres:16\n    volumes:\n      - pgdata:/var/lib/postgresql/data\n" +
	"  app:\n    image: registry.example.test/demo/app:1\n    volumes:\n      - ./data:/srv/app\nvolumes:\n  pgdata:\n"

func restoreHarness(t *testing.T, fd *fakeDocker, f *fakeLoad) *harness {
	t.Helper()
	store, err := stacksize.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sizes := stacksize.New(&stacksize.Measurer{Engine: volumeEngine{}}, store, slog.New(slog.NewTextHandler(io.Discard, nil)))
	return boundWith(t, nil, map[string]string{"demo-stack/compose.yaml": restoreCompose, "demo-stack/data/blob": "x"}, withDocker(fd),
		func(c *service.Config) { c.Sizes, c.DumpLoad = sizes, f.load })
}

func TestRestorePartsNameTheFoldersVolumesAndDatabasesOfTheStack(t *testing.T) {
	fd := &fakeDocker{}
	h := restoreHarness(t, fd, &fakeLoad{})
	demo := filepath.Join(h.dir, "demo-stack")
	fd.list = []docker.Container{
		dbContainer("0000000000c1", "demo-stack", "db", "postgres:16", demo),
		dbContainer("0000000000c2", "demo-stack", "app", "registry.example.test/demo/app:1", demo),
		dbContainer("0000000000c3", "other", "db", "mariadb:11", "/srv/other"),
	}
	var res control.RestoreParts
	if err := h.call(control.BackupRestorePartsCommand, control.RestorePartsArgs{Stack: "demo-stack"}, &res); err != nil {
		t.Fatal(err)
	}
	if res.Way != control.DumpWayDump || !slices.Equal(res.Folders, []string{filepath.Join(demo, "data")}) {
		t.Errorf("way and folders: %+v", res)
	}
	if want := []control.RestoreVolume{{Name: "demo-stack_pgdata", Mountpoint: "/var/lib/docker/volumes/demo-stack_pgdata/_data"}}; !slices.Equal(res.Volumes, want) {
		t.Errorf("volumes %+v", res.Volumes)
	}
	if want := []control.RestoreDump{{Service: "db", Kind: "postgresql", File: "db.sql"}}; !slices.Equal(res.Dumps, want) {
		t.Errorf("dumps %+v", res.Dumps)
	}
	if res.AnonymousVolumes {
		t.Error("a stack without anonymous volumes is said to have some")
	}
	anon := strings.Repeat("ab", 32)
	fd.details = map[string]docker.Details{"0000000000c1": {Container: fd.list[0], Mounts: []docker.Mount{{Type: "volume", Name: anon}}},
		"0000000000c3": {Container: fd.list[2], Mounts: []docker.Mount{{Type: "volume", Name: anon}}}}
	if err := h.call(control.BackupRestorePartsCommand, control.RestorePartsArgs{Stack: "demo-stack"}, &res); err != nil || !res.AnonymousVolumes {
		t.Errorf("the anonymous volume of the database is not named: %v %+v", err, res)
	}
	if err := h.call(control.BackupRestorePartsCommand, control.RestorePartsArgs{Stack: "no-such"}, &res); codeOf(t, err) != control.CodeNoSuchStack {
		t.Errorf("an unknown stack: %v", err)
	}
	if err := h.call(control.BackupRestorePartsCommand, control.RestorePartsArgs{Stack: "../demo-stack"}, &res); codeOf(t, err) != control.CodeInvalid {
		t.Errorf("a path as stack: %v", err)
	}
}

func TestDumpLoadStartsTheDatabaseAndFeedsItTheStagedDump(t *testing.T) {
	fd := &fakeDocker{details: map[string]docker.Details{}}
	f := &fakeLoad{}
	h := restoreHarness(t, fd, f)
	demo := filepath.Join(h.dir, "demo-stack")
	db := dbContainer("0000000000c1", "demo-stack", "db", "postgres:16", demo)
	db.State = "exited"
	fd.list = []docker.Container{db, dbContainer("0000000000c2", "demo-stack", "app", "registry.example.test/demo/app:1", demo)}
	args := control.DumpLoadArgs{Stack: "demo-stack", Service: "db"}
	var res control.DumpLoadArgs
	if err := h.call(control.BackupDumpLoadCommand, args, &res); codeOf(t, err) != control.CodeNoSuchBackup {
		t.Fatalf("without a staged dump: %v", err)
	}
	stage := filepath.Join(h.state, "restore", "demo-stack")
	if err := os.MkdirAll(stage, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "db.sql"), []byte("-- the dump"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := h.call(control.BackupDumpLoadCommand, args, &res); err != nil {
		t.Fatal(err)
	}
	if res.Kind != "postgresql" || !slices.Equal(f.calls, []string{"0000000000c1 qhost-load -- the dump"}) {
		t.Errorf("answer %+v, loads %q", res, f.calls)
	}
	if !slices.Contains(fd.calls(), "start 0000000000c1") {
		t.Errorf("the stopped database was not started first: %q", fd.calls())
	}
	for _, bad := range []control.DumpLoadArgs{{Stack: "demo-stack", Service: "app"}, {Stack: "demo-stack", Service: "../db"}} {
		if err := h.call(control.BackupDumpLoadCommand, bad, &res); codeOf(t, err) != control.CodeInvalid {
			t.Errorf("%+v: %v", bad, err)
		}
	}
	if err := os.Remove(filepath.Join(stage, "db.sql")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(t.TempDir(), "elsewhere"), filepath.Join(stage, "db.sql")); err != nil {
		t.Fatal(err)
	}
	if err := h.call(control.BackupDumpLoadCommand, args, &res); codeOf(t, err) != control.CodeNoSuchBackup {
		t.Errorf("a link was followed: %v", err)
	}
}

func TestDumpLoadAsksAnEngineAgainThatDoesNotAnswerInTime(t *testing.T) {
	for name, tc := range map[string]struct {
		slowStarts, slowWaits, starts int
		code                          string
	}{
		"late start":     {slowStarts: 2, starts: 3},
		"late wait":      {slowWaits: 2, starts: 1},
		"no answer ever": {slowStarts: 9, starts: 3, code: control.CodeDockerTimeout},
	} {
		waits := 0
		fd := &fakeDocker{details: map[string]docker.Details{}, slowActs: tc.slowStarts}
		fd.waitFn = func(context.Context) ([]docker.WaitResult, error) {
			if waits++; waits <= tc.slowWaits {
				return nil, &docker.Error{Code: output.CodeTimeout, Message: "x"}
			}
			return []docker.WaitResult{{OK: true}}, nil
		}
		f := &fakeLoad{}
		h := restoreHarness(t, fd, f)
		db := dbContainer("0000000000c1", "demo-stack", "db", "postgres:16", filepath.Join(h.dir, "demo-stack"))
		db.State = "exited"
		fd.list = []docker.Container{db}
		stage := filepath.Join(h.state, "restore", "demo-stack")
		if err := os.MkdirAll(stage, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(stage, "db.sql"), []byte("-- the dump"), 0o600); err != nil {
			t.Fatal(err)
		}
		err := h.call(control.BackupDumpLoadCommand, control.DumpLoadArgs{Stack: "demo-stack", Service: "db"}, &control.DumpLoadArgs{})
		if tc.code == "" && (err != nil || len(f.calls) != 1) || tc.code != "" && (codeOf(t, err) != tc.code || len(f.calls) != 0) {
			t.Errorf("%s: error %v, loads %q", name, err, f.calls)
		}
		if n := len(fd.calls()); n != tc.starts {
			t.Errorf("%s: %d starts, want %d", name, n, tc.starts)
		}
	}
}
