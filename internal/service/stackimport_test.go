package service_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/compose"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/registry"
	"github.com/castrowithcee/qatlas-host/internal/registry/registrytest"
	"github.com/castrowithcee/qatlas-host/internal/service"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
	"github.com/castrowithcee/qatlas-host/internal/stacksize"
)

// importDeployer records what an import asks of the container engine and answers what the engine already has.
type importDeployer struct {
	fakeDeployer
	imu   sync.Mutex
	asked []string
	fail  string
	// entered, when set, gets a value when a pull works, which then lasts until its context ends.
	entered chan struct{}
	parts   compose.ProjectParts
	volumes []string
}

func (d *importDeployer) ask(what string) error {
	d.imu.Lock()
	defer d.imu.Unlock()
	d.asked = append(d.asked, what)
	if d.fail != "" && strings.HasPrefix(what, d.fail) {
		return errors.New("the demo call failed")
	}
	return nil
}

func (d *importDeployer) got() []string {
	d.imu.Lock()
	defer d.imu.Unlock()
	return slices.Clone(d.asked)
}

func (d *importDeployer) PullImages(ctx context.Context, st stacks.Stack, _ compose.Logger) error {
	if d.entered != nil {
		d.entered <- struct{}{}
		<-ctx.Done()
		return ctx.Err()
	}
	return d.ask("pull " + st.Name)
}

func (d *importDeployer) CreateServices(_ context.Context, _ stacks.Stack, services []string, _ compose.Logger) error {
	return d.ask("create " + strings.Join(services, ","))
}

func (d *importDeployer) ProjectParts(context.Context, string, string, compose.Logger) (compose.ProjectParts, error) {
	return d.parts, d.ask("parts")
}

func (d *importDeployer) ExistingVolumes(_ context.Context, names []string, _ compose.Logger) ([]string, error) {
	return slices.DeleteFunc(slices.Clone(names), func(n string) bool { return !slices.Contains(d.volumes, n) }), d.ask("volumes")
}

const importCompose = "services:\n  app:\n    image: registry.example.test/demo/app:1.0\n  db:\n    image: postgres:16\n  cache:\n    image: redis:7\n"

// importHarness adds the folder shop, which is a stack as a whole, as a stopped source.
func importHarness(t *testing.T, d *importDeployer) (h *harness, f *fakeLoad, fd *fakeDocker, dir string) {
	t.Helper()
	dir = filepath.Join(tempBase(t), "shop")
	writeTree(t, dir, map[string]string{"compose.yaml": importCompose, ".env": "A=1\n", ".qatlas/qhost/shop.yaml": "version: 2\n"})
	f, fd = &fakeLoad{}, &fakeDocker{details: map[string]docker.Details{}}
	for _, c := range [][2]string{{"db", "postgres:16"}, {"cache", "redis:7"}} {
		ct := dbContainer("c-"+c[0], "shop", c[0], c[1], dir)
		ct.State = "created"
		fd.list = append(fd.list, ct)
	}
	h = realGitService(t, withDocker(fd), func(c *service.Config) { c.Deployer, c.DumpLoad = d, f.load })
	var res control.SourceAddResult
	if err := h.call(control.SourceAddCommand, control.SourceAddArgs{Path: dir, Files: h.inspect(dir, "").PlannedFiles, Stopped: true}, &res); err != nil {
		t.Fatal(err)
	}
	return h, f, fd, dir
}

// polled waits for a poll of the only source and returns its stack.
func (h *harness) polled() control.StackStatus {
	h.t.Helper()
	st := h.waitStatus("the source is polled", func(st control.StatusResult) bool {
		return len(st.Engine.Stacks) == 1 && len(st.Engine.Stacks[0].Findings) > 0
	})
	return st.Engine.Stacks[0]
}

