package service_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/compose"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/service"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
	"github.com/castrowithcee/qatlas-host/internal/stacksize"
)

// exportHost is the host of the export tests: the deployer, the containers, the dumps and the volumes of the stack web
// in one, so that the order of what happens to them is one list.
type exportHost struct {
	fakeDeployer
	fakeDocker
	emu    sync.Mutex
	events []string
	// up says which services run; fail names events that fail.
	up   map[string]bool
	fail map[string]bool
	dir  string
	vols []compose.StackVolume
}

func (x *exportHost) event(e string) error {
	x.emu.Lock()
	defer x.emu.Unlock()
	x.events = append(x.events, e)
	if x.fail[e] {
		return errors.New("the demo " + e + " failed")
	}
	return nil
}

func (x *exportHost) set(on bool, services ...string) {
	x.emu.Lock()
	defer x.emu.Unlock()
	for _, s := range services {
		x.up[s] = on
	}
}

func (x *exportHost) got() []string {
	x.emu.Lock()
	defer x.emu.Unlock()
	return slices.Clone(x.events)
}

func (x *exportHost) List(context.Context) ([]docker.Container, error) {
	x.emu.Lock()
	defer x.emu.Unlock()
	images := map[string]string{"app": "registry.example.test/demo/app:1.0", "db": "postgres:16", "worker": "registry.example.test/demo/worker:1.0"}
	var out []docker.Container
	for _, s := range []string{"app", "db", "worker"} {
		c := dbContainer("c-"+s, "web", s, images[s], filepath.Join(x.dir, "web"))
		if !x.up[s] {
			c.State = "exited"
		}
		out = append(out, c)
	}
	return out, nil
}

func (x *exportHost) Stop(_ context.Context, st stacks.Stack, _ *engine.Log) error {
	err := x.event("stop " + st.Name)
	if err == nil {
		x.set(false, "app", "db", "worker")
	}
	return err
}

func (x *exportHost) Start(_ context.Context, st stacks.Stack, _ *engine.Log) error {
	err := x.event("start " + st.Name)
	if err == nil {
		x.set(true, "app", "db", "worker")
	}
	return err
}

func (x *exportHost) StopServices(_ context.Context, _ stacks.Stack, services []string, _ compose.Logger) error {
	err := x.event("stop services " + strings.Join(services, ","))
	if err == nil {
		x.set(false, services...)
	}
	return err
}

func (x *exportHost) dump(_ context.Context, container string, _ []string, out io.Writer) error {
	if err := x.event("dump " + container); err != nil {
		return err
	}
	_, err := io.WriteString(out, "dump of "+container)
	return err
}

// exportEngineFake names the volumes and the images of the stack.
type exportEngineFake struct {
	noEngine
	x *exportHost
}

func (exportEngineFake) ImageRefs(context.Context, stacks.Stack) ([]string, error) {
	return []string{"postgres:16"}, nil
}
func (exportEngineFake) ImageArch(context.Context, string) (string, error) { return "linux/amd64", nil }
func (exportEngineFake) ImageFingerprint(context.Context, string) (compose.ImageFingerprint, error) {
	return compose.ImageFingerprint{ID: "sha256:demo", Digests: []string{"postgres@sha256:demo"}, Architecture: "linux/amd64"}, nil
}
func (e exportEngineFake) StackVolumes(context.Context, stacks.Stack) ([]compose.StackVolume, error) {
	return e.x.vols, nil
}

// exportDocker and exportDeployer split the methods both fakes have under one name.
type exportDocker struct {
	*fakeDocker
	x *exportHost
}

func (d exportDocker) List(ctx context.Context) ([]docker.Container, error) { return d.x.List(ctx) }

type exportDeployer struct {
	*fakeDeployer
	x *exportHost
}

func (d exportDeployer) Stop(ctx context.Context, st stacks.Stack, l *engine.Log) error {
	return d.x.Stop(ctx, st, l)
}
func (d exportDeployer) Start(ctx context.Context, st stacks.Stack, l *engine.Log) error {
	return d.x.Start(ctx, st, l)
}
func (d exportDeployer) StopServices(ctx context.Context, st stacks.Stack, s []string, l compose.Logger) error {
	return d.x.StopServices(ctx, st, s, l)
}

