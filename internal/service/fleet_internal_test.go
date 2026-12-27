package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/channeltest"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
	"github.com/castrowithcee/qatlas-host/internal/registry"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
	"github.com/castrowithcee/qatlas-host/internal/window"
)

// fleetSize is the number of stacks a host must carry.
const fleetSize = 1000

// fleet is a running service on a real repository with fleetSize stacks, each with one service, one route in its labels
// and one container, all deployed.
type fleet struct {
	t        *testing.T
	dir      string
	registry *control.Registry
	poll     *pollService
	docker   *fleetDocker
	git      *fleetGit
	// lists counts the requests for a tag list.
	lists atomic.Int64
	repo  *repoService
}

func fleetName(i int) string { return fmt.Sprintf("customer-shop-%04d", i) }

// fleetDocker has one running container per stack; List counts what the engine is asked for: the list and one inspect
// per container.
type fleetDocker struct {
	Docker
	all      []docker.Container
	requests atomic.Int64
}

func (d *fleetDocker) List(context.Context) ([]docker.Container, error) {
	d.requests.Add(int64(1 + len(d.all)))
	return append([]docker.Container(nil), d.all...), nil
}

func (d *fleetDocker) Inspect(_ context.Context, ref string) (docker.Details, error) {
	d.requests.Add(1)
	for _, c := range d.all {
		if c.ID == ref || c.Name == ref {
			return docker.Details{Container: c, Networks: []docker.Network{{Name: "bridge", IPAddress: "192.0.2.1"}}}, nil
		}
	}
	return docker.Details{}, &docker.Error{Code: "not-found"}
}

type fleetDeployer struct{ engine.Deployer }

func (fleetDeployer) Backup(context.Context, stacks.Stack, string, *engine.Log) (string, error) {
	return "", engine.ErrNoBackup
}
func (fleetDeployer) Pull(context.Context, stacks.Stack, map[string]string, *engine.Log) error {
	return nil
}
func (fleetDeployer) Stop(context.Context, stacks.Stack, *engine.Log) error  { return nil }
func (fleetDeployer) Up(context.Context, stacks.Stack, *engine.Log) error    { return nil }
func (fleetDeployer) Check(context.Context, stacks.Stack, *engine.Log) error { return nil }

// fleetGit is the system git; calls counts the calls that run a git for a stack or for the working copy.
type fleetGit struct {
	Git
	calls atomic.Int64
}

func (g *fleetGit) Open(cfg gitrepo.Config, dir string) (WorkingCopy, error) {
	wc, err := g.Git.Open(cfg, dir)
	return fleetCopy{wc, g}, err
}

type fleetCopy struct {
	WorkingCopy
	g *fleetGit
}

func (c fleetCopy) ChangedFolders(ctx context.Context, from, to string) ([]string, error) {
	c.g.calls.Add(1)
	return c.WorkingCopy.ChangedFolders(ctx, from, to)
}

func (c fleetCopy) Status(ctx context.Context) ([]gitrepo.Change, error) {
	c.g.calls.Add(1)
	return c.WorkingCopy.Status(ctx)
}

func (c fleetCopy) TrackedFiles(ctx context.Context, dir string) ([]string, error) {
	c.g.calls.Add(1)
	return c.WorkingCopy.TrackedFiles(ctx, dir)
}

func (c fleetCopy) IsIgnored(ctx context.Context, path string) (bool, error) {
	c.g.calls.Add(1)
	return c.WorkingCopy.IsIgnored(ctx, path)
}

func (c fleetCopy) ChangedSince(ctx context.Context, to string, list []gitrepo.FolderSince) (map[gitrepo.FolderSince]bool, error) {
	c.g.calls.Add(1)
	return c.WorkingCopy.(*gitrepo.Repo).ChangedSince(ctx, to, list)
}