func TestAStoppedSourceStartsNothing(t *testing.T) {
	d := &importDeployer{}
	h, _, _, dir := importHarness(t, d)
	if st := h.polled(); st.Name != "shop" || st.Stopped == nil || st.Deployed != "" || st.ActiveRun != "" {
		t.Fatalf("stack = %+v", st)
	}
	if n := d.pullsOf("shop"); n != 0 {
		t.Fatalf("%d runs of a stopped stack", n)
	}
	if s := readState(t, h.state, dir); !strings.Contains(s, `"stopped"`) {
		t.Fatalf("state = %s", s)
	}
	wantCode(t, h.call(control.DeployCommand, control.DeployArgs{Stack: "shop"}, nil), control.CodeStackStopped)
	wantCode(t, h.call(control.SourceAddCommand, control.SourceAddArgs{Path: "/srv/other", URL: h.url, Stopped: true}, nil), control.CodeInvalid)
	broken := filepath.Join(tempBase(t), "broken")
	writeTree(t, broken, map[string]string{"compose.yaml": importCompose, ".qatlas/qhost/broken.yaml": "unknown: 1\n"})
	wantCode(t, h.call(control.SourceAddCommand, control.SourceAddArgs{Path: broken, Files: h.inspect(broken, "").PlannedFiles, Stopped: true}, nil), control.CodeUnreadable)
	if _, err := os.Lstat(filepath.Join(broken, ".git")); err == nil {
		t.Error("a refused folder got a repository")
	}
}

func TestImportLoadsOnlyTheChosenDumpsAndThenStarts(t *testing.T) {
	d := &importDeployer{}
	h, f, fd, _ := importHarness(t, d)
	writeTree(t, filepath.Join(h.state, "restore", "shop"), map[string]string{"db.sql": "rows", "cache.rdb": "keys"})
	var res control.StackImportLoadResult
	if err := h.call(control.StackImportLoadCommand, control.StackImportLoadArgs{Stack: "shop", Services: []string{"db"}}, &res); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(res.Loaded, []control.DumpLoadArgs{{Stack: "shop", Service: "db", Kind: "postgresql"}}) || !slices.Equal(f.calls, []string{"c-db qhost-load rows"}) {
		t.Errorf("answer %+v, loads %q", res, f.calls)
	}
	if want := []string{"pull shop", "create db"}; !slices.Equal(d.got(), want) || !slices.Equal(fd.calls(), []string{"start c-db"}) {
		t.Errorf("deployer %q, containers %q", d.got(), fd.calls())
	}
	if st := h.polled(); st.Stopped == nil || d.pullsOf("shop") != 0 {
		t.Fatalf("the load started the stack: %+v", st)
	}
	wantCode(t, h.call(control.StackImportLoadCommand, control.StackImportLoadArgs{Stack: "shop", Services: []string{"../db"}}, nil), control.CodeInvalid)
	wantCode(t, h.call(control.StackImportLoadCommand, control.StackImportLoadArgs{Stack: "shop", Services: []string{"app"}}, nil), control.CodeInvalid)

	var run control.DeployResult
	if err := h.call(control.StackImportStartCommand, control.StackActionArgs{Stack: "shop"}, &run); err != nil || run.ID == "" {
		t.Fatalf("start = %+v, %v", run, err)
	}
	h.waitStatus("shop deployed", func(st control.StatusResult) bool {
		s := stacksNamed(st, "shop")
		return len(s) == 1 && s[0].Deployed != "" && s[0].Stopped == nil && s[0].ActiveRun == ""
	})
	// Both are only for a stack that waits for its first run: a load replaces the databases.
	wantCode(t, h.call(control.StackImportStartCommand, control.StackActionArgs{Stack: "shop"}, nil), control.CodeInvalid)
	wantCode(t, h.call(control.StackImportLoadCommand, control.StackImportLoadArgs{Stack: "shop", Services: []string{"db"}}, nil), control.CodeInvalid)
}