func plainVolume(key string) compose.StackVolume {
	name := "web_" + key
	return compose.StackVolume{Key: key, Name: name, Exists: true, Driver: "local", Mountpoint: "/var/lib/docker/volumes/" + name + "/_data"}
}

const exportCompose = moveApp + "    volumes:\n      - ./data:/data\n  db:\n    image: postgres:16\n  worker:\n    image: registry.example.test/demo/worker:1.0\n"

// exportHarness runs the stack web, deployed, with an app, a worker and a database.
func exportHarness(t *testing.T, files map[string]string, opts ...func(*service.Config)) (*harness, *exportHost) {
	t.Helper()
	x := &exportHost{up: map[string]bool{"app": true, "db": true, "worker": true}, fail: map[string]bool{}, vols: []compose.StackVolume{
		plainVolume("pgdata"), {Key: "later", Name: "web_later"}, {Key: "shared", Name: "shared", External: true, Exists: true, Driver: "nfs"}}}
	store, err := stacksize.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sizes := stacksize.New(&stacksize.Measurer{Engine: exportEngineFake{x: x}, BackupDir: t.TempDir()}, store, slog.New(slog.NewTextHandler(io.Discard, nil)))
	all := map[string]string{"web/compose.yaml": exportCompose, "web/.env": "A=1\n", ".qatlas/qhost/web.yaml": "version: 2\n"}
	for k, v := range files {
		all[k] = v
	}
	x.dir = localRepo(t, all)
	writeTree(t, x.dir, map[string]string{"web/data/blob": "x"})
	h := realGitService(t, append([]func(*service.Config){func(c *service.Config) {
		c.Deployer, c.Docker, c.DumpExec, c.Sizes = exportDeployer{&x.fakeDeployer, x}, exportDocker{&x.fakeDocker, x}, x.dump, sizes
	}}, opts...)...)
	if _, err := h.sourceAdd(x.dir); err != nil {
		t.Fatal(err)
	}
	h.waitStatus("web deployed", func(st control.StatusResult) bool {
		s := stacksNamed(st, "web")
		return len(s) == 1 && s[0].Deployed != "" && s[0].ActiveRun == ""
	})
	return h, x
}

func exportArgs() control.StackExportArgs {
	return control.StackExportArgs{Stack: "web", File: "/srv/archives/web.tar.age"}
}

func prepareExport(h *harness, a control.StackExportArgs) (control.StackExportParts, error) {
	var res control.StackExportParts
	err := h.call(control.StackExportPrepareCommand, a, &res)
	return res, err
}

func stoppedMark(h *harness) bool {
	st := h.waitStatus("web listed", func(st control.StatusResult) bool { return len(stacksNamed(st, "web")) == 1 })
	return stacksNamed(st, "web")[0].Stopped != nil
}

func TestExportStopsTheAppsThenDumpsThenStopsTheDatabases(t *testing.T) {
	h, x := exportHarness(t, nil)
	stale := filepath.Join(h.state, "export", "web", "stale.sql")
	writeTree(t, h.state, map[string]string{"export/web/stale.sql": "old"})
	res, err := prepareExport(h, exportArgs())
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"stop services app,worker", "dump c-db", "stop web"}; !slices.Equal(x.got(), want) || !res.Running || !stoppedMark(h) {
		t.Fatalf("events = %v, want %v, parts %+v", x.got(), want, res)
	}
	if len(res.Dumps) != 1 || res.Dumps[0].File != "db.sql" || res.DumpDir != filepath.Join(h.state, "export", "web") {
		t.Errorf("dumps %+v in %s", res.Dumps, res.DumpDir)
	}
	if _, err := os.Stat(stale); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("what a broken-off export left is still there: %v", err)
	}
	if info, err := os.Stat(res.DumpDir); err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("the folder of the dumps: %v, %v", info, err)
	}
}