func (c fleetCopy) IgnoredPaths(ctx context.Context, paths []string) (map[string]bool, error) {
	c.g.calls.Add(1)
	return c.WorkingCopy.(ignoredPaths).IgnoredPaths(ctx, paths)
}

// fleetNewer is the number of stacks whose image has a newer version; the first ones do.
const fleetNewer = 1

func fleetImage(i int) string {
	if i < fleetNewer {
		return "registry.example.test/demo/newer"
	}
	return "registry.example.test/demo/shop"
}

const fleetSettings = "version: 2\nupdate:\n  mode: automatic\n  ceiling: minor\ncheck:\n  http:\n    service: web\n    port: 80\n    path: /\n    status: 200\n"

// fleetRepo makes the repository. Each stack was last changed by a commit of its own, as after an update of each, and
// commits has the commit of each.
func fleetRepo(t *testing.T, dir string) (commits []string) {
	t.Helper()
	var in bytes.Buffer
	file := func(path, text string) { fmt.Fprintf(&in, "M 100644 inline %s\ndata %d\n%s\n", path, len(text), text) }
	commit := func(msg string) {
		fmt.Fprintf(&in, "commit refs/heads/main\ncommitter Demo <demo@example.test> 1893456000 +0000\ndata %d\n%s\n", len(msg), msg)
	}
	commit("start")
	file(".gitignore", "data/\nsecrets.env\n")
	for i := range fleetSize {
		n := fleetName(i)
		file(n+"/compose.yaml", "services:\n  web:\n    image: "+fleetImage(i)+":${WEB_VERSION}\n    restart: unless-stopped\n"+
			"    volumes:\n      - ./data/web:/data\n    labels:\n      traefik.enable: \"true\"\n      traefik.http.routers."+n+".rule: Host(`"+n+".example.test`)\n"+
			"    networks:\n      - default\n")
		file(n+"/.env", "WEB_VERSION=1.0.0\nWEB_NAME="+n+"\n")
		file(stacks.SettingsPath(n), fleetSettings)
	}
	for i := range fleetSize {
		commit("Update " + fleetName(i))
		file(fleetName(i)+"/.env", "WEB_VERSION=1.0.1\nWEB_NAME="+fleetName(i)+"\n")
	}
	gitAt(t, dir, "init", "-q", "-b", "main")
	cmd := exec.Command("git", "fast-import", "--quiet")
	cmd.Dir, cmd.Stdin = dir, &in
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fast-import: %v: %s", err, out)
	}
	gitAt(t, dir, "reset", "-q", "--hard", "main")
	commits = strings.Fields(gitAt(t, dir, "rev-list", "--reverse", "main"))
	return commits[1:]
}

// seed writes the state of a service that rolled every stack out, each with this many runs, and starts the containers.
func (f *fleet) seed(state string, commits []string, runs int) {
	f.t.Helper()
	id := sourceID(f.dir)
	putJSON := func(path string, v any) {
		b, err := json.Marshal(v)
		if err != nil {
			f.t.Fatal(err)
		}
		put(f.t, path, string(b))
	}
	putJSON(filepath.Join(state, sourcesFile), sourcesConfig{Version: sourcesVersion, Sources: []sourceConfig{{ID: id, Path: f.dir, Kind: kindLocal}}})
	putJSON(filepath.Join(state, stackLimitsFile), stackLimitsConfig{Version: stackLimitsVersion, MaxStacks: 2000, MaxNew: 2000})
	st := engine.State{Schema: 6, Stacks: map[string]engine.StackState{}}
	at := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	digest := "sha256:" + strings.Repeat("a", 64)
	for i := range fleetSize {
		n := fleetName(i)
		img := []engine.ImageFingerprint{{Service: "web", Image: fleetImage(i) + ":1.0.1", RepoDigest: digest, ImageID: digest}}
		var last engine.RunRecord
		for r := range runs {
			last = engine.RunRecord{ID: fmt.Sprintf("20300101T000000Z-%04x%04x", i, r), Stack: n, Commit: commits[i], Trigger: engine.TriggerUpdate, Started: at, Duration: time.Second, Result: engine.ResultSucceeded, Images: img}
			st.Runs = append(st.Runs, last)
		}
		st.Stacks[n] = engine.StackState{Deployed: commits[i], LastRun: &last, Images: img}
		f.docker.all = append(f.docker.all, docker.Container{ID: fmt.Sprintf("%064x", i+1), Name: n + "-web-1", Image: fleetImage(i) + ":1.0.1", State: "running", Status: "Up 2 days",
			Health: "healthy", StartedAt: at, Labels: map[string]string{"com.docker.compose.project": n, "com.docker.compose.project.working_dir": filepath.Join(f.dir, n),
				"com.docker.compose.project.config_files": filepath.Join(f.dir, n, "compose.yaml"), "com.docker.compose.service": "web"}})
	}
	putJSON(filepath.Join(state, sourcesDir, id, "deploy", "state.json"), st)
}