func TestALoadIsCancelledAndTheStackStaysStopped(t *testing.T) {
	d := &importDeployer{entered: make(chan struct{}, 1)}
	h, f, _, _ := importHarness(t, d)
	ended := make(chan error, 1)
	go func() {
		ended <- h.call(control.StackImportLoadCommand, control.StackImportLoadArgs{Stack: "shop", Services: []string{"db"}}, nil)
	}()
	<-d.entered
	if err := h.call(control.StackImportLoadCommand, control.StackImportLoadArgs{Stack: "shop", Cancel: true}, nil); err != nil {
		t.Fatal(err)
	}
	if err := <-ended; err == nil || len(f.calls) != 0 {
		t.Errorf("the load went on: %v, %q", err, f.calls)
	}
	if st := h.polled(); st.Stopped == nil {
		t.Errorf("stack = %+v", st)
	}
	if err := h.call(control.StackImportLoadCommand, control.StackImportLoadArgs{Stack: "shop", Cancel: true}, nil); err != nil {
		t.Errorf("nothing to cancel: %v", err)
	}
}

func TestImportLoadNamesTheStepThatFailed(t *testing.T) {
	for fail, want := range map[string]string{"pull": "images", "create": "containers of the databases"} {
		d := &importDeployer{fail: fail}
		h, f, _, _ := importHarness(t, d)
		err := h.call(control.StackImportLoadCommand, control.StackImportLoadArgs{Stack: "shop", Services: []string{"db"}}, nil)
		wantCode(t, err, control.CodeStackAction)
		if !strings.Contains(err.Error(), want) || len(f.calls) != 0 {
			t.Errorf("%s: %v, loads %q", fail, err, f.calls)
		}
	}
}

// localImages is an engine that has some images.
type localImages struct {
	noEngine
	arch map[string]string
}

func (l localImages) ImageRefs(context.Context, stacks.Stack) ([]string, error) { return nil, nil }
func (l localImages) ImageArch(_ context.Context, ref string) (string, error) {
	if a := l.arch[ref]; a != "" {
		return a, nil
	}
	return "", errors.New("no such image")
}

func importCheckHarness(t *testing.T, d *importDeployer, arch map[string]string, platform string) *harness {
	t.Helper()
	store, err := stacksize.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sizes := stacksize.New(&stacksize.Measurer{Engine: localImages{arch: arch}}, store, slog.New(slog.NewTextHandler(io.Discard, nil)))
	srv := registrytest.New(t, registrytest.Config{Index: true, Repos: map[string][]string{"demo/app": {"1.0", "latest"}}})
	return realGitService(t, func(c *service.Config) {
		c.Deployer, c.Sizes = d, sizes
		c.Registry = registry.Options{BaseURL: func(string) string { return srv.URL }, MinInterval: -1, Platform: registry.Platform{OS: "linux", Arch: platform}}
	})
}

func importCheckOf(t *testing.T, h *harness, a control.StackImportCheckArgs) (res control.StackImportCheckResult, codes []string) {
	t.Helper()
	if err := h.call(control.StackImportCheckCommand, a, &res); err != nil {
		t.Fatal(err)
	}
	for _, c := range res.Conflicts {
		if c.Reason == "" || c.Fix == "" {
			t.Errorf("conflict %+v says too little", c)
		}
		codes = append(codes, c.Code)
	}
	return res, codes
}

func TestImportCheckNamesEveryConflict(t *testing.T) {
	d := &importDeployer{}
	h := importCheckHarness(t, d, nil, "amd64")
	root := tempBase(t)
	args := control.StackImportCheckArgs{Stack: "shop", Folder: filepath.Join(root, "shop"), Volumes: []string{"shop_db", "shared"}}
	if res, codes := importCheckOf(t, h, args); len(codes) != 0 || len(res.NotChecked) != 0 || res.Architecture != "linux/"+runtime.GOARCH {
		t.Fatalf("a free host: %+v", res)
	}
	if _, err := os.Lstat(args.Folder); err == nil {
		t.Error("the check created the folder")
	}

	d.volumes = []string{"shared"}
	res, codes := importCheckOf(t, h, args)
	if !slices.Equal(codes, []string{control.StackImportVolume}) || !slices.Equal(res.Conflicts[0].Items, []string{"shared"}) {
		t.Errorf("a volume: %+v", res.Conflicts)
	}
	d.volumes = nil
	d.parts = compose.ProjectParts{Elsewhere: []compose.ProjectContainer{{Name: "shop-app-1"}}, Networks: []compose.ProjectObject{{Name: "shop_default"}}}
	res, codes = importCheckOf(t, h, args)
	if !slices.Equal(codes, []string{control.StackImportProject}) || !slices.Equal(res.Conflicts[0].Items, []string{"container shop-app-1", "network shop_default"}) {
		t.Errorf("a project: %+v", res.Conflicts)
	}
	d.parts, d.fail = compose.ProjectParts{}, "parts"
	if res, codes = importCheckOf(t, h, args); len(codes) != 0 || len(res.NotChecked) != 1 || !res.NotChecked[0].Blocker {
		t.Errorf("an engine that does not answer: %+v", res)
	}
}