func TestExportEndRemovesItsDumpsOnlyAndLeavesTheStackStopped(t *testing.T) {
	h, x := exportHarness(t, nil)
	writeTree(t, h.state, map[string]string{"dumps/web/db.sql": "of the regular backup"})
	res, err := prepareExport(h, exportArgs())
	if err != nil {
		t.Fatal(err)
	}
	if err := h.call(control.StackExportFinishCommand, control.StackExportFinishArgs{Stack: "web", Commit: res.Commit}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(res.DumpDir); !errors.Is(err, os.ErrNotExist) || !stoppedMark(h) || len(x.got()) != 3 {
		t.Errorf("after the end: %v, events %v", err, x.got())
	}
	if b, err := os.ReadFile(filepath.Join(h.state, "dumps", "web", "db.sql")); err != nil || string(b) != "of the regular backup" {
		t.Errorf("the dump of the regular backup changed: %q, %v", b, err)
	}
}

func TestExportNamesWhatTheArchiveTakes(t *testing.T) {
	h, x := exportHarness(t, nil)
	res, err := prepareExport(h, exportArgs())
	if err != nil {
		t.Fatal(err)
	}
	if res.Source != x.dir || res.Folder != "web" || res.Settings != ".qatlas/qhost/web.yaml" || res.Commit != headOf(t, x.dir) {
		t.Errorf("parts = %+v", res)
	}
	if !slices.Equal(res.Versioned, []string{".env", "compose.yaml"}) || !slices.Equal(res.Folders, []string{"data"}) {
		t.Errorf("versioned %v, folders %v", res.Versioned, res.Folders)
	}
	if len(res.Volumes) != 2 || res.Volumes[0].Name != "web_pgdata" || !res.Volumes[1].Missing || len(res.Images) != 1 || res.Images[0].ID != "sha256:demo" {
		t.Errorf("volumes %+v, images %+v", res.Volumes, res.Images)
	}
}

func TestExportOfAStackThatKeepsRunningOnlyDumps(t *testing.T) {
	h, x := exportHarness(t, nil)
	a := exportArgs()
	a.KeepRunning = true
	res, err := prepareExport(h, a)
	if err != nil || !slices.Equal(x.got(), []string{"dump c-db"}) || stoppedMark(h) || !res.Running {
		t.Fatalf("%+v, %v, events %v", res, err, x.got())
	}
}

func TestExportStartsTheStackAgainAfterEveryFailureOnceItStopped(t *testing.T) {
	h, x := exportHarness(t, nil)
	for event, want := range map[string][]string{
		"stop services app,worker": {"stop services app,worker", "start web"},
		"dump c-db":                {"stop services app,worker", "dump c-db", "start web"},
		"stop web":                 {"stop services app,worker", "dump c-db", "stop web", "start web"},
	} {
		x.emu.Lock()
		x.events, x.fail = nil, map[string]bool{event: true}
		x.emu.Unlock()
		_, err := prepareExport(h, exportArgs())
		wantCode(t, err, control.CodeBackupFailed)
		if !slices.Equal(x.got(), want) || stoppedMark(h) {
			t.Errorf("%s fails: events %v, want %v, stopped %v", event, x.got(), want, stoppedMark(h))
		}
		if _, err := os.Stat(filepath.Join(h.state, "export", "web")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s fails: dumps are left: %v", event, err)
		}
	}
	x.emu.Lock()
	x.events, x.fail = nil, map[string]bool{"dump c-db": true, "start web": true}
	x.emu.Unlock()
	if _, err := prepareExport(h, exportArgs()); err == nil || !strings.Contains(err.Error(), "sudo qhost stack start web") {
		t.Errorf("a failed start is not named: %v", err)
	}
}

func TestExportOfAStoppedStackLeavesItStoppedAndNamesTheDatabaseWithoutADump(t *testing.T) {
	h, x := exportHarness(t, nil)
	if err := h.call(control.StackStopCommand, control.StackActionArgs{Stack: "web"}, nil); err != nil {
		t.Fatal(err)
	}
	res, err := prepareExport(h, exportArgs())
	if err != nil || res.Running || len(res.Dumps) != 1 || res.Dumps[0].State != control.DumpSkipped || res.Dumps[0].Error == "" || res.Dumps[0].File != "" {
		t.Fatalf("%+v, %v", res, err)
	}
	if !slices.Equal(x.got(), []string{"stop web"}) || !stoppedMark(h) {
		t.Errorf("events %v", x.got())
	}
}

func TestExportRefusesBeforeAnythingStops(t *testing.T) {
	options, elsewhere := plainVolume("db"), plainVolume("db")
	options.Options, elsewhere.Mountpoint = true, "/mnt/volumes/web_db/_data"
	for name, tc := range map[string]struct {
		files map[string]string
		vol   *compose.StackVolume
		file  func(x *exportHost) string
		want  string
	}{
		"a bind mount outside": {files: map[string]string{"web/compose.yaml": exportCompose + "    volumes:\n      - /srv/other:/x\n"}, want: "/srv/other"},
		"driver options":       {vol: &options, want: "web_db has a driver"},
		"volume elsewhere":     {vol: &elsewhere, want: "/mnt/volumes/web_db/_data"},
		"file in a source":     {file: func(x *exportHost) string { return filepath.Join(x.dir, "web", "x.tar.age") }, want: "must not lie in"},
		"file in a volume":     {file: func(*exportHost) string { return "/var/lib/docker/volumes/web_pgdata/_data/x.tar.age" }, want: "must not lie in"},
	} {
		t.Run(name, func(t *testing.T) {
			h, x := exportHarness(t, tc.files)
			a := exportArgs()
			if tc.vol != nil {
				x.vols = []compose.StackVolume{*tc.vol}
			}
			if tc.file != nil {
				a.File = tc.file(x)
			}
			for _, a.CheckOnly = range []bool{true, false} {
				_, err := prepareExport(h, a)
				wantCode(t, err, control.CodeInvalid)
				if !strings.Contains(err.Error(), tc.want) || len(x.got()) != 0 {
					t.Errorf("%v, events %v", err, x.got())
				}
			}
		})
	}
}

func TestTheExportOfAHandoverNamesNoFile(t *testing.T) {
	h, _ := exportHarness(t, nil)
	for _, tc := range []struct {
		file     string
		handover bool
		ok       bool
	}{{"", true, true}, {"/srv/x.tar.age", true, false}, {"", false, false}} {
		_, err := prepareExport(h, control.StackExportArgs{Stack: "web", File: tc.file, Handover: tc.handover, CheckOnly: true})
		if (err == nil) != tc.ok {
			t.Errorf("%+v: %v", tc, err)
		}
	}
}

func TestExportCheckOnlyChangesNothing(t *testing.T) {
	h, x := exportHarness(t, nil)
	a := exportArgs()
	a.CheckOnly = true
	res, err := prepareExport(h, a)
	if err != nil || !res.Running || len(res.Dumps) != 0 || len(x.got()) != 0 {
		t.Fatalf("%+v, %v, events %v", res, err, x.got())
	}
	a.Stack = "gone"
	_, err = prepareExport(h, a)
	wantCode(t, err, control.CodeNoSuchStack)
	a.Stack, a.File = "web", "x.tar.age"
	_, err = prepareExport(h, a)
	wantCode(t, err, control.CodeInvalid)
}

func TestExportEndRefusesAStackThatChangedOrStarted(t *testing.T) {
	h, x := exportHarness(t, nil)
	res, err := prepareExport(h, exportArgs())
	if err != nil {
		t.Fatal(err)
	}
	finish := control.StackExportFinishArgs{Stack: "web", Commit: res.Commit}
	x.set(true, "app")
	wantCode(t, h.call(control.StackExportFinishCommand, finish, nil), control.CodeStackAction)
	x.set(false, "app")
	writeTree(t, x.dir, map[string]string{"web/.env": "A=2\n"})
	wantCode(t, h.call(control.StackExportFinishCommand, finish, nil), control.CodeStackAction)
	gitIn(t, x.dir, "commit", "-q", "-am", "second")
	wantCode(t, h.call(control.StackExportFinishCommand, finish, nil), control.CodeStackAction)
	if err := h.call(control.StackExportFinishCommand, control.StackExportFinishArgs{Stack: "web", Start: true}, nil); err != nil || stoppedMark(h) {
		t.Errorf("the stack did not start again: %v", err)
	}
}

func TestExportEndMindsTheSettingsOfItsStackOnly(t *testing.T) {
	h, x := exportHarness(t, map[string]string{".qatlas/qhost/other.yaml": "version: 2\n", "other/compose.yaml": moveApp})
	res, err := prepareExport(h, exportArgs())
	if err != nil {
		t.Fatal(err)
	}
	finish := control.StackExportFinishArgs{Stack: "web", Commit: res.Commit}
	paused := "version: 2\nbackup:\n  enabled: false\n"
	writeTree(t, x.dir, map[string]string{".qatlas/qhost/other.yaml": paused})
	gitIn(t, x.dir, "commit", "-q", "-am", "settings of another stack")
	if err := h.call(control.StackExportFinishCommand, finish, nil); err != nil {
		t.Fatal(err)
	}
	writeTree(t, x.dir, map[string]string{".qatlas/qhost/web.yaml": paused})
	gitIn(t, x.dir, "commit", "-q", "-am", "settings of the stack")
	wantCode(t, h.call(control.StackExportFinishCommand, finish, nil), control.CodeStackAction)
}

func TestExportRunsTheCommandOfTheStackWhileEverythingRuns(t *testing.T) {
	f := &copyBackups{}
	h, x := exportHarness(t, map[string]string{".qatlas/qhost/web.yaml": "version: 2\nbackup:\n  command: [dump-it]\n  database: command\n"},
		func(c *service.Config) { c.Backups = f })
	res, err := prepareExport(h, exportArgs())
	if err != nil || len(res.Dumps) != 1 || res.Dumps[0].File != "command.out" || res.Dumps[0].Kind != control.DumpKindCommand {
		t.Fatalf("%+v, %v", res, err)
	}
	if !slices.Equal(f.got(), []string{"command web"}) || !slices.Equal(x.got(), []string{"stop web"}) {
		t.Errorf("command %v, events %v", f.got(), x.got())
	}
	if err := h.call(control.StackExportFinishCommand, control.StackExportFinishArgs{Stack: "web", Start: true}, nil); err != nil {
		t.Fatal(err)
	}
	// A command that fails ends the export before anything stops.
	f.copyErr = errors.New("exit status 3")
	before := len(x.got())
	_, err = prepareExport(h, exportArgs())
	wantCode(t, err, control.CodeBackupFailed)
	if len(x.got()) != before {
		t.Errorf("events %v", x.got())
	}
}

func TestExportIsForRootOnly(t *testing.T) {
	p := &peers{}
	var seen atomic.Pointer[control.Registry]
	h, _ := changesHarness(t, withPeers(t, p, &seen))
	p.as(exampleAdmin)
	_, err := prepareExport(h, exportArgs())
	wantCode(t, err, control.CodeNotRoot)
	wantCode(t, h.call(control.StackExportFinishCommand, control.StackExportFinishArgs{Stack: "web", Start: true}, nil), control.CodeNotRoot)
	if slices.Contains(control.GrantActions, control.StackExportPrepareCommand) || slices.Contains(control.GrantActions, control.StackExportFinishCommand) {
		t.Error("a grant can cover the export")
	}
}

func TestExportOfARootlessEngineNamesItsVolumes(t *testing.T) {
	h, x := exportHarness(t, nil, func(c *service.Config) { c.Engine = "rootless:alice" })
	const volumes = "/home/alice/.local/share/docker/volumes/"
	vol := plainVolume("pgdata")
	vol.Mountpoint = volumes + "web_pgdata/_data"
	x.vols = []compose.StackVolume{vol}
	a := exportArgs()
	a.CheckOnly = true
	res, err := prepareExport(h, a)
	if err != nil || res.Check.Engine != "rootless:alice" || len(res.Volumes) != 1 || res.Volumes[0].Mountpoint != vol.Mountpoint {
		t.Fatalf("%+v, %v", res, err)
	}
	x.vols[0].Mountpoint = volumes + "other/_data"
	if _, err := prepareExport(h, a); err == nil || !strings.Contains(err.Error(), "only volumes in") {
		t.Errorf("a volume elsewhere: %v", err)
	}
}
