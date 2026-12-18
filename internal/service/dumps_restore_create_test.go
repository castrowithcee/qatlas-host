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
	"testing"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/compose"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/service"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
	"github.com/castrowithcee/qatlas-host/internal/stacksize"
)

const freshCompose = "services:\n  db:\n    image: postgres:16\n    volumes:\n      - pgdata:/var/lib/postgresql/data\n" +
	"  app:\n    image: registry.example.test/demo/app:1\n    volumes:\n      - ./data/app:/srv/app\n      - ./data/fresh:/srv/fresh\nvolumes:\n  pgdata:\n"

// freshEngine is the engine of a host that has nothing of the stack shop until the deployer created it.
type freshEngine struct {
	noEngine
	dep    *importDeployer
	volume compose.StackVolume
}

func (e freshEngine) made() bool { return slices.Contains(e.dep.got(), "create-all shop") }

func (e freshEngine) VolumeNames(context.Context, stacks.Stack) (map[string]string, error) {
	return map[string]string{"pgdata": "shop_pgdata"}, nil
}

func (e freshEngine) VolumeMountpoint(_ context.Context, name string) (string, error) {
	if !e.made() {
		return "", errors.New("no such volume")
	}
	return "/var/lib/docker/volumes/" + name + "/_data", nil
}

func (e freshEngine) StackVolumes(context.Context, stacks.Stack) ([]compose.StackVolume, error) {
	return []compose.StackVolume{e.volume}, nil
}

func (freshEngine) ServiceImages(context.Context, stacks.Stack) (map[string]string, error) {
	return map[string]string{"db": "postgres:16", "app": "registry.example.test/demo/app:1"}, nil
}

// freshHarness binds the folder shop with its stack stopped on a host without a container or volume of it.
func freshHarness(t *testing.T, volume compose.StackVolume) (h *harness, d *importDeployer, fd *fakeDocker, dir string) {
	t.Helper()
	store, err := stacksize.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d, fd, dir = &importDeployer{}, &fakeDocker{}, filepath.Join(tempBase(t), "shop")
	sizes := stacksize.New(&stacksize.Measurer{Engine: freshEngine{dep: d, volume: volume}}, store, slog.New(slog.NewTextHandler(io.Discard, nil)))
	writeTree(t, dir, map[string]string{"compose.yaml": freshCompose, ".gitignore": "data/\n"})
	h = realGitService(t, withDocker(fd), func(c *service.Config) { c.Deployer, c.DumpLoad, c.Sizes = d, (&fakeLoad{}).load, sizes })
	args := control.SourceAddArgs{Path: dir, Files: h.inspect(dir, "").PlannedFiles, Stopped: true}
	if err := h.call(control.SourceAddCommand, args, &control.SourceAddResult{}); err != nil {
		t.Fatal(err)
	}
	return h, d, fd, dir
}

func TestRestorePartsOfAStackThisHostHasNothingOf(t *testing.T) {
	h, d, _, dir := freshHarness(t, compose.StackVolume{Key: "pgdata", Name: "shop_pgdata"})
	var res control.RestoreParts
	if err := h.call(control.BackupRestorePartsCommand, control.RestorePartsArgs{Stack: "shop"}, &res); err != nil {
		t.Fatal(err)
	}
	if !res.Create || !res.First || res.Way != control.DumpWayDump || !slices.Equal(res.Folders, []string{filepath.Join(dir, "data")}) {
		t.Errorf("parts %+v", res)
	}
	if !slices.Equal(res.Volumes, []control.RestoreVolume{{Name: "shop_pgdata", Missing: true}}) {
		t.Errorf("volumes %+v", res.Volumes)
	}
	if !slices.Equal(res.Dumps, []control.RestoreDump{{Service: "db", Kind: "postgresql", File: "db.sql"}}) {
		t.Errorf("dumps %+v", res.Dumps)
	}
	if _, err := os.Lstat(filepath.Join(dir, "data")); err == nil || len(d.got()) != 0 {
		t.Errorf("reading the parts changed something: %v, %q", err, d.got())
	}

	var made control.RestoreCreated
	if err := h.call(control.BackupRestoreCreateCommand, control.RestorePartsArgs{Stack: "shop"}, &made); err != nil {
		t.Fatal(err)
	}
	if want := []control.RestoreVolume{{Name: "shop_pgdata", Mountpoint: "/var/lib/docker/volumes/shop_pgdata/_data"}}; !slices.Equal(made.Volumes, want) {
		t.Errorf("created %+v", made.Volumes)
	}
	if st := h.polled(); st.Stopped == nil || d.pullsOf("shop") != 0 {
		t.Errorf("the creation started the stack: %+v", st)
	}
}

func TestRestorePartsRefuseAVolumeTheStackDoesNotMakeInThePlaceOfTheBackup(t *testing.T) {
	for name, v := range map[string]compose.StackVolume{
		"external": {Key: "pgdata", Name: "shared", External: true}, "driver": {Key: "pgdata", Name: "shop_pgdata", Driver: "demo"},
		"options": {Key: "pgdata", Name: "shop_pgdata", Driver: "local", Options: true}, "there": {Key: "pgdata", Name: "shop_pgdata", Exists: true},
	} {
		t.Run(name, func(t *testing.T) {
			h, d, _, _ := freshHarness(t, v)
			wantCode(t, h.call(control.BackupRestorePartsCommand, control.RestorePartsArgs{Stack: "shop"}, nil), control.CodeBackupFailed)
			if len(d.got()) != 0 {
				t.Errorf("asked %q", d.got())
			}
		})
	}
}

// Only the explicit deploy of a person starts a stopped stack that was never deployed; a stack that was deployed stays
// refused also then, and nothing is created in one that is not stopped.
func TestOnlyTheExplicitDeployStartsAStackThatWasBoundStopped(t *testing.T) {
	h, d, fd, dir := freshHarness(t, compose.StackVolume{Key: "pgdata", Name: "shop_pgdata"})
	if st := h.polled(); !strings.Contains(findingText(st), "qhost stack deploy") {
		t.Errorf("the finding does not name the way: %+v", st.Findings)
	}
	wantCode(t, h.call(control.DeployCommand, control.DeployArgs{Stack: "shop"}, nil), control.CodeStackStopped)
	if d.pullsOf("shop") != 0 {
		t.Fatal("a deploy that is not the explicit one of a person started the stack")
	}
	var run control.DeployResult
	if err := h.call(control.DeployCommand, control.DeployArgs{Stack: "shop", First: true}, &run); err != nil || run.ID == "" {
		t.Fatalf("%+v, %v", run, err)
	}
	waitRun(t, h, run.ID)
	wantCode(t, h.call(control.BackupRestoreCreateCommand, control.RestorePartsArgs{Stack: "shop"}, nil), control.CodeInvalid)
	fd.list = []docker.Container{dbContainer("c-db", "shop", "db", "postgres:16", dir)}
	if err := h.call(control.StackStopCommand, control.StackActionArgs{Stack: "shop"}, nil); err != nil {
		t.Fatal(err)
	}
	wantCode(t, h.call(control.DeployCommand, control.DeployArgs{Stack: "shop", First: true}, nil), control.CodeStackStopped)
}

func findingText(st control.StackStatus) string {
	var b strings.Builder
	for _, f := range st.Findings {
		b.WriteString(f.Detail + "\n")
	}
	return b.String()
}