func TestImportCheckNamesATakenNameAndAFolderThatCannotBeASource(t *testing.T) {
	h := importCheckHarness(t, &importDeployer{}, nil, "amd64")
	args := control.StackImportCheckArgs{Stack: "shop", Folder: filepath.Join(tempBase(t), "shop")}
	dir := localRepo(t, map[string]string{"shop/compose.yaml": moveCompose, "shop/.env": "WEB_VERSION=1.2.3\n"})
	if _, err := h.sourceAdd(dir); err != nil {
		t.Fatal(err)
	}
	if _, codes := importCheckOf(t, h, args); !slices.Equal(codes, []string{control.StackImportNameTaken}) {
		t.Errorf("a name in use: %v", codes)
	}
	for name, folder := range map[string]string{"in a source": filepath.Join(dir, "new"), "above a source": filepath.Dir(dir), "in the state folder": filepath.Join(h.state, "x")} {
		if _, codes := importCheckOf(t, h, control.StackImportCheckArgs{Stack: "other", Folder: folder}); !slices.Equal(codes, []string{control.StackImportFolder}) {
			t.Errorf("a folder %s: %v", name, codes)
		}
	}
	for _, bad := range []control.StackImportCheckArgs{{Stack: "../x", Folder: "/srv/x"}, {Stack: "x", Folder: "/srv/../x"}, {Stack: "x", Folder: "srv"}} {
		wantCode(t, h.call(control.StackImportCheckCommand, bad, nil), control.CodeInvalid)
	}
}

func TestImportCheckAsksForTheArchitectureOfEveryImage(t *testing.T) {
	const here, gone, odd = "registry.example.test/demo/app:1.0", "registry.example.test/demo/gone:1.0", "registry.example.test/demo/app:1.0:2"
	local := map[string]string{"demo-local:1": "linux/" + runtime.GOARCH, here: "linux/other"}
	args := control.StackImportCheckArgs{Stack: "shop", Folder: filepath.Join(tempBase(t), "shop"), Images: []string{here, "demo-local:1", gone, odd, here}}
	states := func(res control.StackImportCheckResult) map[string]string {
		out := map[string]string{}
		for _, i := range res.Images {
			out[i.Image] = i.State
			if (i.State == control.ImageUnknown) != (i.Reason != "") {
				t.Errorf("image %+v", i)
			}
		}
		return out
	}
	res, codes := importCheckOf(t, importCheckHarness(t, &importDeployer{}, local, "amd64"), args)
	got := states(res)
	if len(codes) != 0 || len(res.Images) != 4 || got[here] != control.ImageAvailable || got["demo-local:1"] != control.ImageLocal || got[gone] != control.ImageUnknown || got[odd] != control.ImageUnknown {
		t.Errorf("conflicts %v, images %+v", codes, res.Images)
	}
	if len(res.NotChecked) != 2 || res.NotChecked[0].Blocker {
		t.Errorf("not checked %+v", res.NotChecked)
	}
	res, codes = importCheckOf(t, importCheckHarness(t, &importDeployer{}, local, "riscv64"), args)
	if !slices.Equal(codes, []string{control.StackImportArchitecture}) || !slices.Equal(res.Conflicts[0].Items, []string{here}) || states(res)[here] != control.ImageOther {
		t.Errorf("another architecture: %+v", res)
	}
}