func newFleet(t *testing.T, runs int) *fleet {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	root := t.TempDir()
	f := &fleet{t: t, dir: filepath.Join(root, "stacks"), docker: &fleetDocker{}, git: &fleetGit{Git: realGit{}}}
	state := filepath.Join(root, "state")
	if err := os.MkdirAll(f.dir, 0o755); err != nil {
		t.Fatal(err)
	}
	commits := fleetRepo(t, f.dir)
	f.seed(state, commits, runs)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.lists.Add(1)
		name, tags := "demo/shop", []string{"1.0.0", "1.0.1"}
		if strings.Contains(r.URL.Path, "newer") {
			name, tags = "demo/newer", append(tags, "1.1.0")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"name": name, "tags": tags})
	}))
	t.Cleanup(srv.Close)
	hostWindow := filepath.Join(root, "etc", "window.json")
	if err := window.WriteHost(hostWindow, window.Window{Days: window.Days(1) << time.Now().AddDate(0, 0, 3).Weekday(), Start: 12 * 60, Duration: time.Minute, Zone: window.ZoneLocal}); err != nil {
		t.Fatal(err)
	}
	ep := channeltest.Endpoint(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	ready := make(chan struct{})
	go func() {
		done <- Run(ctx, slog.New(slog.DiscardHandler), Config{Endpoint: ep, StateDir: state, PeerCheck: func(net.Conn) (uint32, error) { return 0, nil },
			Deployer: fleetDeployer{}, Docker: f.docker, Git: f.git, WindowHostFile: hostWindow, PollInterval: 24 * time.Hour, MonitorInterval: 24 * time.Hour,
			Registry:     registry.Options{BaseURL: func(string) string { return srv.URL }, MinInterval: -1},
			pollHook:     func(p *pollService) { f.poll = p },
			registryHook: func(r *control.Registry) { f.registry = r; close(ready) }, Executable: "/bin/true"})
	}()
	t.Cleanup(func() { cancel(); <-done })
	select {
	case <-ready:
	case err := <-done:
		t.Fatalf("the service ended: %v", err)
	case <-time.After(testwait.Scale(30 * time.Second)):
		t.Fatal("the service does not start")
	}
	f.repo = f.poll.upd.repo
	return f
}

// call runs a command and returns its answer as it goes over the channel.
func (f *fleet) call(command string, args any) json.RawMessage {
	f.t.Helper()
	c, ok := f.registry.Lookup(command)
	if !ok {
		f.t.Fatalf("no command %s", command)
	}
	raw, err := json.Marshal(args)
	if err != nil {
		f.t.Fatal(err)
	}
	v, err := c.Handle(control.WithPeer(context.Background(), 0), raw)
	if err != nil {
		f.t.Fatalf("%s: %v", command, err)
	}
	if raw, err = json.Marshal(v); err != nil {
		f.t.Fatal(err)
	}
	return raw
}
